"""Main CLI entrypoint for Oxtan."""

import contextlib
import sys
import traceback
from typing import List, Optional

from oxtan.cli.banner import print_banner_and_cheatsheet
from oxtan.cli.registry import CommandRegistry
from oxtan.commands import (
    about,
    add_db,
    count,
    current,
    dbs,
    doctor,
    peek,
    query,
    remove_db,
    schema,
    tables,
    use,
)
from oxtan.core.errors import OxtanError, UsageError
from oxtan.core.profiles import ProfileManager


def build_registry() -> CommandRegistry:
    """Build and populate the command registry."""
    registry = CommandRegistry()
    registry.register("add-db", add_db.setup, add_db.run)
    registry.register("remove-db", remove_db.setup, remove_db.run)
    registry.register("use", use.setup, use.run)
    registry.register("dbs", dbs.setup, dbs.run)
    registry.register("current", current.setup, current.run)
    registry.register("tables", tables.setup, tables.run, aliases=["t"])
    registry.register("schema", schema.setup, schema.run, aliases=["s"])
    registry.register("peek", peek.setup, peek.run, aliases=["p"])
    registry.register("count", count.setup, count.run)
    registry.register("query", query.setup, query.run, aliases=["q"])
    registry.register("doctor", doctor.setup, doctor.run)
    registry.register("about", about.setup, about.run)
    return registry


def _configure_stdio_streams() -> None:
    """Configure standard streams for graceful Unicode replacement on legacy consoles."""
    for stream in (sys.stdout, sys.stderr):
        if hasattr(stream, "reconfigure"):
            with contextlib.suppress(Exception):
                stream.reconfigure(errors="replace")


def _write_error(err: Exception, debug: bool, quiet: bool) -> None:
    """Write a formatted CLI error or traceback to stderr."""
    if debug:
        traceback.print_exc(file=sys.stderr)
    elif isinstance(err, OxtanError):
        sys.stderr.write(f"{err.format_error(include_hint=not quiet)}\n")
    else:
        sys.stderr.write(f"Error: {err}\n")
        if not quiet:
            sys.stderr.write("Hint: Run with --debug to inspect traceback.\n")


def main(args: Optional[List[str]] = None) -> int:
    """Oxtan CLI main function.

    Exit codes:
      0: ok
      1: runtime / database error
      2: usage error
      130: Ctrl+C (KeyboardInterrupt)
    """
    if args is None:
        args = sys.argv[1:]

    if not args:
        print_banner_and_cheatsheet(stream=sys.stdout)
        return 0

    _configure_stdio_streams()

    registry = build_registry()
    debug = "--debug" in args
    quiet = False

    try:
        parsed, run_func = registry.parse_args(args)
        debug = bool(parsed.debug)
        quiet = bool(parsed.quiet)
        if not parsed.command or run_func is None:
            print_banner_and_cheatsheet(quiet=parsed.quiet, no_color=parsed.no_color, stream=sys.stdout)
            return 0

        pm = ProfileManager()
        result = run_func(parsed, pm, quiet=parsed.quiet)
        return int(result) if result is not None else 0
    except BrokenPipeError:
        return 0
    except KeyboardInterrupt:
        sys.stderr.write("\n")
        return 130
    except UsageError as e:
        _write_error(e, debug, quiet)
        return 2
    except Exception as e:
        _write_error(e, debug, quiet)
        return 1


if __name__ == "__main__":
    sys.exit(main())
