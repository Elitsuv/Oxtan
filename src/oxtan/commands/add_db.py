"""add-db command: add a new database connection profile."""

import argparse
import getpass
import os
import sys

from oxtan.core.errors import ConfigurationError, UsageError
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
    parser.add_argument(
        "--keyring",
        action="store_true",
        help="Store password in the OS keyring instead of profiles.json (requires 'keyring' package)",
    )
    parser.add_argument("--ssl-ca", default=None, help="Path to CA certificate for TLS verification")
    parser.add_argument(
        "--ssl-verify-cert",
        action="store_true",
        default=None,
        help="Verify server TLS certificate",
    )
    parser.add_argument(
        "--ssl-verify-identity",
        action="store_true",
        default=None,
        help="Verify server hostname matches TLS certificate",
    )
    parser.add_argument(
        "--ssl-disabled",
        action="store_true",
        default=None,
        help="Disable TLS encryption for this profile (not recommended for remote hosts)",
    )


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
    positional_name = getattr(args, "name", None)
    flag_name = getattr(args, "flag_name", None)
    if positional_name is not None and flag_name is not None and positional_name != flag_name:
        raise UsageError(
            "Conflicting profile names were provided.",
            fix_hint="Pass the profile name once, either as a positional argument or with --name.",
        )
    profile_name = positional_name or flag_name
    if not profile_name:
        raise UsageError(
            "Profile name is required.",
            fix_hint="Provide a profile name, e.g. 'oxtan add-db dev --database mydb'.",
        )

    use_keyring = bool(getattr(args, "keyring", False))
    ssl_ca = getattr(args, "ssl_ca", None)
    ssl_verify_cert = getattr(args, "ssl_verify_cert", None)
    ssl_verify_identity = getattr(args, "ssl_verify_identity", None)
    ssl_disabled = getattr(args, "ssl_disabled", None)

    try:
        valid_name, clean_host, clean_port, clean_user, clean_db = pm.validate_profile(
            name=profile_name,
            host=args.host,
            port=args.port,
            user=args.user,
            database=args.database,
            ssl_ca=ssl_ca,
            ssl_verify_cert=ssl_verify_cert,
            ssl_verify_identity=ssl_verify_identity,
            ssl_disabled=ssl_disabled,
        )
    except ConfigurationError as e:
        raise UsageError(e.message, fix_hint=e.fix_hint) from e

    password = _read_password(clean_user, clean_host)

    pm.save_profile(
        name=valid_name,
        host=clean_host,
        port=clean_port,
        user=clean_user,
        password=password,
        database=clean_db,
        use_keyring=use_keyring,
        ssl_ca=ssl_ca,
        ssl_verify_cert=ssl_verify_cert,
        ssl_verify_identity=ssl_verify_identity,
        ssl_disabled=ssl_disabled,
    )
    if not quiet:
        sys.stderr.write(f"Saved profile '{valid_name}'.\n")
    return 0
