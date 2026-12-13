---
name: maintenance
description: >
  Identify maintenance work including test coverage, packaging metadata, CI/CD
  workflows, documentation accuracy, and developer-experience improvements for
  Oxtan. Use for upkeep, release readiness, and hygiene tasks.
metadata:
  version: "1.0"
  domain: oxtan
---

# Maintenance Standards

Keep Oxtan easy to build, test, package, and release across Python 3.10–3.13 on both
Linux and Windows.

## When to Use This Skill

- Preparing a release or milestone (e.g. checking version consistency, packaging, and
  CI matrix health).
- Auditing test coverage (`--cov-fail-under=90`), subprocess tests, or mocked vs live
  integration test separation.
- Reviewing `README.md`, `docs/USER_GUIDE.md`, `.github/` templates, or `pyproject.toml`
  for drift against the actual CLI.

Do not use this skill for security audits (use `security`) or runtime failure analysis
(use `reliability`).

## Oxtan CI & Packaging Baseline

- **CI workflow (`.github/workflows/ci.yml`):** Matrix over `ubuntu-latest` and
  `windows-latest` on Python `3.10`, `3.11`, `3.12`, `3.13`. Runs:
  1. `ruff check src/ tests/`
  2. `ruff format --check src/ tests/`
  3. `mypy src/`
  4. `bandit -r src/`
  5. `pip-audit -r requirements.txt`
  6. `pytest tests/unit tests/cli --cov=oxtan --cov-report=term-missing --cov-fail-under=90`
  7. `python -m build`
- **Packaging (`pyproject.toml`, `requirements.txt`):** Uses `setuptools>=61.0` with
  dynamic version from `oxtan.__version__` (`src/oxtan/__init__.py`) and console
  script `oxtan = "oxtan.cli.main:main"`.
- **Test layout:**
  - `tests/unit/` — Fast, mocked unit tests (no live MySQL required).
  - `tests/cli/` — Subprocess CLI tests (`test_cli_subprocess.py`).
  - `tests/integration/` — Live MySQL tests (`@pytest.mark.integration`, gated by `OXTAN_TEST_DSN`).

## Review Workflow

1. **Check version & packaging sync:** Verify `src/oxtan/__init__.py`, `pyproject.toml`,
   `requirements.txt`, `banner.py`, and `README.md` agree on version, Python support,
   and dependencies.
2. **Check test coverage & gaps:** Inspect `coverage` output for uncovered branches in
   `src/oxtan/core/`, `src/oxtan/cli/`, and `src/oxtan/commands/`.
3. **Check docs vs CLI reality:** Compare `COMMAND_DESCRIPTIONS` in `registry.py` and
   `CHEAT_SHEET` in `banner.py` against `README.md` and `docs/USER_GUIDE.md`.
4. **Check GitHub hygiene:** Verify `.github/labels.yml`, `ISSUE_TEMPLATE/`, and
   `PULL_REQUEST_TEMPLATE.md` match current workflows.

## Evaluation Checklist

### 1. Test Health & Coverage
- Does `pytest tests/unit tests/cli --cov=oxtan --cov-fail-under=90` pass cleanly on
  both Windows and Linux?
- Are new bug fixes and security checks accompanied by regression tests?
- Do subprocess tests isolate `HOME`/`USERPROFILE` via `tempfile.TemporaryDirectory()`
  so they never touch `~/.oxtan/profiles.json`?

### 2. Packaging & Dependencies
- Are runtime dependencies in `pyproject.toml` and `requirements.txt` aligned and minimal?
- Does `python -m build` produce a valid wheel and sdist, and does `python -m oxtan`
  work as expected?
- Are ignored local artifacts (`.venv/`, `dist/`, `build/`, `.coverage`, caches) listed
  in `.gitignore`?

### 3. CI & Tooling Hygiene
- Do `ruff check`, `ruff format --check`, `mypy src/`, `bandit -r src/`, and `pip-audit`
  pass without warnings or unpinned breakage?
- Are `pytest` markers (`integration`) registered in `pyproject.toml` (`--strict-markers`)?

### 4. Documentation Accuracy
- Do documented commands, aliases (`t`, `s`, `p`, `q`), flags (`--format`, `--write`,
  `--yes`, `--param`, `--quiet`, `--no-color`, `--debug`), and exit codes match `main.py`
  and `registry.py`?

## Guardrails

- Keep maintenance PRs small, focused, and separate from feature or security changes.
- Do not introduce heavy dev/test dependencies unless clearly justified in CI.
- Never include real credentials or hostnames in test fixtures or documentation examples.

## Output Format

### Maintenance Findings

- Concrete gaps in tests, packaging, CI, or docs with exact file references.

### Priority Order

1. Highest impact / lowest effort items first.

### Suggested Scope

- Small, reviewable PRs (1–3 files each where possible).
