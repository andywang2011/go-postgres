package postgres

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func valid() Config {
	return Config{Address: "db.example.com:5432", Username: "app", Password: "s3cret-pw", Database: "orders"}
}

func TestValidate(t *testing.T) {
	const verified = "postgres://u:p@db.example.com/d?sslmode=verify-full"
	for name, tc := range map[string]struct {
		change func(*Config)
		want   string // part of the error, empty: valid
	}{
		"structured":              {func(*Config) {}, ""},
		"no port":                 {func(c *Config) { c.Address = "db.example.com" }, ""},
		"ipv6":                    {func(c *Config) { c.Address = "[2001:db8::1]:5433" }, ""},
		"no address":              {func(c *Config) { c.Address = "" }, "address is required"},
		"bad port":                {func(c *Config) { c.Address = "db:99999" }, "invalid port"},
		"no host":                 {func(c *Config) { c.Address = ":5432" }, "missing host"},
		"no database":             {func(c *Config) { c.Database = "" }, "database is required"},
		"no user":                 {func(c *Config) { c.Username = "" }, "username is required"},
		"unknown location":        {func(c *Config) { c.Location = "Mars/Olympus" }, "location"},
		"negative timeout":        {func(c *Config) { c.StatementTimeout = -time.Second }, "statement timeout"},
		"pooler and PrepareStmt":  {func(c *Config) { c.TransactionPooling, c.PrepareStmt = true, true }, "PrepareStmt"},
		"unknown tls mode":        {func(c *Config) { c.TLSMode = "verify-full" }, "unknown tls_mode"},
		"verify-ca without ca":    {func(c *Config) { c.TLSMode = TLSVerifyCA }, "requires tls_ca"},
		"bad ca":                  {func(c *Config) { c.TLSCA = "x" }, "not valid PEM"},
		"plaintext remote":        {func(c *Config) { c.TLSMode = TLSDisabled }, "AllowUnsafeDSN"},
		"skip-verify remote":      {func(c *Config) { c.TLSMode = TLSSkipVerify }, "AllowUnsafeDSN"},
		"plaintext local":         {func(c *Config) { c.TLSMode, c.Address = TLSDisabled, "127.0.0.1:5432" }, ""},
		"plaintext allowed":       {func(c *Config) { c.TLSMode, c.AllowUnsafeDSN = TLSDisabled, true }, ""},
		"dsn verified":            {func(c *Config) { *c = Config{DSN: verified} }, ""},
		"dsn verify-ca":           {func(c *Config) { *c = Config{DSN: "postgres://u:p@h/d?sslmode=verify-ca"} }, ""},
		"dsn default is prefer":   {func(c *Config) { *c = Config{DSN: "postgres://u:p@h/d"} }, "does not verify"},
		"dsn allow":               {func(c *Config) { *c = Config{DSN: "host=h user=u dbname=d sslmode=allow"} }, "without TLS"},
		"dsn disable":             {func(c *Config) { *c = Config{DSN: "postgres://u:p@h/d?sslmode=disable"} }, "without TLS"},
		"dsn require":             {func(c *Config) { *c = Config{DSN: "postgres://u:p@h/d?sslmode=require"} }, "does not verify"},
		"dsn second host":         {func(c *Config) { *c = Config{DSN: "postgres://u:p@localhost,far/d?sslmode=disable"} }, "to far"},
		"dsn plaintext allowed":   {func(c *Config) { *c = Config{DSN: "postgres://u:p@h/d?sslmode=disable", AllowUnsafeDSN: true} }, ""},
		"dsn plaintext local":     {func(c *Config) { *c = Config{DSN: "postgres://u:p@localhost/d?sslmode=disable"} }, ""},
		"dsn plaintext on socket": {func(c *Config) { *c = Config{DSN: "host=/var/run/postgresql user=u dbname=d"} }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := valid()
			tc.change(&cfg)
			err := cfg.Validate()
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidConfig) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want ErrInvalidConfig with %q", err, tc.want)
			}
		})
	}
}

func TestValidateFillsDefaults(t *testing.T) {
	cfg := valid()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	def := ConfigDefault()
	if cfg.MaxOpenConns != def.MaxOpenConns || cfg.MaxIdleConns != def.MaxIdleConns || cfg.TimeoutSec != def.TimeoutSec ||
		cfg.SlowThreshold != def.SlowThreshold || cfg.ConnMaxLifetime != def.ConnMaxLifetime || cfg.Retry != def.Retry {
		t.Fatalf("%+v", cfg)
	}
}

func TestSecretsAreNotPrinted(t *testing.T) {
	cfg := valid()
	cfg.DSN = "postgres://u:s3cret-pw@h/d"
	var out bytes.Buffer
	slog.New(slog.NewJSONHandler(&out, nil)).Info("x", "cfg", cfg)
	fmt.Fprintf(&out, "%v %+v %#v %s", cfg, cfg, cfg, cfg)
	if strings.Contains(out.String(), "s3cret") {
		t.Fatal(out.String())
	}
}

func TestErrorsDoNotQuoteTheDSN(t *testing.T) {
	for _, dsn := range []string{
		"postgres://u:s3cret-pw@h:port/d",
		"postgres://u:s3cret-pw%zz@h/d",
		"postgres://u:pa ss:s3cret-pw@h/d\x7f",
		"host=h password='s3cret-pw",
		"host=h password=s3cret-pw sslmode=nonsense",
	} {
		cfg := Config{DSN: dsn}
		if err := cfg.Validate(); err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%q: %v", dsn, err)
		}
	}
}
