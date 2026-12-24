// Package postgres provides a thin, mock-friendly wrapper around GORM PostgreSQL connections.
//
// Design constraints:
//   - No viper, no global singletons, no log.Fatal inside the library.
//   - Callers inject Config; optional retry applies to startup connect and ping only.
//   - The structured configuration ignores the PG* environment variables (only a
//     PGSERVICE that cannot be read is an error); a raw Config.DSN is read the way
//     libpq reads it, so they fill in what it leaves out.
//   - DB is a mock-friendly interface; close the shared instance on process shutdown.
//
// Typical usage creates one shared DB instance per process and closes it on shutdown.
//
// The API mirrors github.com/andywang2011/go-mysql, so that a service can offer both.
package postgres
