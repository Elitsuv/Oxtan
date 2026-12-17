"""Unit tests for oxtan.cli.main and registry."""

from unittest.mock import MagicMock, patch

from oxtan import __version__
from oxtan.cli.main import build_registry, main
from oxtan.core.errors import OxtanError, UsageError


def test_build_registry():
    registry = build_registry()
    assert "add-db" in registry.commands
    assert "use" in registry.commands
    assert "tables" in registry.commands
    assert "t" in registry.aliases


def test_main_no_args(capsys, monkeypatch):
    monkeypatch.setattr("sys.stdout.isatty", lambda: True)
    ret = main([])
    assert ret == 0
    captured = capsys.readouterr()
    assert f"Oxtan v{__version__}" in captured.out


def test_main_keyboard_interrupt(monkeypatch):
    registry = build_registry()
    mock_run = MagicMock(side_effect=KeyboardInterrupt)
    registry.commands["dbs"] = mock_run

    with patch("oxtan.cli.main.build_registry", return_value=registry):
        ret = main(["dbs"])
        assert ret == 130


def test_main_usage_error(monkeypatch):
    registry = build_registry()
    mock_run = MagicMock(side_effect=UsageError("Bad flag", fix_hint="Use good flag"))
    registry.commands["dbs"] = mock_run

    with patch("oxtan.cli.main.build_registry", return_value=registry):
        ret = main(["dbs"])
        assert ret == 2


def test_main_oxtan_error(monkeypatch):
    registry = build_registry()
    mock_run = MagicMock(side_effect=OxtanError("Operation failed", fix_hint="Check server"))
    registry.commands["dbs"] = mock_run

    with patch("oxtan.cli.main.build_registry", return_value=registry):
        ret = main(["dbs"])
        assert ret == 1


def test_main_unexpected_exception(monkeypatch):
    registry = build_registry()
    mock_run = MagicMock(side_effect=RuntimeError("Surprise crash"))
    registry.commands["dbs"] = mock_run

    with patch("oxtan.cli.main.build_registry", return_value=registry):
        ret = main(["dbs"])
        assert ret == 1


def test_main_debug_prints_traceback(monkeypatch, capsys):
    registry = build_registry()
    mock_run = MagicMock(side_effect=OxtanError("Detailed failure"))
    registry.commands["dbs"] = mock_run

    with patch("oxtan.cli.main.build_registry", return_value=registry):
        ret = main(["dbs", "--debug"])
        assert ret == 1
        captured = capsys.readouterr()
        assert "Traceback (most recent call last):" in captured.err


def test_global_flags_work_before_and_after_subcommand():
    registry = build_registry()

    parsed_before, _ = registry.parse_args(["--quiet", "--no-color", "--debug", "dbs"])
    assert parsed_before.quiet is True
    assert parsed_before.no_color is True
    assert parsed_before.debug is True

    parsed_after, _ = registry.parse_args(["dbs", "--quiet", "--no-color", "--debug"])
    assert parsed_after.quiet is True
    assert parsed_after.no_color is True
    assert parsed_after.debug is True

    parsed_default, _ = registry.parse_args(["dbs"])
    assert parsed_default.quiet is False
    assert parsed_default.no_color is False
    assert parsed_default.debug is False


def test_main_broken_pipe_exits_cleanly():
    registry = build_registry()
    registry.commands["dbs"] = MagicMock(side_effect=BrokenPipeError)

    with patch("oxtan.cli.main.build_registry", return_value=registry):
        ret = main(["dbs"])
        assert ret == 0
