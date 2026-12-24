# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-24

### Added

- `NewDB` and `NewDBWithRetry`: a GORM connection pool on pgx behind the mockable `DB` interface, with the API of go-mysql.
- TLS with verification of certificate and host name by default; a raw DSN toward another machine must verify the server unless `AllowUnsafeDSN` is set.
- `Schema`, `ApplicationName`, `Location` and `StatementTimeout` as session settings; `TransactionPooling` for PgBouncer.
- Passwords and DSNs are masked in every printed form of `Config`, and errors never quote a DSN.
