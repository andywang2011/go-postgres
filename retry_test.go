package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRetryManager_execute_successFirstAttempt(t *testing.T) {
	rm := newRetryManager(DefaultRetryConfig())
	rm.sleep = func(context.Context, time.Duration) error { return nil }
	calls := 0
	err := rm.execute(context.Background(), func(context.Context) error {
		calls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d", calls)
	}
}

func TestRetryManager_execute_exhausted(t *testing.T) {
	rm := newRetryManager(RetryConfig{
		MaxAttempts:  3,
		InitialDelay: time.Millisecond,
		MaxDelay:     time.Millisecond,
		Multiplier:   2,
	})
	rm.sleep = func(context.Context, time.Duration) error { return nil }
	wantErr := errors.New("fail")
	err := rm.execute(context.Background(), func(context.Context) error {
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v", err)
	}
}

func TestRetryManager_execute_contextCanceled(t *testing.T) {
	rm := newRetryManager(DefaultRetryConfig())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := rm.execute(ctx, func(context.Context) error { return errors.New("x") })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestRetryManager_jitterRange(t *testing.T) {
	rm := newRetryManager(DefaultRetryConfig())
	delay := 100 * time.Millisecond
	j := rm.jitter(delay)
	if j < 80*time.Millisecond || j > 120*time.Millisecond {
		t.Fatalf("jitter out of range: %s", j)
	}
}

func TestPermanentServerErrorsAreNotRetried(t *testing.T) {
	cfg := valid()
	cfg.Retry = RetryConfig{MaxAttempts: 5, InitialDelay: time.Millisecond}
	for _, code := range []string{"28P01", "28000", "3D000", "42501"} {
		calls := 0
		_, err := opener{newDB: func(context.Context, Config) (DB, error) {
			calls++
			return nil, fmt.Errorf("postgres open: %w", &pgconn.PgError{Code: code, Message: "refused"})
		}}.withRetry(context.Background(), cfg)
		if err == nil || calls != 1 || !strings.Contains(err.Error(), "after 1 attempt(s)") {
			t.Fatalf("%s: calls=%d err=%v", code, calls, err)
		}
		var pe *pgconn.PgError
		if !errors.As(err, &pe) {
			t.Fatalf("the cause must stay inspectable: %v", err)
		}
	}
	calls := 0
	_, err := opener{newDB: func(context.Context, Config) (DB, error) {
		calls++
		return nil, errors.New("connection refused")
	}}.withRetry(context.Background(), cfg)
	if err == nil || calls != 5 {
		t.Fatalf("a transient error must use all attempts, got %d", calls)
	}
}

func TestConnectTimeoutBoundsTheRetries(t *testing.T) {
	cfg := valid()
	cfg.ConnectTimeout = 20 * time.Millisecond
	cfg.Retry = RetryConfig{MaxAttempts: 1000, InitialDelay: 5 * time.Millisecond, MaxDelay: 5 * time.Millisecond}
	start := time.Now()
	_, err := opener{newDB: func(context.Context, Config) (DB, error) { return nil, errors.New("connection refused") }}.withRetry(context.Background(), cfg)
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
}
