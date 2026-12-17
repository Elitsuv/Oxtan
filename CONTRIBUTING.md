<p align="center">
  <img src="assets/oxtan.png" alt="OxtanDB Logo" width="120" />
</p>

<h1 align="center">Contributing to OxtanDB</h1>

Thanks for taking the time to contribute to OxtanDB! Whether you're fixing a bug, tightening security, or improving docs, small and focused pull requests are always appreciated.

---

## Getting Started

1. **Fork & clone** the repository, then create a short, descriptive branch from `main`:
   ```bash
   git checkout -b fix/short-description
   # or: feat/short-description, docs/short-description
   ```

2. **Set up a virtual environment** (Python 3.10+):
   ```bash
   python -m venv .venv
   # Windows PowerShell:
   .\.venv\Scripts\Activate.ps1
   # macOS / Linux:
   source .venv/bin/activate

   pip install -e .
   pip install pytest pytest-cov pytest-timeout ruff mypy bandit pip-audit build
   ```

---

## Running Checks Locally

Every pull request runs the full CI matrix across Python `3.10`–`3.13` on Linux and Windows. Run these locally before pushing:

```bash
ruff check src/ tests/
ruff format --check src/ tests/
mypy src/
bandit -r src/
pytest tests/unit tests/cli --cov=oxtan --cov-report=term-missing --cov-fail-under=90
```

> **Note:** Unit and CLI tests mock MySQL and isolate `HOME`/`USERPROFILE` so they never require a live database or touch `~/.oxtan/profiles.json`. Live MySQL tests under `tests/integration/` are skipped unless `OXTAN_TEST_DSN` is set.

---

## Project Conventions

- **Keep dependencies minimal:** Oxtan intentionally depends only on `mysql-connector-python` at runtime. Please avoid adding new runtime packages.
- **Respect stream separation:** Command data (`table`, `json`, `csv`) goes to `stdout`; status notes, row counts, hints, and errors go to `stderr` (and must respect `--quiet`).
- **Preserve safety defaults:**
  - Always validate table/column identifiers via `oxtan.core.security` and bind data values with `%s` parameters.
  - Keep `query` read-only by default (`read_only=True`).
  - Never add a `--password` CLI flag or commit real hostnames, passwords, or connection strings in tests.

---

## Opening a Pull Request

1. Keep your diff focused on one issue or improvement.
2. Add or update unit tests covering your change so total coverage stays at or above **90%**.
3. Fill out the [PR template](.github/PULL_REQUEST_TEMPLATE.md) and reference the tracked issue (`Closes #<issue-number>`).
4. Wait for CI checks (`ruff`, `mypy`, `bandit`, `pip-audit`, `pytest`, `build`) to pass.

Need an easy place to start? Check open issues labeled **`good first issue`**.
