---
name: security
description: >
  Review security posture of Oxtan including credential handling, SQL injection
  prevention, read-only enforcement, terminal/CSV sanitization, and profile storage
  permissions. Use when auditing or modifying security-sensitive code or config.
metadata:
  version: "1.0"
  domain: oxtan
---

# Security Standards

Security defaults in Oxtan must be strict, explicit, and fail-closed. Read-only mode
and identifier validation are core product guarantees, not best-effort hints.

## When to Use This Skill

- Auditing or modifying `src/oxtan/core/security.py`, `src/oxtan/core/connection.py`,
  `src/oxtan/core/profiles.py`, `src/oxtan/cli/output.py`, or `src/oxtan/commands/add_db.py`.
- Reviewing SQL construction, query parameter binding, credential storage/redaction,
  or output escaping.
- Running or triaging `bandit -r src/` and `pip-audit -r requirements.txt` findings.

Do not use this skill for general refactoring (use `code-quality`) or packaging/CI
upkeep (use `maintenance`).

## Oxtan Threat Model & Controls

- **SQL Identifiers (`src/oxtan/core/security.py`):** Table and column names are never
  parameterizable in MySQL. `validate_identifier` enforces `^[a-zA-Z0-9_]+\Z` and max
  length 64; `quote_identifier` wraps validated names in backticks.
- **Read-Only Default (`src/oxtan/core/connection.py`):** `query` defaults to
  `read_only=True`. Connection sets `SET SESSION TRANSACTION READ ONLY`, sets
  `allow_local_infile=False`, strips string/backtick literals and SQL comments, and
  blocks `INTO OUTFILE`/`DUMPFILE`, `LOAD DATA`, `SET`, `LOCK/UNLOCK TABLES`, and `CALL`.
- **Credential Protection (`profiles.py`, `add_db.py`, `connection.py`):**
  - Passwords are read via `getpass.getpass()` on TTY, or `OXTAN_PASSWORD` / `stdin`
    only when `not sys.stdin.isatty()`.
  - POSIX writes enforce `0o700` on `~/.oxtan` and `0o600` on `profiles.json`;
    `load_profiles` warns on permissive modes (`mode & 0o077`).
  - `_redact_secret` strips non-empty passwords from driver/query error messages.
- **Output Sanitization (`src/oxtan/cli/output.py`):**
  - `_sanitize_terminal_text` strips ANSI escape sequences and ASCII control chars
    from both table headers and cell values.
  - `_sanitize_csv_value` neutralizes CSV formula injection (CWE-1236) on string cells
    and headers starting with `=`, `+`, `-`, `@`, `\t`, or `\r`.

## Review Workflow

1. **Trace untrusted inputs:** Profile names, host/user/db fields, table/column names,
   raw SQL strings, `--param` values, and database-returned cell/column strings.
2. **Verify SQL & read-only boundaries:** Confirm zero raw string interpolation for
   values, strict identifier validation before quoting, and no comment/quote bypasses
   in `_validate_read_only_sql`.
3. **Verify credential boundaries:** Confirm passwords never appear in `stdout`,
   `stderr`, `current`, `dbs`, `doctor`, or exception messages.
4. **Run security tooling:** `bandit -r src/` and `pip-audit -r requirements.txt`.

## Evaluation Checklist

### 1. SQL Injection & Read-Only Enforcement
- Are all user-supplied table/column identifiers validated via `validate_identifier` /
  `quote_identifier` before SQL formatting?
- Are all data values bound via `%s` placeholders (or `IS NULL` for `None`)?
- Does `execute_query` pass `None` (not `()`) when `params` is empty, and keep
  `allow_local_infile=False`?
- Can SQL comments (`/*...*/`, `--`, `#`), doubled quotes (`''`, `""`), or session
  statements bypass read-only mode?

### 2. Credential & Profile Storage Safety
- Are CLI commands (`add-db`) avoiding `--password` flags that leak secrets in shell
  history and `ps` output?
- Are profile writes atomic (`mkstemp` + `os.replace`) with `0o600` on POSIX?
- Are error messages scrubbed with `_redact_secret(msg, str(password or ""))`?
- Are profile names validated against `^[a-zA-Z0-9_-]+$` (preventing path traversal or
  control characters)?

### 3. Output & Terminal Safety
- Are ANSI escapes and control chars stripped from **both** table cell values and
  column headers?
- Are CSV exports protected against spreadsheet formula injection (`=`, `+`, `-`, `@`,
  `\t`, `\r`) without corrupting numeric types?
- Are `--debug` tracebacks gated behind an explicit flag so stack internals are not
  exposed by default?

## Severity Rubric

| Severity | Label | Criteria |
| :--- | :--- | :--- |
| Critical | `ox: P0-critical` | SQL injection, read-only bypass allowing writes/file I/O, or plaintext password leak |
| High | `ox: P1-high` | Terminal escape injection, CSV formula injection, or permissive credential file creation |
| Medium | `ox: P2-medium` | Missing input validation, weak error redaction edge case, or unpinned risky dependency |
| Low | `ox: P3-low` | Defence-in-depth hardening or documentation of security assumptions |

## Guardrails

- Never weaken `validate_identifier` to allow spaces, dots, hyphens, or non-ASCII chars.
- Never add a `--password` CLI flag.
- Never suppress `bandit` findings with `# nosec` without documenting the exact reason.

## Output Format

### Security Findings

- **[Severity]** `path/to/file.py:line` — Vulnerability or bypass vector, impact, and exploit scenario.

### Current Strengths

- Controls already verified in the inspected files.

### Recommended Hardening

1. Minimal, high-value fixes ordered by severity.
