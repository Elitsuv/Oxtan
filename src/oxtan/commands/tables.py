"""tables command (alias: t): list tables in active database."""

import argparse

from oxtan.cli.output import print_results
from oxtan.core.connection import collect_rows, execute_query
from oxtan.core.profiles import ProfileManager


def setup(parser: argparse.ArgumentParser) -> None:
    """Setup arguments for tables command."""
    parser.description = "List all tables in the active database."
    parser.add_argument("--format", choices=["table", "json", "csv"], default="table", help="Output format")


def run(args: argparse.Namespace, pm: ProfileManager, quiet: bool = False) -> int:
    """Execute tables command."""
    _, prof = pm.get_profile()
    _, chunks = execute_query(prof, "SHOW TABLES", read_only=True)
    normalized_rows = [{"table": next(iter(r.values()), "")} for r in collect_rows(chunks)]
    print_results(["table"], normalized_rows, fmt=args.format, quiet=quiet)
    return 0
