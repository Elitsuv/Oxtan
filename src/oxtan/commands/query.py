"""query command (alias: q): run raw SQL queries with read-only safety."""

import argparse
import sys
from typing import Optional

from oxtan.cli.output import print_results
from oxtan.core.connection import collect_rows, execute_query
from oxtan.core.errors import UsageError
from oxtan.core.profiles import ProfileManager


def setup(parser: argparse.ArgumentParser) -> None:
    """Setup arguments for query command."""
    parser.description = "Execute a SQL query against the active database (READ-ONLY by default)."
    parser.add_argument("sql", help="SQL query string to execute")
    parser.add_argument(
        "--write", action="store_true", help="Allow modifying statements (INSERT, UPDATE, DELETE, etc.)"
    )
    parser.add_argument("--yes", "-y", action="store_true", help="Skip confirmation prompt for write operations")
    parser.add_argument(
        "--param", action="append", default=[], help="Bind parameter for query placeholders (repeatable)"
    )
    parser.add_argument("--format", choices=["table", "json", "csv"], default="table", help="Output format")


def _confirm_write(database: Optional[str]) -> bool:
    """Prompt interactively for write confirmation; requires --yes in non-TTY mode."""
    if not sys.stdin.isatty():
        raise UsageError(
            "Modifying queries in non-interactive mode require --yes.",
            fix_hint="Pass --yes to confirm changes.",
        )
    try:
        confirm = input(f"Execute modifying query on '{database}'? [y/N]: ").strip().lower()
    except EOFError:
        confirm = ""
    return confirm in ("y", "yes")


def run(args: argparse.Namespace, pm: ProfileManager, quiet: bool = False) -> int:
    """Execute query command."""
    _, prof = pm.get_profile()

    if args.write and not args.yes and not _confirm_write(prof.get("database")):
        sys.stderr.write("Operation cancelled.\n")
        return 0

    cols, chunks = execute_query(prof, args.sql, params=args.param, read_only=not args.write)
    print_results(cols, collect_rows(chunks), fmt=args.format, quiet=quiet)
    return 0
