<p align="center">
  <img src="assets/oxtan.png" alt="OxtanDB" width="128" />
</p>

<h1 align="center">OxtanDB</h1>

<p align="center">
  Fast, read-only-by-default CLI for inspecting and querying MySQL databases.
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="License: Apache-2.0" /></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/go-1.22%2B-00ADD8.svg" alt="Go 1.22+" /></a>
  <a href="https://github.com/Elitsuv/Oxtan/releases"><img src="https://img.shields.io/badge/release-v0.2.0-blue.svg" alt="Release v0.2.0" /></a>
</p>

---

OxtanDB manages named MySQL connection profiles locally, executes queries in read-only mode unless `--write` is passed, and separates `stdout` data from `stderr` diagnostics for clean piping.

---

## Installation

### Windows (MSI Installer)

Download `oxtan-<version>-windows-amd64.msi` (or `arm64.msi`) from [Releases](https://github.com/Elitsuv/Oxtan/releases), run it, and open a new terminal. The installer places `oxtan.exe` in `Program Files\OxtanDB\` and manages `PATH` on install/uninstall.

### Linux / macOS / Portable Windows

Download the binary and `.sha256` checksum from [Releases](https://github.com/Elitsuv/Oxtan/releases) and move it onto your `PATH`.

### Build from Source

```bash
go install github.com/Elitsuv/Oxtan/cmd/oxtan@latest
```

Or build a stripped local binary:

```bash
go build -trimpath -ldflags="-s -w" -o oxtan ./cmd/oxtan
```

### Legacy Python Package (`v0.1.5`)

The previous Python implementation remains under `src/oxtan/` during transition:

```bash
pipx install git+https://github.com/Elitsuv/Oxtan.git
```

---

## Quickstart

```bash
# Save a connection profile (prompts for password)
oxtan add-db dev --host 127.0.0.1 --port 3306 --user root --database my_service

# Verify environment and connectivity
oxtan doctor

# Inspect tables and schema
oxtan tables
oxtan schema users
oxtan peek users --limit 5
oxtan count users

# Query (read-only by default)
oxtan query "SELECT id, email FROM users WHERE active = %s" --param 1
oxtan query "SELECT id, email FROM users" --format json | jq '.'
oxtan query "SELECT id, email FROM users" --format csv > users.csv

# Modify data (explicit opt-in + confirmation)
oxtan query "UPDATE users SET active = 0 WHERE id = 42" --write
```

---

## Commands

| Command | Alias | Description | Formats |
| :--- | :--- | :--- | :--- |
| `add-db <name>` | — | Save a connection profile | — |
| `remove-db <name>` | — | Delete a local profile | — |
| `use <name>` | — | Switch the active profile | — |
| `dbs` | — | List saved profiles | `table`, `json`, `csv` |
| `current` | — | Show active profile | text |
| `tables` | `t` | List tables in active database | `table`, `json`, `csv` |
| `schema <table>` | `s` | Show column schema | `table`, `json`, `csv` |
| `peek <table>` | `p` | Preview first N rows (`--limit`, default `5`) | `table`, `json`, `csv` |
| `count <table>` | — | Count rows in a table | text |
| `query "<sql>"` | `q` | Execute SQL (read-only by default) | `table`, `json`, `csv` |
| `doctor` | — | Check runtime, profile, and DB connectivity | text |
| `about` | — | Show banner and command summary | text |

**Global flags:** `--version`, `--quiet`, `--no-color` (also respects `NO_COLOR`), `--debug`.

For full usage and CI/headless examples (`OXTAN_PASSWORD`), see [docs/USER_GUIDE.md](docs/USER_GUIDE.md).

---

## Security

- **Read-only by default:** `query` validates against a single-statement allowlist (`SELECT`, `SHOW`, `DESCRIBE`, `DESC`, `EXPLAIN`, `WITH`), unwraps MySQL conditional comments, blocks `INTO OUTFILE`/`DUMPFILE` and `LOAD DATA`, sets `MultiStatements: false` and `AllowAllFiles: false`, and runs inside `SET SESSION TRANSACTION READ ONLY`.
- **Identifier & parameter safety:** `schema`, `peek`, and `count` validate identifiers against `^[a-zA-Z0-9_]+$` (max 64 chars) before backtick-quoting. Values use bind parameters (`%s` is rewritten to `?` outside quotes and comments).
- **Credentials:** No `--password` flag. Interactive input is masked; `OXTAN_PASSWORD` is read only when `stdin` is non-interactive. Profiles are stored atomically in `~/.oxtan/profiles.json` (`0600` on POSIX).
- **Output sanitization:** Strips ANSI/control characters from table output and neutralizes CSV formula injection (CWE-1236) on string cells.

See [SECURITY.md](SECURITY.md) for reporting vulnerabilities and design limits.

---

## Repository Layout

```text
cmd/oxtan/            CLI entrypoint
internal/
  cli/                Flag parsing, subcommands, output formatting, banner
  core/               Profile store, SQL guard, MySQL connection/streaming
  version/            Release version constant
packaging/windows/    WiX v4 MSI definition and build script
docs/                 User guide
src/oxtan/            Legacy Python CLI (transition)
tests/                Legacy Python test suite
```

---

## Development

```bash
gofmt -l cmd internal
go vet ./...
go test -race -cover ./...
go build -trimpath -ldflags="-s -w" -o oxtan ./cmd/oxtan
```

See [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.

---

## Dependencies & Licensing

OxtanDB is licensed under [Apache-2.0](LICENSE).

- **`github.com/go-sql-driver/mysql`** (v1.8.1) — MPL-2.0
- **`golang.org/x/term`** (v0.27.0) — BSD-3-Clause
- **`filippo.io/edwards25519`** (v1.1.1) — BSD-3-Clause (transitive)
- **`golang.org/x/sys`** (v0.28.0) — BSD-3-Clause (transitive)

See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for full details, including the legacy Python driver.

OxtanDB is an independent project and is not affiliated with or endorsed by Oracle, MySQL, or Google. Oracle, MySQL, Java, and NetSuite are registered trademarks of Oracle and/or its affiliates. Go is a trademark of Google LLC.
