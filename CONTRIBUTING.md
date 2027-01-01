# Contributing to OxtanDB

Thanks for contributing. Keep pull requests focused on a single change.

## Setup

Requires Go 1.22+.

```bash
git clone https://github.com/Elitsuv/Oxtan.git
cd Oxtan
git checkout -b feat/short-description
```

## Checks

Run these before opening a PR:

```bash
gofmt -l cmd internal
go vet ./...
go test -race -cover ./...
go build -trimpath -ldflags="-s -w" -o oxtan ./cmd/oxtan
```

> Unit and CLI tests isolate temporary profile directories and never require a live MySQL instance or touch `~/.oxtan/profiles.json`.

## Conventions

- Keep dependencies minimal (currently `go-sql-driver/mysql` and `golang.org/x/term`).
- Write data (`table`, `json`, `csv`) to `stdout`; status notes, row counts, hints, and errors go to `stderr` and respect `--quiet`.
- Validate table/column identifiers via `internal/core/security.go` and bind values with placeholders.
- Keep `query` read-only by default; never add a `--password` flag or commit credentials.

## Legacy Python (`src/oxtan/`)

If you touch the legacy Python code during transition, also run:

```bash
pytest tests/unit tests/cli -q
```
