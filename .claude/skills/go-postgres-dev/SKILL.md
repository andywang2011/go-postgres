---
name: go-postgres-dev
description: >-
  Modify, extend, or fix the go-postgres library (GORM wrapper with mockable DB
  interface, DSN, retry). Use when the user asks to change go-postgres itself —
  pool/DSN/retry/error mapping, DB interface — or when a defect is found while
  using it. Not for writing demo repository code.
---

# Working on the go-postgres library

[CLAUDE.md](../../../CLAUDE.md) is the single source of truth; the
contributor rules are in [CONTRIBUTING.md](../../../CONTRIBUTING.md).

## Hard rules

- The `DB` interface's method set is the surface every demo repository depends on. Adding or removing a method is breaking: CHANGELOG plus a major version, and list the affected callers.
- No viper, no environment reads, no Fatal, no singletons. Failure returns an error. TLS first. The password never reaches a log or an error message.
- Ask the maintainer to tag; do not touch the application side's `go.mod`.

## Procedure

1. Read [doc.go](../../../doc.go) and `go doc .`; grep the demo repositories to confirm how the interface is used.
2. Implement, with tests: configuration, TLS handshakes, retry, and a real server (CONTRIBUTING.md).
3. Keep `doc.go`, `example_test.go` and `CHANGELOG.md` in step.
4. Run `go build ./... && go test ./...`.
5. Ask the maintainer to tag.

## Done checklist

- [ ] A `DB` interface change has had its demo impact assessed
- [ ] No sensitive value reaches a log or an error
- [ ] CHANGELOG and examples are in step, and a tag has been requested
