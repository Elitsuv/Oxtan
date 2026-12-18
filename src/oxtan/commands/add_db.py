"""add-db command: add a new database connection profile."""

import argparse
import getpass
import os
import sys

from oxtan.core.errors import UsageError
from oxtan.core.profiles import ProfileManager


def setup(parser: argparse.ArgumentParser) -> None:
    """Setup arguments for add-db command."""
    parser.description = "Add a new database connection profile."
    parser.add_argument("name", nargs="?", default=None, help="Profile name (e.g. dev, staging, prod)")
    parser.add_argument("--name", dest="flag_name", default=None, help="Profile name (optional flag)")
    parser.add_argument("--host", default="localhost", help="Database host (default: localhost)")
    parser.add_argument("--port", type=int, default=3306, help="Database port (default: 3306)")
    parser.add_argument("--user", default="root", help="Database user (default: root)")
    parser.add_argument("--database", required=True, help="Database name")


def _read_password(user: str, host: str) -> str:
    """Read password from interactive prompt, or OXTAN_PASSWORD/stdin in non-TTY mode."""
    if not sys.stdin.isatty():
        env_pass = os.environ.get("OXTAN_PASSWORD")
        if env_pass is not None:
            return env_pass
        return sys.stdin.readline().rstrip("\r\n")

    try:
        return getpass.getpass(f"Enter password for {user}@{host}: ")
    except EOFError as e:
        raise UsageError(
            "Password input cancelled.",
            fix_hint="Re-run 'oxtan add-db' and enter a password or press Enter for empty.",
        ) from e


def run(args: argparse.Namespace, pm: ProfileManager, quiet: bool = False) -> int:
    """Execute add-db command."""
    profile_name = getattr(args, "name", None) or getattr(args, "flag_name", None)
    if not profile_name:
        raise UsageError(
            "Profile name is required.",
            fix_hint="Provide a profile name, e.g. 'oxtan add-db dev --database mydb'.",
        )

    password = _read_password(args.user, args.host)

    pm.save_profile(
        name=profile_name,
        host=args.host,
        port=args.port,
        user=args.user,
        password=password,
        database=args.database,
    )
    if not quiet:
        sys.stderr.write(f"Saved profile '{profile_name}'.\n")
    return 0
