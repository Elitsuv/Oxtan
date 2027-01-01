<p align="center">
  <img src="assets/oxtan.png" alt="OxtanDB Logo" width="120" />
</p>

<h1 align="center">Security Policy</h1>

OxtanDB is a command-line MySQL client designed to be **read-only by default** and fail-closed on untrusted identifiers, query modes, and terminal/CSV output.

---

## Supported Versions

| Version | Supported |
| :--- | :--- |
| `0.2.0` (Go engine) | Yes |
| `0.1.5` (legacy Python engine) | Yes (security fixes during transition) |
| `< 0.1.5` (`0.1.0-beta`–`0.1.4`) | No — please upgrade |

---

## Reporting a Vulnerability

Please **do not** disclose security vulnerabilities, exploit payloads, passwords, or private connection strings in public GitHub issues.

- **Preferred:** Use GitHub's **Security → Advisories → Report a vulnerability** (Private Vulnerability Reporting) on this repository if enabled.
- **Alternative:** Open a minimal issue titled `Security: private contact request` without technical details so a maintainer can coordinate a private channel.

When reporting, include:
1. A clear description of the issue and affected file/command.
2. Steps to reproduce or a minimal proof of concept.
3. The Oxtan version (`oxtan --version`) and Python/OS environment.

---

## Security Model & Scope

Oxtan enforces the following controls by design:

- **Read-only query default:** `oxtan query` runs with `SET SESSION TRANSACTION READ ONLY`, sets `allow_local_infile=False`, disables `MULTI_STATEMENTS` via `client_flags`, enforces a single-statement allowlist (`SELECT`, `SHOW`, `DESCRIBE`, `DESC`, `EXPLAIN`, `WITH`), unwraps conditional comments (`/*!...*/`), strips comments/literals, and blocks `INTO OUTFILE`/`DUMPFILE`, `LOAD DATA`, `SET`, `START TRANSACTION`, `BEGIN`, `COMMIT`, `ROLLBACK`, `XA`, `LOCK/UNLOCK TABLES`, `CALL`, `DO`, `HANDLER`, `PREPARE`, `EXECUTE`, `DEALLOCATE`, and `FLUSH` unless `--write` is explicitly passed.
- **Identifier & parameter safety:** Structured commands (`schema`, `peek`, `count`) validate table/column names against `^[a-zA-Z0-9_]+\Z` (max 64 chars) before backtick-quoting, and bind values via `%s` placeholders.
- **Credential protection:** There is no `--password` CLI flag; passwords are read via `getpass` (or `OXTAN_PASSWORD` / `stdin` only in non-TTY mode), written atomically with `0o600` permissions on POSIX, and scrubbed from driver error messages.
- **Output sanitization:** Table headers and cell values strip ANSI escape sequences and ASCII control characters; CSV string cells/headers neutralize spreadsheet formula triggers (`=`, `+`, `-`, `@`, `\t`, `\r`).

### Known Design Limits

- Passing `--write` executes raw SQL directly against MySQL — review destructive statements carefully before confirming.
- Saved credentials in `~/.oxtan/profiles.json` rely on OS filesystem permissions (`0o600` on POSIX) rather than an OS keyring.
- Use a least-privilege MySQL account (for example, `SELECT`-only) when inspecting production databases.
