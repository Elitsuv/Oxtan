"""remove-db command: remove a saved connection profile."""

import argparse
import sys

from oxtan.core.errors import ProfileNotFoundError
from oxtan.core.profiles import ProfileManager


def setup(parser: argparse.ArgumentParser) -> None:
    """Set up arguments for remove-db."""
    parser.description = "Remove a local connection profile without changing the database."
    parser.add_argument("name", help="Name of the saved profile to remove")


def run(args: argparse.Namespace, pm: ProfileManager, quiet: bool = False) -> int:
    """Remove the named profile."""
    if not pm.delete_profile(args.name):
        raise ProfileNotFoundError(
            f"Profile '{args.name}' not found.",
            fix_hint="List available profiles with 'oxtan dbs'.",
        )
    if not quiet:
        sys.stderr.write(f"Removed profile '{args.name}'.\n")
    return 0
