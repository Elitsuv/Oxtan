"""Unit tests for output formatting (table, json, csv)."""

import csv
import io
import json

from oxtan.cli.output import (
    format_csv,
    format_json,
    format_table,
    print_results,
    safe_write,
    stream_results,
    truncate_cell,
)


def test_truncate_cell():
    assert truncate_cell(None) == "NULL"
    assert truncate_cell("short") == "short"
    assert truncate_cell("a" * 50, max_width=10) == "aaaaaaa..."
    assert truncate_cell(b"binary_data") == "blob(11B)"
    assert truncate_cell("hello\nworld\r") == "hello world "


def test_truncate_cell_strips_ansi_and_control_chars():
    assert truncate_cell("\x1b[31mred\x1b[0m\x07") == "red"
    assert truncate_cell("\x1b]0;pwned\x07safe") == "safe"
    assert truncate_cell("München 🚀") == "München 🚀"


def test_format_table_aligned():
    columns = ["id", "username", "status"]
    rows = [
        {"id": 1, "username": "alice", "status": "active"},
        {"id": 2, "username": "bob_the_builder", "status": "pending"},
    ]
    table_str = format_table(columns, rows)
    lines = table_str.strip().split("\n")
    assert len(lines) == 4
    assert "id" in lines[0] and "username" in lines[0] and "status" in lines[0]
    assert "-+-" in lines[1]
    assert "alice" in lines[2]
    assert "bob_the_builder" in lines[3]


def test_format_table_empty_preserves_columns():
    columns = ["id", "username"]
    rows = []
    table_str = format_table(columns, rows)
    lines = table_str.strip().split("\n")
    assert len(lines) == 3
    assert "id" in lines[0] and "username" in lines[0]
    assert "-+-" in lines[1]
    assert "(0 rows)" in lines[2]


def test_format_table_nulls_and_unicode_and_wide():
    columns = ["id", "city", "emoji", "notes"]
    rows = [
        {"id": 1, "city": "München", "emoji": "🎉", "notes": None},
        {"id": 2, "city": "Tokyo", "emoji": "🚀", "notes": "w" * 60},
    ]
    table_str = format_table(columns, rows)
    assert "München" in table_str
    assert "🎉" in table_str
    assert "NULL" in table_str
    assert "..." in table_str


def test_format_json():
    rows = [
        {"id": 1, "name": "alice", "active": True, "balance": None},
        {"id": 2, "name": "München 🚀", "active": False, "data": b"blob_val"},
    ]
    json_str = format_json(rows)
    parsed = json.loads(json_str)
    assert parsed[0]["name"] == "alice"
    assert parsed[0]["balance"] is None
    assert parsed[1]["name"] == "München 🚀"
    assert "<blob: 8 bytes>" in parsed[1]["data"]

    # Empty
    assert json.loads(format_json([])) == []


def test_format_csv_with_blobs_and_nulls():
    columns = ["id", "name", "notes", "blob_col"]
    rows = [
        {"id": 1, "name": "alice", "notes": None, "blob_col": b"data"},
        {"id": 2, "name": "bob, jr.", "notes": "some notes", "blob_col": None},
    ]
    csv_str = format_csv(columns, rows)
    lines = csv_str.strip().split("\n")
    assert lines[0] == "id,name,notes,blob_col"
    assert lines[1] == "1,alice,,<blob: 4 bytes>"
    assert lines[2] == '2,"bob, jr.",some notes,'

    # Verify round-trip parsing
    reader = list(csv.reader(io.StringIO(csv_str)))
    assert len(reader) == 3
    assert reader[1][0] == "1"
    assert reader[2][1] == "bob, jr."


def test_safe_write_encoding_fallback():
    class MockLegacyStream:
        def __init__(self, encoding="ascii"):
            self.encoding = encoding
            self.buffer = []

        def write(self, s: str):
            # Test encoding to simulate ascii-only legacy console
            s.encode(self.encoding)
            self.buffer.append(s)

    stream = MockLegacyStream(encoding="ascii")
    # Writing ascii works normally
    safe_write(stream, "plain text\n")
    assert "plain text\n" in stream.buffer

    # Writing emoji/unicode falls back gracefully without raising UnicodeEncodeError
    safe_write(stream, "Hello 🚀 München\n")
    assert len(stream.buffer) == 2
    assert "Hello ? M?nchen" in stream.buffer[1]


def test_print_results_to_streams():
    columns = ["id", "name"]
    rows = [{"id": 1, "name": "alice"}]

    out = io.StringIO()
    err = io.StringIO()
    print_results(columns, rows, fmt="table", quiet=False, out_stream=out, err_stream=err)
    assert "alice" in out.getvalue()
    assert "(1 row)\n" in err.getvalue()

    # Quiet suppresses row counts on stderr
    out_q = io.StringIO()
    err_q = io.StringIO()
    print_results(columns, rows, fmt="table", quiet=True, out_stream=out_q, err_stream=err_q)
    assert "alice" in out_q.getvalue()
    assert err_q.getvalue() == ""


def test_stream_results_csv_and_json_and_table():
    columns = ["id", "name", "raw"]
    chunks = [
        [{"id": 1, "name": "=SUM(A1)", "raw": b"\x01\x02"}],
        [{"id": 2, "name": None, "raw": "ok"}],
    ]

    out_csv = io.StringIO()
    stream_results(columns, chunks, fmt="csv", out_stream=out_csv)
    csv_text = out_csv.getvalue()
    assert csv_text.startswith("id,name,raw\n")
    assert "'=SUM(A1)" in csv_text
    assert "<blob: 2 bytes>" in csv_text

    out_json = io.StringIO()
    stream_results(columns, chunks, fmt="json", out_stream=out_json)
    json_text = out_json.getvalue()
    assert json_text.startswith("[\n")
    assert json_text.endswith("\n]\n")
    assert "<blob: 2 bytes>" in json_text

    out_empty_json = io.StringIO()
    stream_results(columns, [], fmt="json", out_stream=out_empty_json)
    assert out_empty_json.getvalue() == "[]\n"

    out_table = io.StringIO()
    err_table = io.StringIO()
    stream_results(columns, chunks, fmt="table", quiet=False, out_stream=out_table, err_stream=err_table)
    assert "ok" in out_table.getvalue()
    assert "(2 rows)\n" in err_table.getvalue()


def test_format_table_sanitizes_column_headers():
    columns = ["\x1b[31mcol\x1b[0m\x07", "normal\ncol"]
    rows = [{"\x1b[31mcol\x1b[0m\x07": "val1", "normal\ncol": "val2"}]
    table_str = format_table(columns, rows)
    assert "\x1b" not in table_str
    assert "\x07" not in table_str
    assert "col" in table_str
    assert "normal col" in table_str


def test_truncate_cell_small_max_width():
    assert truncate_cell("abcdef", max_width=2) == "ab"
    assert truncate_cell("abcdef", max_width=0) == ""


def test_format_csv_neutralizes_formula_injection():
    columns = ["id", "formula", "neg_num"]
    rows = [
        {"id": 1, "formula": "=CMD|'/C calc'!A0", "neg_num": -42},
        {"id": 2, "formula": "+1+1", "neg_num": "@SUM(1,2)"},
    ]
    csv_str = format_csv(columns, rows)
    lines = csv_str.strip().split("\n")
    assert lines[1] == "1,'=CMD|'/C calc'!A0,-42"
    assert lines[2] == "2,'+1+1,\"'@SUM(1,2)\""

    spaced = format_csv(["val"], [{"val": " =1+1"}, {"val": "\x00+2"}])
    spaced_lines = spaced.strip().split("\n")
    assert spaced_lines[1] == "' =1+1"
    assert spaced_lines[2] == "'+2"
