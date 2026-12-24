package postgres

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	glog "gorm.io/gorm/logger"
)

// Config holds PostgreSQL connection and pool settings.
type Config struct {
	// Address is host:port; without a port 5432 is used. Ignored when DSN is set.
	Address string
	// Username is the PostgreSQL role (ignored when DSN is set).
	Username string
	// Password is the password of the role (ignored when DSN is set).
	Password string
	// Database is the database name (required when DSN is empty).
	Database string
	// DSN when non-empty is a ready-made connection string, either a URL
	// (postgres://user:pass@host:5432/db?sslmode=verify-full) or keyword/value
	// pairs. Settings it contains win over Schema, ApplicationName,
	// StatementTimeout and Location below.
	DSN string
	// TLSMode selects transport encryption for the structured (non-DSN) form. Empty means TLSRequired.
	TLSMode TLSMode
	// TLSCA is the PEM root CA used by TLSRequired (optional, replaces system roots) and TLSVerifyCA (required).
	// With a raw DSN use its sslrootcert parameter instead.
	TLSCA string
	// AllowUnsafeDSN permits a raw DSN toward another machine that is not
	// encrypted or does not verify the server (sslmode disable, allow, prefer,
	// or require without sslrootcert). In the structured form it permits
	// TLSSkipVerify and TLSDisabled toward a host that is not this machine.
	AllowUnsafeDSN bool
	// Schema is the search_path of every connection, for example "app" or
	// "app,public". Empty keeps the default of the role or database.
	Schema string
	// ApplicationName is shown in pg_stat_activity and in the server log.
	ApplicationName string
	// Location is the time zone of the session and of scanned timestamptz
	// values (default "UTC").
	Location string
	// TransactionPooling must be set when connections go through a pooler that
	// hands out a server connection per transaction (PgBouncer in transaction
	// mode): the driver then keeps no prepared statements. It excludes PrepareStmt.
	TransactionPooling bool

	// MaxIdleConns is the maximum idle connections in the pool.
	MaxIdleConns int
	// MaxOpenConns is the maximum open connections in the pool. The sum over
	// all replicas must stay below the server's max_connections (default 100).
	MaxOpenConns int
	// TimeoutSec bounds one connection attempt in seconds.
	TimeoutSec int
	// StatementTimeout makes the server cancel a statement that runs longer
	// (statement_timeout). Zero means none. PgBouncer refuses the parameter
	// unless it is listed in its ignore_startup_parameters.
	StatementTimeout time.Duration
	// SlowThreshold logs queries slower than this duration via GORM.
	SlowThreshold time.Duration

	// ConnMaxLifetime is the maximum lifetime of a pooled connection (default 5m).
	ConnMaxLifetime time.Duration
	// ConnMaxIdleTime closes idle connections after this duration (0 = driver default).
	ConnMaxIdleTime time.Duration
	// ConnectTimeout bounds startup connect+retry when > 0.
	ConnectTimeout time.Duration

	// SkipDefaultTransaction turns off GORM's implicit transaction around every
	// create, update and delete (one BEGIN and one COMMIT round trip each).
	// Turn it on when writes are single statements and you manage transactions
	// yourself. Default false, which keeps GORM's behaviour.
	SkipDefaultTransaction bool
	// PrepareStmt makes GORM cache prepared statements. The driver already
	// caches them per connection, so this is rarely useful.
	PrepareStmt bool

	// Retry controls exponential-backoff during connect.
	Retry RetryConfig
	// Logger is an optional GORM logger; nil falls back to default warn logger.
	Logger glog.Interface
}

// TLSMode is the transport-encryption mode for the structured connection settings.
type TLSMode string

const (
	// TLSRequired encrypts the connection and verifies the server certificate and host name (default).
	TLSRequired TLSMode = "required"
	// TLSVerifyCA encrypts and verifies the certificate chain against TLSCA but not the host name.
	TLSVerifyCA TLSMode = "verify-ca"
	// TLSSkipVerify encrypts without verifying the server (protects only against passive sniffing).
	TLSSkipVerify TLSMode = "skip-verify"
	// TLSDisabled sends everything in cleartext; it must be chosen explicitly.
	TLSDisabled TLSMode = "disabled"
)

const (
	defaultPort            = 5432
	defaultTimeoutSec      = 20
	defaultSlowThreshold   = time.Second
	defaultMaxOpenConns    = 20
	defaultMaxIdleConns    = 10
	defaultConnMaxLifetime = 5 * time.Minute
)

// RetryConfig controls exponential-backoff retry behavior during connect.
type RetryConfig struct {
	// MaxAttempts is the total number of attempts (including the first).
	MaxAttempts int
	// InitialDelay is the first backoff pause.
	InitialDelay time.Duration
	// MaxDelay caps exponential backoff.
	MaxDelay time.Duration
	// Multiplier scales delay after each failed attempt.
	Multiplier float64
}

// ConfigDefault returns pool and timeout defaults; Address/Database/DSN must still be set before use.
func ConfigDefault() Config {
	return Config{
		TimeoutSec:      defaultTimeoutSec,
		SlowThreshold:   defaultSlowThreshold,
		MaxOpenConns:    defaultMaxOpenConns,
		MaxIdleConns:    defaultMaxIdleConns,
		ConnMaxLifetime: defaultConnMaxLifetime,
		Retry:           DefaultRetryConfig(),
	}
}

// DefaultRetryConfig returns production-safe retry defaults.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts:  3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     5 * time.Second,
		Multiplier:   2.0,
	}
}

// Validate validates config and fills compatible defaults in place.
func (c *Config) Validate() error {
	if c.DSN != "" {
		if err := c.validateRawDSN(); err != nil {
			return err
		}
	} else {
		if c.Address == "" {
			return fmt.Errorf("%w: address is required when dsn is empty", ErrInvalidConfig)
		}
		if _, _, err := splitAddress(c.Address); err != nil {
			return fmt.Errorf("%w: address %q: %w", ErrInvalidConfig, c.Address, err)
		}
		if c.Database == "" {
			return fmt.Errorf("%w: database is required when dsn is empty", ErrInvalidConfig)
		}
		if c.Username == "" {
			return fmt.Errorf("%w: username is required when dsn is empty", ErrInvalidConfig)
		}
		if err := c.validateStructuredTLS(); err != nil {
			return err
		}
	}
	if _, err := c.location(); err != nil {
		return fmt.Errorf("%w: location %q: %w", ErrInvalidConfig, c.Location, err)
	}
	if c.StatementTimeout < 0 {
		return fmt.Errorf("%w: statement timeout must not be negative", ErrInvalidConfig)
	}
	if c.TransactionPooling && c.PrepareStmt {
		return fmt.Errorf("%w: PrepareStmt does not work with TransactionPooling", ErrInvalidConfig)
	}
	if c.TimeoutSec <= 0 {
		c.TimeoutSec = defaultTimeoutSec
	}
	if c.SlowThreshold <= 0 {
		c.SlowThreshold = defaultSlowThreshold
	}
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = defaultMaxOpenConns
	}
	if c.MaxIdleConns <= 0 {
		c.MaxIdleConns = defaultMaxIdleConns
	}
	if c.ConnMaxLifetime <= 0 {
		c.ConnMaxLifetime = defaultConnMaxLifetime
	}
	if c.Retry.MaxAttempts <= 0 {
		c.Retry = DefaultRetryConfig()
	}
	if c.Retry.InitialDelay <= 0 {
		c.Retry.InitialDelay = DefaultRetryConfig().InitialDelay
	}
	if c.Retry.MaxDelay <= 0 {
		c.Retry.MaxDelay = DefaultRetryConfig().MaxDelay
	}
	if c.Retry.Multiplier <= 0 {
		c.Retry.Multiplier = DefaultRetryConfig().Multiplier
	}
	if c.Retry.MaxDelay < c.Retry.InitialDelay {
		c.Retry.MaxDelay = c.Retry.InitialDelay
	}
	return nil
}

// splitAddress returns host and port of address; the port defaults to 5432.
func splitAddress(address string) (host string, port uint16, err error) {
	host, text, err := net.SplitHostPort(address)
	if err != nil {
		var ae *net.AddrError
		if !errors.As(err, &ae) || ae.Err != "missing port in address" {
			return "", 0, err
		}
		return strings.Trim(address, "[]"), defaultPort, nil
	}
	n, err := strconv.ParseUint(text, 10, 16)
	if err != nil || n == 0 {
		return "", 0, errors.New("invalid port")
	}
	if host == "" {
		return "", 0, errors.New("missing host")
	}
	return host, uint16(n), nil
}

// location returns the time zone of the session, UTC when none is set.
func (c Config) location() (*time.Location, error) {
	if c.Location == "" {
		return time.UTC, nil
	}
	return time.LoadLocation(c.Location)
}

const redactedValue = "***"

// maskSecret returns "" for an empty secret and "***" otherwise.
func maskSecret(s string) string {
	if s == "" {
		return ""
	}
	return redactedValue
}

// String formats the config for logs with secrets masked.
func (c Config) String() string {
	type plain Config // drops methods so Sprintf does not recurse
	p := plain(c)
	p.Password = maskSecret(p.Password)
	p.DSN = maskSecret(p.DSN)
	return fmt.Sprintf("postgres.Config%+v", p)
}

// GoString makes %#v safe as well.
func (c Config) GoString() string { return c.String() }

// LogValue implements slog.LogValuer so structured loggers, JSON handlers
// included, never print the password or the DSN.
func (c Config) LogValue() slog.Value { return slog.StringValue(c.String()) }
