# go-postgres

Thin, testable PostgreSQL client wrapper built on GORM and pgx.

[![Go Reference](https://pkg.go.dev/badge/github.com/andywang2011/go-postgres.svg)](https://pkg.go.dev/github.com/andywang2011/go-postgres)
[![test](https://github.com/andywang2011/go-postgres/actions/workflows/test.yml/badge.svg)](https://github.com/andywang2011/go-postgres/actions/workflows/test.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

## Install

```bash
go get github.com/andywang2011/go-postgres@latest
```

## Quick start

```go
import (
	"context"

	"github.com/andywang2011/go-postgres"
)

cfg := postgres.ConfigDefault()
cfg.Address = "db.example.com:5432" // TLS, certificate and host name are verified
cfg.Username = "app"
cfg.Password = password // from your secret store
cfg.Database = "orders"

db, err := postgres.NewDBWithRetry(ctx, cfg)
if err != nil {
	return err
}
defer db.Close()

err = db.GORM().WithContext(ctx).First(&order, id).Error
```

## Examples

Runnable examples are the `Example*` functions in `example_test.go`; they compile and run with the test suite and render on [pkg.go.dev](https://pkg.go.dev/github.com/andywang2011/go-postgres#pkg-examples).

## License

MIT — see [LICENSE](LICENSE).
