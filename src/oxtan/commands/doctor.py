"""doctor command: diagnose environment, configuration, and connectivity."""

import argparse
import sys

from oxtan.core.connection import test_connection
from oxtan.core.profiles import ProfileManager


def setup(parser: argparse.ArgumentParser) -> None:
    """Setup arguments for doctor command."""
    parser.description = "Run diagnostic checks on environment and active database connection."


def _emit_check(passed: bool, message: str, hint: str = "", quiet: bool = False) -> bool:
    """Write a diagnostic check line to stdout and an optional hint to stderr."""
    tag = "[PASS]" if passed else "[FAIL]"
    sys.stdout.write(f"{tag} {message}\n")
    if not passed and hint and not quiet:
        sys.stderr.write(f"       Hint: {hint}\n")
    return passed


def run(args: argparse.Namespace, pm: ProfileManager, quiet: bool = False) -> int:
    """Execute doctor command."""
    all_passed = True

    py_ver = f"{sys.version_info[0]}.{sys.version_info[1]}.{sys.version_info[2]}"
    if sys.version_info >= (3, 10):
        _emit_check(True, f"Python version: {py_ver}")
    else:
        all_passed = False
        _emit_check(
            False,
            f"Python version: {py_ver} (requires Python 3.10+)",
            hint="Upgrade your Python installation to Python 3.10 or newer.",
            quiet=quiet,
        )

    try:
        import mysql.connector

        driver_ver = getattr(mysql.connector, "__version__", "installed")
        _emit_check(True, f"MySQL Driver: mysql-connector-python {driver_ver}")
    except ImportError:
        all_passed = False
        _emit_check(
            False,
            "MySQL Driver: mysql-connector-python is not installed",
            hint="Install runtime dependencies with 'pip install .'.",
            quiet=quiet,
        )

    active_name = pm.get_active_profile()
    if not active_name:
        _emit_check(
            False,
            "Active Profile: No active profile configured",
            hint="Add a profile with 'oxtan add-db <name>' and activate with 'oxtan use <name>'.",
            quiet=quiet,
        )
        return 1

    try:
        name, prof = pm.get_profile(active_name)
        target = f"{prof.get('user')}@{prof.get('host')}:{prof.get('port')}/{prof.get('database')}"
        _emit_check(True, f"Active Profile: '{name}' ({target})")
    except Exception as e:
        _emit_check(
            False,
            f"Active Profile: Corrupt configuration ({e})",
            hint="Inspect or re-create profile with 'oxtan add-db'.",
            quiet=quiet,
        )
        return 1

    try:
        success, server_ver, latency_ms = test_connection(prof)
        if success:
            _emit_check(True, f"MySQL Connection: Connected to MySQL {server_ver} ({latency_ms:.1f}ms round-trip)")
        else:
            all_passed = False
            _emit_check(
                False,
                "MySQL Connection: Could not verify server version",
                hint="Check database server health.",
                quiet=quiet,
            )
    except Exception as e:
        all_passed = False
        hint = getattr(e, "fix_hint", "Verify host, port, credentials, and network status.")
        _emit_check(False, f"MySQL Connection: {e}", hint=hint, quiet=quiet)

    return 0 if all_passed else 1
