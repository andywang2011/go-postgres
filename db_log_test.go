package postgres

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"
	"time"
)

// The default logger never prints query parameters.
func TestDefaultLoggerHidesParameters(t *testing.T) {
	var out bytes.Buffer
	l := newDefaultLogger(log.New(&out, "", 0), 0)
	filter, ok := l.(interface {
		ParamsFilter(context.Context, string, ...interface{}) (string, []interface{})
	})
	if !ok {
		t.Fatal("no params filter")
	}
	sql, params := filter.ParamsFilter(context.Background(), "SELECT ?", "secret@example.com")
	if len(params) != 0 || strings.Contains(sql, "secret") {
		t.Fatalf("%q %v", sql, params)
	}
	l.Trace(context.Background(), time.Now().Add(-time.Hour), func() (string, int64) { return "SELECT 1", 1 }, nil)
	if out.Len() == 0 {
		t.Fatal("slow queries are no longer reported")
	}
}
