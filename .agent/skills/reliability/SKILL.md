---
name: reliability
description: >
  Evaluate reliability, error handling, resource management, and failure modes in the
  Oxtan codebase. Use when reviewing stability, MySQL connection lifecycle, cursor
  cleanup, file I/O, or error-path behaviour before a change or release.
metadata:
  version: "1.0"
  domain: oxtan
---

# Reliability Standards

Make Oxtan behave predictably under failure: dropped MySQL connections, malformed
profiles, broken pipes, non-UTF-8 terminals, and missing dependencies must surface
clean, actionable errors without leaking resources or raw tracebacks.

## When to Use This Skill

- Reviewing changes to `src/oxtan/core/connection.py`, `src/oxtan/core/profiles.py`,
  `src/oxtan/core/errors.py`, or `src/oxtan/cli/main.py`.
- Auditing command handlers under `src/oxtan/commands/` for unhandled exceptions,
  broken-pipe behaviour, or missing cleanup.
- Investigating intermittent failures, hangs, timeouts, or Windows/POSIX differences.

Do not use this skill for pure style/naming reviews (use `code-quality`) or
vulnerability/injection audits (use `security`).

## Oxtan Reliability Architecture

- **Error hierarchy (`src/oxtan/core/errors.py`):** All expected failures inherit
  from `OxtanError(message, fix_hint)`: `ConfigurationError`, `ProfileNotFoundError`,
  `SecurityError`, `DatabaseConnectionError`, `QueryExecutionError`, `UsageError`.
- **Exit code contract (`src/oxtan/cli/main.py`):**
  - `0`: success
  - `1`: runtime / database / configuration error (`OxtanError` or unexpected `Exception`)
  - `2`: CLI usage error (`UsageError`)
  - `130`: `KeyboardInterrupt` (Ctrl+C)
- **Database lifecycle (`src/oxtan/core/connection.py`):** `get_connection` is a
  `@contextmanager` that lazy-imports `mysql.connector`, enforces `connection_timeout`,
  sets `SET SESSION TRANSACTION READ ONLY` when `read_only=True`, and closes `conn`
  in `finally`. `execute_query` closes `cursor` in `finally` and rolls back on error
  when `read_only=False`.
- **Profile storage (`src/oxtan/core/profiles.py`):** Uses `tempfile.mkstemp` in the
  target directory + `flush()` + `os.fsync()` + `os.replace()` for atomic writes.

## Review Workflow

1. **Trace resource lifetimes:** Check every `connect()`, `cursor()`, `open()`, and
   `tempfile.mkstemp()` call for guaranteed cleanup on both normal return and exception.
2. **Trace error propagation:** Verify driver/OS/JSON errors are mapped to the right
   `OxtanError` subclass with a concrete `fix_hint`, and never swallowed silently.
3. **Check stream & terminal boundaries:** Verify `stdout` (data) vs `stderr` (notes,
   hints, errors), `safe_write` fallback on legacy encodings, and `EOFError` /
   `KeyboardInterrupt` handling on interactive prompts.
4. **Check cross-platform behaviour:** Verify Windows vs POSIX paths (`os.name == "posix"`),
   `reconfigure(errors="replace")`, and subprocess timeouts.

## Evaluation Checklist

### 1. Resource Cleanup & Lifecycles
- Are MySQL connections and cursors always closed in `finally` blocks or context managers?
- On `mkstemp` write failure, is the temporary file removed in `except` without masking
  the original exception?
- Are transactions explicitly committed or rolled back when `read_only=False`?
- Does `execute_query` close the cursor before yielding/returning buffered chunks?

### 2. Error Handling & Recovery
- Are `mysql.connector` error codes (`1045`, `2002`/`2003`, `1049`, `2006`/`2013`, `1792`)
  mapped to clear `DatabaseConnectionError` / `QueryExecutionError` messages?
- Do broad `except Exception:` blocks exist only at top-level CLI boundaries (`main.py`,
  `doctor.py`) or cleanup paths (`# nosec B110`)?
- Are `EOFError` and `KeyboardInterrupt` handled cleanly during interactive `input()` or
  `getpass.getpass()` prompts?
- Does `--debug` print tracebacks to `stderr` while default mode prints single-line
  `Error:` + `Hint:`?

### 3. Input, Config & Dependency Edge Cases
- What happens if `profiles.json` is missing, empty, invalid JSON, a JSON array, or
  contains `null` / wrong-typed fields for `profiles`, `active`, or `port`?
- What happens if `mysql-connector-python` is not installed? Does `get_connection` /
  `doctor` fail with a clear install hint?
- What happens on empty result sets, `NULL` values, `bytes`/`bytearray` blobs, or
  queries with literal `%` and no `--param`?

### 4. Timeouts & Streaming
- Do `get_connection` (`timeout=10`) and `test_connection` (`timeout=5`) bound network
  connect latency?
- Are large result sets fetched with `fetchmany(chunk_size)` rather than unbounded
  `fetchall()`?

## Severity Rubric

| Severity | Label | Criteria |
| :--- | :--- | :--- |
| Critical | `ox: P0-critical` | Data corruption, unclosed connections/locks under normal flow, or silent write failure |
| High | `ox: P1-high` | Unhandled crash (`KeyError`, `AttributeError`, `EOFError`) on valid/corrupt user input or wrong exit code |
| Medium | `ox: P2-medium` | Missing `fix_hint`, swallowed non-critical error, or inconsistent Windows/POSIX behaviour |
| Low | `ox: P3-low` | Minor diagnostic improvement or edge-case polish |

## Guardrails

- Do not recommend adding retry loops on non-idempotent `--write` queries.
- Do not propose heavy async frameworks or external connection pools; Oxtan is a fast,
  short-lived CLI tool.
- Keep `OxtanError` messages single-line and actionable.

## Output Format

### Reliability Findings

- **[Severity]** `path/to/file.py:line` — Concrete failure mode, trigger condition, and impact.

### Risk Summary

- Brief assessment of connection, file I/O, and CLI error-path stability.

### Recommended Actions

1. Smallest useful fix first, ordered by impact and blast radius.
