package postgres

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type retryManager struct {
	config RetryConfig
	sleep  func(ctx context.Context, d time.Duration) error
}

func newRetryManager(cfg RetryConfig) *retryManager {
	return &retryManager{
		config: cfg,
		sleep:  sleepCtx,
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// permanentError marks a failure that a retry cannot fix.
type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// markPermanent wraps errors that are the server's definitive answer: wrong
// credentials, no access to the database, an unknown database. Retrying them only delays the start-up failure.
func markPermanent(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "28P01", // invalid_password
			"28000", // invalid_authorization_specification: unknown role, refused by pg_hba.conf
			"3D000", // invalid_catalog_name: unknown database
			"42501": // insufficient_privilege: no CONNECT on the database
			return &permanentError{err: err}
		}
	}
	return err
}

func (rm *retryManager) execute(ctx context.Context, op func(ctx context.Context) error) error {
	var lastErr error
	delay := rm.config.InitialDelay
	for attempt := 0; attempt < rm.config.MaxAttempts; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := op(ctx)
		if err == nil {
			return nil
		}
		var perm *permanentError
		if errors.As(err, &perm) {
			return perm.err // retrying cannot help
		}
		lastErr = err
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt < rm.config.MaxAttempts-1 {
			sleep := rm.jitter(delay)
			if err := rm.sleep(ctx, sleep); err != nil {
				return err
			}
			delay = time.Duration(float64(delay) * rm.config.Multiplier)
			if delay > rm.config.MaxDelay {
				delay = rm.config.MaxDelay
			}
		}
	}
	return lastErr
}

func (rm *retryManager) jitter(delay time.Duration) time.Duration {
	if delay <= 0 {
		return 0
	}
	jitterRange := delay / 5
	if jitterRange == 0 {
		jitterRange = 1
	}
	j := time.Duration(rand.Int64N(int64(jitterRange * 2))) //nolint:gosec // G404: jitter needs no cryptographic randomness
	return delay - jitterRange + j
}
