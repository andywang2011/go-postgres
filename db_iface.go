package postgres

import (
	"context"

	"gorm.io/gorm"
)

// DB abstracts a GORM connection and lifecycle for easy mocking in tests.
type DB interface {
	GORM() *gorm.DB
	Ping(ctx context.Context) error
	Close() error
}

var _ DB = (*postgresDB)(nil)

// GORM returns the underlying GORM handle (nil-safe).
func (d *postgresDB) GORM() *gorm.DB {
	if d == nil {
		return nil
	}
	return d.gormDB
}
