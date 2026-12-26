"""Output formatting for Oxtan CLI.

Supports table, json, and csv formatting.
Table formatting is hand-crafted with column alignment and cell truncation,
requiring zero third-party table dependencies and no pandas.
Data goes to stdout; row counts and notes go to stderr.
"""

import csv
import io
import json
import re
import sys
from typing import Any, Dict, Iterable, List, Sequence

_ANSI_ESCAPE_RE = re.compile(r"\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|\[[0-9;?]*[ -/]*[@-~])")
_CONTROL_CHAR_RE = re.compile(r"[\x00-\x1f\x7f]")
_CSV_FORMULA_PREFIXES = ("=", "+", "-", "@", "\t", "\r", "\n")


def _sanitize_terminal_text(text: str) -> str:
    """Strip ANSI escape sequences and control characters for safe terminal display."""
    s = text.replace("\r", " ").replace("\n", " ")
    s = _ANSI_ESCAPE_RE.sub("", s)
    return _CONTROL_CHAR_RE.sub("", s)


def _sanitize_csv_value(val: Any) -> Any:
    """Neutralize spreadsheet formula injection (CWE-1236) on string cells."""
    if not isinstance(val, str):
        return val
    # Strip NUL bytes because Python 3.10's csv.writer truncates C strings at \x00.
    cleaned = val.replace("\x00", "")
    stripped = cleaned.lstrip(" \t\r\n")
    if cleaned.startswith(_CSV_FORMULA_PREFIXES) or stripped.startswith(("=", "+", "-", "@")):
        return f"'{cleaned}"
    return cleaned


def truncate_cell(val: Any, max_width: int = 40) -> str:
    """Format and truncate a cell value for clean terminal display."""
    if val is None:
        return "NULL"
    if isinstance(val, (bytes, bytearray)):
        s = f"blob({len(val)}B)"
    else:
        s = _sanitize_terminal_text(str(val))

    if max_width <= 0:
        return ""
    if len(s) > max_width:
        if max_width < 4:
            return s[:max_width]
        return s[: max_width - 3] + "..."
    return s


def format_table(
    columns: Sequence[str],
    rows: Sequence[Dict[str, Any]],
    max_col_width: int = 40,
) -> str:
    """Format data as an aligned ASCII table.

    Maintains column headers even when rows is empty.
    """
    if not columns and rows:
        columns = list(rows[0].keys())

    raw_cols = list(columns)
    if not raw_cols:
        return "(no columns)"

    display_cols = [_sanitize_terminal_text(str(col)) for col in raw_cols]
    col_widths: Dict[str, int] = {disp: len(disp) for disp in display_cols}

    for row in rows:
        for raw_col, disp_col in zip(raw_cols, display_cols, strict=True):
            formatted = truncate_cell(row.get(raw_col), max_width=max_col_width)
            col_widths[disp_col] = max(col_widths[disp_col], len(formatted))

    header_parts = [disp.ljust(col_widths[disp]) for disp in display_cols]
    header_line = " | ".join(header_parts)
    separator_line = "-+-".join("-" * col_widths[disp] for disp in display_cols)

    lines = [header_line, separator_line]

    if not rows:
        lines.append("(0 rows)")
    else:
        for row in rows:
            row_parts = [
                truncate_cell(row.get(raw_col), max_width=max_col_width).ljust(col_widths[disp_col])
                for raw_col, disp_col in zip(raw_cols, display_cols, strict=True)
            ]
            lines.append(" | ".join(row_parts))

    return "\n".join(lines)


def format_json(rows: Sequence[Dict[str, Any]]) -> str:
    """Format rows as a JSON array."""

    def json_default(obj: Any) -> Any:
        if isinstance(obj, (bytes, bytearray)):
            return f"<blob: {len(obj)} bytes>"
        return str(obj)

    return json.dumps(list(rows), indent=2, default=json_default)


def format_csv(columns: Sequence[str], rows: Sequence[Dict[str, Any]]) -> str:
    """Format rows as CSV with a header row."""
    if not columns and rows:
        columns = list(rows[0].keys())

    output = io.StringIO()
    writer = csv.writer(output, lineterminator="\n")

    cols = list(columns)
    writer.writerow([_sanitize_csv_value(col) for col in cols])

    for row in rows:
        row_vals = []
        for col in cols:
            val = row.get(col)
            if val is None:
                row_vals.append("")
            elif isinstance(val, (bytes, bytearray)):
                row_vals.append(f"<blob: {len(val)} bytes>")
            else:
                row_vals.append(_sanitize_csv_value(val))
        writer.writerow(row_vals)

    return output.getvalue()


def safe_write(stream: Any, text: str) -> None:
    """Write text to stream safely, handling character encoding errors on legacy consoles."""
    try:
        stream.write(text)
    except UnicodeEncodeError:
        encoding = getattr(stream, "encoding", None) or "ascii"
        stream.write(text.encode(encoding, errors="replace").decode(encoding))


def print_results(
    columns: Sequence[str],
    rows: Sequence[Dict[str, Any]],
    fmt: str = "table",
    quiet: bool = False,
    out_stream: Any = None,
    err_stream: Any = None,
) -> None:
    """Output formatted results to stdout, and row count notes to stderr."""
    out = out_stream or sys.stdout
    err = err_stream or sys.stderr

    fmt = fmt.lower().strip()
    if fmt == "json":
        safe_write(out, format_json(rows) + "\n")
    elif fmt == "csv":
        safe_write(out, format_csv(columns, rows))
    else:
        safe_write(out, format_table(columns, rows) + "\n")
        if not quiet:
            row_count = len(rows)
            label = "1 row" if row_count == 1 else f"{row_count} rows"
            safe_write(err, f"({label})\n")


def stream_results(
    columns: Sequence[str],
    chunks: Iterable[Sequence[Dict[str, Any]]],
    fmt: str = "table",
    quiet: bool = False,
    out_stream: Any = None,
    err_stream: Any = None,
) -> None:
    """Stream formatted query results chunk-by-chunk for csv/json output.

    Table output collects rows so column widths remain aligned.
    """
    out = out_stream or sys.stdout
    err = err_stream or sys.stderr
    fmt_clean = fmt.lower().strip()

    if fmt_clean == "csv":
        cols = list(columns)
        buf = io.StringIO()
        writer = csv.writer(buf, lineterminator="\n")
        writer.writerow([_sanitize_csv_value(col) for col in cols])
        safe_write(out, buf.getvalue())
        for chunk in chunks:
            for row in chunk:
                buf.seek(0)
                buf.truncate(0)
                row_vals = []
                for col in cols:
                    val = row.get(col)
                    if val is None:
                        row_vals.append("")
                    elif isinstance(val, (bytes, bytearray)):
                        row_vals.append(f"<blob: {len(val)} bytes>")
                    else:
                        row_vals.append(_sanitize_csv_value(val))
                writer.writerow(row_vals)
                safe_write(out, buf.getvalue())
        return

    if fmt_clean == "json":

        def json_default(obj: Any) -> Any:
            if isinstance(obj, (bytes, bytearray)):
                return f"<blob: {len(obj)} bytes>"
            return str(obj)

        first = True
        safe_write(out, "[")
        for chunk in chunks:
            for row in chunk:
                if first:
                    safe_write(out, "\n  ")
                    first = False
                else:
                    safe_write(out, ",\n  ")
                safe_write(out, json.dumps(row, default=json_default))
        safe_write(out, "]\n" if first else "\n]\n")
        return

    rows: List[Dict[str, Any]] = []
    for chunk in chunks:
        rows.extend(chunk)
    print_results(columns, rows, fmt=fmt_clean, quiet=quiet, out_stream=out, err_stream=err)
