package postgres

import "errors"

// ErrInvalidConfig indicates configuration validation failed.
var ErrInvalidConfig = errors.New("postgres: invalid config")
