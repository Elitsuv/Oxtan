---
name: code-quality
description: >
  Assess code clarity, consistency, duplication, naming, and structure in the Oxtan
  project. Use when reviewing pull requests, style, readability, type annotations,
  or maintainability of Python code across src/ and tests/.
metadata:
  version: "1.0"
  domain: oxtan
---

# Code Quality Standards

Prefer clarity, small single-purpose functions, and consistency with existing Oxtan
conventions over cleverness or premature abstraction.

## When to Use This Skill

- Reviewing new or modified modules in `src/oxtan/` or tests in `tests/`.
- Checking for duplicated validation/formatting logic, oversized functions, or
  inconsistent CLI command structure.
- Verifying type annotations, docstrings, and alignment with `pyproject.toml` lint rules.

Do not use this skill for security audits (use `security`) or failure-mode analysis
(use `reliability`).

## Oxtan Conventions

- **Package layout:**
  - `src/oxtan/core/` — Pure domain logic (`connection.py`, `profiles.py`, `security.py`, `errors.py`). Must not depend on CLI argument parsing or terminal banners.
  - `src/oxtan/cli/` — Argument registry (`registry.py`), entry point (`main.py`), formatting (`output.py`), banner (`banner.py`).
  - `src/oxtan/commands/` — One file per CLI command (`setup(parser)` + `run(args, pm, quiet=False) -> int`).
- **Formatting & linting (`pyproject.toml`):**
  - Line length: `120`, target Python: `3.10+`.
  - Ruff rules: `E`, `F`, `W`, `I`, `B` (with `B008` ignored).
  - Mypy: `python_version = "3.10"`, `warn_return_any = true`, `warn_unused_configs = true`.
- **Stream separation:** Data goes to `stdout`; status notes, row counts, warnings, and
  errors go to `stderr` (and respect `--quiet`).

## Review Workflow

1. **Check module boundaries:** Ensure `core/` stays decoupled from `cli/` and `commands/`
   remain thin orchestrators.
2. **Scan for duplication:** Look for repeated validation, error mapping, or row-collection
   patterns that belong in a shared helper.
3. **Inspect control flow:** Prefer early returns and shallow nesting over deeply nested
   `if/else` blocks.
4. **Verify static checks:** Confirm `ruff check`, `ruff format --check`, and `mypy src/`
   pass cleanly without new `# type: ignore` suppressions unless justified.

## Evaluation Checklist

### 1. Structure & Modularity
- Does every command module follow the `setup(parser)` + `run(args, pm, quiet=False) -> int` contract?
- Are functions focused and readable without excessive nesting (>3 levels) or >50-line
  monoliths?
- Are variants handled via mappings/tables or shared helpers rather than repeated `if/elif` chains?

### 2. Naming & Clarity
- Do function, variable, and constant names match repo style (`_UPPER_SNAKE` for module regexes/constants, descriptive verbs for helpers)?
- Are docstrings concise and accurate (describing behaviour, parameters, and raised `OxtanError` types)?
- Are comments explaining *why* (non-obvious invariants, `# nosec` justifications), not *what*?

### 3. Duplication & Reuse
- Does new code reuse `oxtan.core.security` (`validate_identifier`, `quote_identifier`),
  `oxtan.cli.output` (`print_results`, `safe_write`), and `oxtan.core.errors`?
- Are repeated validation blocks extracted into private helpers (e.g. `_validate_profile_fields`)?

### 4. Type Safety & Python 3.10+ Idioms
- Do public functions and class methods have accurate type annotations?
- Are `zip(..., strict=True)` (Ruff `B905`), context managers, and `isinstance(..., bool)`
  guards used where appropriate?
- Are `# nosec` / `# type: ignore` comments scoped narrowly with specific codes?

## Guardrails

- Do not suggest large rewrites, class hierarchies, or third-party dependencies (`click`,
  `rich`, `pandas`, `pydantic`) — Oxtan intentionally keeps runtime dependencies minimal.
- Preserve existing comments and docstrings unrelated to the current change.
- Leave formatting nitpicks to `ruff format` unless they indicate a structural issue.

## Output Format

### Code Quality Findings

- `path/to/file.py:line` — Specific observation and why it hurts readability or maintainability.

### Consistency Issues

- Deviations from Oxtan's command, stream, typing, or module-boundary conventions.

### Suggested Improvements

- Small, focused, low-risk changes ordered by value.
