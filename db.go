package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	glog "gorm.io/gorm/logger"
)

// postgresDB wraps a GORM handle and the pool below it.
type postgresDB struct {
	gormDB *gorm.DB
	sqlDB  *sql.DB
}

// opener holds the step NewDBWithRetry repeats, so tests can replace it on
// their own instance instead of through a package-level variable.
type opener struct {
	newDB func(ctx context.Context, cfg Config) (DB, error)
}

// NewDB opens the connection pool and checks that the server answers, without
// retry. ctx bounds the check.
func NewDB(ctx context.Context, cfg Config) (DB, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return open(ctx, cfg)
}

// open expects a validated cfg.
func open(ctx context.Context, cfg Config) (DB, error) {
	cc, err := cfg.connConfig()
	if err != nil {
		return nil, err
	}
	loc, err := cfg.location()
	if err != nil {
		return nil, err
	}
	sqlDB := stdlib.OpenDB(*cc, stdlib.OptionAfterConnect(scanTimesIn(loc)))
	applyPoolSettings(sqlDB, cfg)
	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("postgres open: %w", err), sqlDB.Close())
	}
	logger := cfg.Logger
	if logger == nil {
		logger = newDefaultLogger(log.New(os.Stdout, "\r\n", log.LstdFlags), cfg.SlowThreshold)
	}
	orm, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger:                 logger,
		SkipDefaultTransaction: cfg.SkipDefaultTransaction,
		PrepareStmt:            cfg.PrepareStmt,
		DisableAutomaticPing:   true, // done above, bounded by ctx
	})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("postgres open: %w", err), sqlDB.Close())
	}
	return &postgresDB{gormDB: orm, sqlDB: sqlDB}, nil
}

func applyPoolSettings(sqlDB *sql.DB, cfg Config) {
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	if cfg.ConnMaxIdleTime > 0 {
		sqlDB.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
	}
}

// newDefaultLogger reports slow queries and errors without parameter values,
// which may be passwords or personal data.
func newDefaultLogger(w glog.Writer, slow time.Duration) glog.Interface {
	if slow <= 0 {
		slow = defaultSlowThreshold
	}
	return glog.New(w, glog.Config{
		SlowThreshold:             slow,
		LogLevel:                  glog.Warn,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      true,
	})
}

// NewDBWithRetry is NewDB with exponential-backoff retry. Retries stop when
// ctx is cancelled, when Config.ConnectTimeout elapses, or when the server
// gives an answer that will not change (wrong password, unknown database).
func NewDBWithRetry(ctx context.Context, cfg Config) (DB, error) {
	return opener{newDB: open}.withRetry(ctx, cfg)
}

func (o opener) withRetry(ctx context.Context, cfg Config) (DB, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.ConnectTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.ConnectTimeout)
		defer cancel()
	}
	var db DB
	var lastErr error
	attempts := 0
	err := newRetryManager(cfg.Retry).execute(ctx, func(ctx context.Context) error {
		attempts++
		opened, err := o.newDB(ctx, cfg)
		if err != nil {
			lastErr = err
			return markPermanent(err)
		}
		db = opened
		return nil
	})
	if err != nil {
		if lastErr == nil {
			lastErr = err
		}
		return nil, fmt.Errorf("postgres connect failed after %d attempt(s): %w", attempts, lastErr)
	}
	return db, nil
}

// Ping checks database reachability.
func (d *postgresDB) Ping(ctx context.Context) error {
	if d == nil || d.sqlDB == nil {
		return ErrInvalidConfig
	}
	return d.sqlDB.PingContext(ctx)
}

// Close closes the connection pool.
func (d *postgresDB) Close() error {
	if d == nil || d.sqlDB == nil {
		return nil
	}
	return d.sqlDB.Close()
}
