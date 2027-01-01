<p align="center">
  <img src="assets/oxtan.png" alt="OxtanDB Logo" width="150" />
</p>

<h1 align="center">OxtanDB</h1>

<p align="center">
  <strong>Command-line tool for MySQL — quick lookups, read-only by default.</strong><br />
  <sub>Created by <strong>Suvro Bhowmick</strong></sub>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="License" /></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/go-1.22%2B-00ADD8.svg" alt="Go Version" /></a>
  <a href="pyproject.toml"><img src="https://img.shields.io/badge/python%20(legacy)-3.10%2B-brightgreen.svg" alt="Legacy Python Version" /></a>
  <img src="https://img.shields.io/badge/release-v0.2.0-blue.svg" alt="Release v0.2.0" />
</p>

---

> **Release `v0.2.0`:** Pure-Go CLI engine (`cmd/`, `internal/`) — single standalone binary, ~18× faster startup than the legacy Python CLI, MPL-2.0 MySQL driver (`go-sql-driver/mysql`), and full `~/.oxtan/profiles.json` compatibility. The legacy Python package remains in `src/oxtan/` during transition. Always connect with a `SELECT`-only database user when inspecting important databases.

OxtanDB is a fast, small CLI wrapper for inspecting, querying, and managing MySQL databases. The Go engine (`v0.2.0`) compiles to a single standalone binary with zero Oracle GPLv2 dependencies; it saves named connection profiles locally, keeps queries read-only unless explicitly overridden, and separates `stdout` data from `stderr` diagnostics so results pipe cleanly into tools like `jq` and `cut`.

## Highlights

- **Read-Only by Default**: `query` runs inside `SET SESSION TRANSACTION READ ONLY`. Modifying queries require `--write` and confirmation (`[y/N]`, or `--yes` in scripts).
- **Identifier & Parameter Safety**: Table and column names are validated against `^[a-zA-Z0-9_]+\Z` (max 64 chars) and backtick-quoted. Values use `%s` bind parameters.
- **No `--password` Flag**: Passwords are read via masked terminal prompt and stored locally in `~/.oxtan/profiles.json` (`0o600` on POSIX), or read from `OXTAN_PASSWORD` / `stdin` in non-interactive mode.
- **Single Static Binary (Go Engine)**: Zero runtime dependencies and no Oracle GPLv2 driver; uses pure-Go `github.com/go-sql-driver/mysql` (MPL-2.0) and `golang.org/x/term` (BSD-3-Clause).
- **True Streaming Output**: CSV and JSON stream row-by-row directly to `stdout` without buffering the whole result set.
- **Pipeline-Friendly**: Query output goes to `stdout`; banners, row counts, and errors go to `stderr`.

---

## Installation

### Windows Installer (`.msi`) — Recommended

Download `oxtan-<version>-windows-amd64.msi` (or `arm64.msi`) from the [Releases](https://github.com/Elitsuv/Oxtan/releases) page, run the installer, open a new terminal, and start using `oxtan`:

```powershell
oxtan --version
oxtan doctor
```

The installer places `oxtan.exe` under `Program Files\OxtanDB\`, adds it to your system `PATH`, and cleanly removes both on uninstall.

### Prebuilt Binaries (Linux / macOS / Windows)

Download the matching binary + `.sha256` checksum from [Releases](https://github.com/Elitsuv/Oxtan/releases) and place it on your `PATH`.

### Go Engine (Build or Install from Source)

```bash
go install github.com/Elitsuv/Oxtan/cmd/oxtan@latest
```

Or build a stripped binary from a cloned repo:
```bash
# Linux / macOS
go build -trimpath -ldflags="-s -w" -o oxtan ./cmd/oxtan

# Windows PowerShell
go build -trimpath -ldflags="-s -w" -o oxtan.exe ./cmd/oxtan
```

### Legacy Python Engine (`v0.1.5`)

```bash
pipx install git+https://github.com/Elitsuv/Oxtan.git
```
*(If `oxtan` is not recognized after `pip install --user`, run `python -m oxtan --help`.)*

---

## Quickstart

### 1. Add a Database Profile
```bash
oxtan add-db dev --host 127.0.0.1 --port 3306 --user root --database my_service
```
*(Prompts securely for your password.)*

### 2. Check Connectivity
```bash
oxtan doctor
```

### 3. List and Describe Tables
```bash
# List all tables (alias: t)
oxtan tables

# Inspect column schema (alias: s)
oxtan schema users
```

### 4. Peek and Count Data
```bash
# Preview first 5 rows (alias: p)
oxtan peek users --limit 5

# Quick row count
oxtan count users
```

### 5. Run Queries
```bash
# Read-only query (alias: q)
oxtan query "SELECT id, email, created_at FROM users WHERE active = %s" --param 1

# Export results as JSON or CSV
oxtan query "SELECT id, email FROM users" --format json > users.json
oxtan query "SELECT id, email FROM users" --format csv > users.csv

# Modify data with explicit confirmation
oxtan query "UPDATE users SET active = 0 WHERE id = 42" --write
```

---

## Command Reference

| Command | Alias | Description | Output Formats |
| :--- | :--- | :--- | :--- |
| `add-db` | - | Save a MySQL connection profile | - |
| `remove-db <name>` | - | Remove a local profile and clear the active selection if it was active | - |
| `use` | - | Switch the active connection profile | - |
| `dbs` | - | List all saved database profiles | table, json, csv |
| `current` | - | Display currently active profile | text |
| `tables` | `t` | List all tables in active database | table, json, csv |
| `schema` | `s` | Inspect column structure and types of a table | table, json, csv |
| `peek` | `p` | Preview the first N rows of a table (default: `5`) | table, json, csv |
| `count` | - | Count total rows in a table | text |
| `query` | `q` | Execute SQL query (read-only by default) | table, json, csv |
| `doctor` | - | Run environment and connectivity diagnostics | text |
| `about` | - | Display banner and quick command reference | text |

### Global Flags

- `--version`: Show tool version (`oxtan 0.2.0` on Go, `oxtan 0.1.5` on legacy Python) and exit.
- `--quiet`: Suppress banners, hints, and row counts.
- `--no-color`: Disable ANSI color codes (also respected via `NO_COLOR`).
- `--debug`: Show extra error details (full tracebacks on legacy Python).

---

## Piping & Stream Separation

- **`stdout`**: Query results, tables, JSON, CSV, row counts.
- **`stderr`**: Banners, status notes, warnings, errors.

```bash
# Pipe JSON into jq
oxtan query "SELECT id, name FROM users" --format json | jq '.[] | select(.id > 10)'

# Stream CSV into Unix tools
oxtan peek transactions --format csv | cut -d',' -f2
```

For full command details and CI usage (`OXTAN_PASSWORD`), see [docs/USER_GUIDE.md](docs/USER_GUIDE.md).

---

## Performance

| Engine | `--help` | `--version` | Runtime requirement |
| :--- | :---: | :---: | :--- |
| **Go `v0.2.0`** (`oxtan.exe`, Windows 11) | **~26 ms** | **~21 ms** | None (standalone binary) |
| **Python `v0.1.5`** (Python 3.13, Windows 11) | **~460 ms** wall (~272 ms import) | — | Python 3.10+ & `mysql-connector-python` |

- These figures measure CLI startup, not query execution latency. Queries stream directly over the MySQL wire protocol via `go-sql-driver/mysql` (Go) or `mysql-connector-python` (legacy Python).

---

## Security & Safety

**What Oxtan does:**
- Strict identifier validation (`^[a-zA-Z0-9_]+$`, max 64 chars) and backtick quoting on structured commands (`schema`, `peek`, `count`).
- Runs `query` inside `SET SESSION TRANSACTION READ ONLY` with `MultiStatements: false` and `AllowAllFiles: false` unless `--write` is passed.
- Has no `--password` CLI flag; `OXTAN_PASSWORD` is only read when stdin is non-interactive.
- Writes `~/.oxtan/profiles.json` atomically with `0o600` permissions on POSIX.
- Sanitizes terminal output (ANSI/control chars) and neutralizes CSV formula injection (CWE-1236) on string cells while preserving numeric values.

**Limits:**
- Passing `--write` runs raw SQL directly against MySQL — review destructive statements carefully before confirming.
- Passwords in `~/.oxtan/profiles.json` rely on filesystem permissions rather than an OS keyring (note: `--keyring` is currently supported only on the legacy Python engine; the Go engine fails closed with a clear message).
- This release has not been independently security audited.

**Recommended practices:**
- Connect with a database user that has only the privileges you need (for example, `SELECT`-only for inspection).
- Back up important data before running any `--write` statement.
- Try new connection profiles against a development database first.

To report a vulnerability or bug, please open an issue on the repository. Do not include passwords, connection strings, or private data in public issues.

---

## Dependencies & Driver Licenses

### Go Engine (`v0.2.0`)
- **`github.com/go-sql-driver/mysql`** (v1.8.1) — **MPL-2.0** (independent pure-Go MySQL wire-protocol driver; no Oracle code, no GPLv2).
- **`golang.org/x/term`** (v0.27.0) — **BSD-3-Clause** (masked password prompt and TTY detection).
- Transitive deps: `filippo.io/edwards25519` (BSD-3-Clause), `golang.org/x/sys` (BSD-3-Clause).

### Legacy Python Engine (`v0.1.5`)
- **`mysql-connector-python>=8.0.0`** — GPLv2 with the Universal FOSS Exception. Installed separately as a dependency and not bundled with or copied into OxtanDB.

See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for full attribution.

---

## Trademarks & Independence

OxtanDB is an independent open-source project and is not affiliated with, endorsed by, or sponsored by Oracle, MySQL, or Google. The names "MySQL" and "Go" are used only to describe the database and programming language this tool works with.

Oracle, Java, MySQL, and NetSuite are registered trademarks of Oracle and/or its affiliates. Go is a trademark of Google LLC. Other names may be trademarks of their respective owners.

## License & Author

Created by **Suvro Bhowmick** · [Apache License, Version 2.0](LICENSE)

This software is provided "as is", without warranties or conditions of any kind, as set out in the license.
