"""Unit tests for configuration and profile management."""

import json
import os
from types import SimpleNamespace
from unittest.mock import patch

import pytest

from oxtan.core.errors import ConfigurationError, ProfileNotFoundError
from oxtan.core.profiles import ProfileManager


def test_profile_empty_on_missing_file(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)
    data = pm.load_profiles()
    assert data["profiles"] == {}
    assert data["active"] is None
    assert pm.list_profiles() == []
    assert pm.get_active_profile() is None


def test_save_and_retrieve_profile(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    pm.save_profile(
        name="local_dev",
        host="localhost",
        port=3306,
        user="root",
        password="",  # Empty password must work
        database="test_db",
    )

    # Automatically set as active when first profile added
    assert pm.get_active_profile() == "local_dev"
    assert pm.list_profiles() == ["local_dev"]

    name, prof = pm.get_profile("local_dev")
    assert name == "local_dev"
    assert prof["host"] == "localhost"
    assert prof["port"] == 3306
    assert prof["user"] == "root"
    assert prof["password"] == ""
    assert prof["database"] == "test_db"

    # Default get_profile retrieves active
    active_name, active_prof = pm.get_profile()
    assert active_name == "local_dev"
    assert active_prof["database"] == "test_db"


def test_atomic_write_creates_valid_file(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "nested", "dir", "profiles.json")
    pm = ProfileManager(config_file)

    pm.save_profile("prod", "10.0.0.1", 3306, "admin", "secret", "proddb")
    assert os.path.exists(config_file)

    with open(config_file, "r", encoding="utf-8") as f:
        data = json.load(f)
    assert "prod" in data["profiles"]


def test_posix_permissions(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    with patch("os.name", "posix"):
        with patch("os.chmod") as mock_chmod:
            pm.save_profile("p", "host", 3306, "user", "pass", "db")
            # Ensure chmod with 0o600 was called
            calls = [call for call in mock_chmod.call_args_list if call[0][1] == 0o600]
            assert len(calls) >= 1


def test_corrupt_json_raises_configuration_error(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    with open(config_file, "w", encoding="utf-8") as f:
        f.write("{ invalid json")

    pm = ProfileManager(config_file)
    with pytest.raises(ConfigurationError) as exc_info:
        pm.load_profiles()
    assert "corrupted" in str(exc_info.value).lower()


def test_delete_active_profile_resets_active(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    pm.save_profile("p1", "host1", 3306, "u1", "pass", "db1")
    pm.save_profile("p2", "host2", 3306, "u2", "pass", "db2")

    pm.set_active_profile("p1")
    assert pm.get_active_profile() == "p1"

    # Delete active profile
    assert pm.delete_profile("p1") is True
    assert pm.get_active_profile() is None
    assert pm.list_profiles() == ["p2"]

    # Deleting non-existent profile returns False
    assert pm.delete_profile("non_existent") is False


def test_switch_active_profile(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    pm.save_profile("p1", "host1", 3306, "u1", "pass", "db1")
    pm.save_profile("p2", "host2", 3306, "u2", "pass", "db2")

    pm.set_active_profile("p2")
    assert pm.get_active_profile() == "p2"

    with pytest.raises(ProfileNotFoundError):
        pm.set_active_profile("unknown")


def test_profile_validation_errors(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    with pytest.raises(ConfigurationError):
        pm.save_profile("", "host", 3306, "u", "p", "d")

    with pytest.raises(ConfigurationError):
        pm.save_profile("a" * 65, "host", 3306, "u", "p", "d")

    with pytest.raises(ConfigurationError):
        pm.save_profile("bad name with spaces", "host", 3306, "u", "p", "d")

    with pytest.raises(ConfigurationError):
        pm.save_profile("p", "", 3306, "u", "p", "d")  # empty host

    with pytest.raises(ConfigurationError):
        pm.save_profile("p", "host", 99999, "u", "p", "d")  # invalid port

    with pytest.raises(ConfigurationError):
        pm.save_profile("p", "host", 3306, "", "p", "d")  # empty user

    with pytest.raises(ConfigurationError):
        pm.save_profile("p", "host", 3306, "u", "p", "")  # empty db


def test_default_config_path():
    pm = ProfileManager()
    assert ".oxtan" in pm.config_path


def test_profile_file_is_not_dict(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    with open(config_file, "w", encoding="utf-8") as f:
        f.write("[1, 2, 3]")
    pm = ProfileManager(config_file)
    with pytest.raises(ConfigurationError) as exc_info:
        pm.load_profiles()
    assert "must be a json object" in str(exc_info.value).lower()


def test_get_profile_when_no_active(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)
    with pytest.raises(ProfileNotFoundError) as exc_info:
        pm.get_profile()
    assert "no active database profile" in str(exc_info.value).lower()


def test_os_error_on_load(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)
    with open(config_file, "w", encoding="utf-8") as f:
        f.write("{}")
    with patch("builtins.open", side_effect=OSError("Read failure")):
        with pytest.raises(ConfigurationError) as exc_info:
            pm.load_profiles()
        assert "failed to read configuration" in str(exc_info.value).lower()


def test_profiles_with_similar_names(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    pm.save_profile("dev", "host_dev", 3306, "u1", "p1", "db1")
    pm.save_profile("dev-1", "host_dev1", 3306, "u2", "p2", "db2")
    pm.save_profile("dev_db", "host_devdb", 3306, "u3", "p3", "db3")

    assert pm.list_profiles() == ["dev", "dev-1", "dev_db"]
    name1, prof1 = pm.get_profile("dev")
    name2, prof2 = pm.get_profile("dev-1")
    name3, prof3 = pm.get_profile("dev_db")

    assert prof1["host"] == "host_dev"
    assert prof2["host"] == "host_dev1"
    assert prof3["host"] == "host_devdb"


def test_repeated_add_db_updates_profile(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    pm.save_profile("myprofile", "host1", 3306, "user1", "pass1", "db1")
    _, prof_before = pm.get_profile("myprofile")
    assert prof_before["host"] == "host1"

    # Update with new host and port
    pm.save_profile("myprofile", "host2", 3307, "user2", "pass2", "db2")
    _, prof_after = pm.get_profile("myprofile")
    assert prof_after["host"] == "host2"
    assert prof_after["port"] == 3307


def test_atomic_write_os_error_handling(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    with patch("tempfile.mkstemp", side_effect=OSError("Permission denied on read-only directory")):
        with pytest.raises(ConfigurationError) as exc_info:
            pm.save_profile("dev", "localhost", 3306, "root", "", "test")
        assert "failed to write configuration" in str(exc_info.value).lower()


def test_posix_loose_permissions_warns(temp_profile_dir, capsys):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)
    pm.save_profile("dev", "localhost", 3306, "root", "pass", "test")

    with patch("os.name", "posix"):
        with patch("os.stat", return_value=SimpleNamespace(st_mode=0o100644)):
            data = pm.load_profiles()

    assert "dev" in data["profiles"]
    err = capsys.readouterr().err
    assert "permissive mode" in err.lower()
    assert "chmod 600" in err.lower()


def test_get_profile_validates_corrupt_entry_fields(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    for bad_entry in [
        "not-a-dict",
        {"port": 3306, "user": "root", "database": "db"},
        {"host": "localhost", "port": "3306", "user": "root", "database": "db"},
        {"host": "localhost", "port": True, "user": "root", "database": "db"},
    ]:
        with open(config_file, "w", encoding="utf-8") as f:
            json.dump({"profiles": {"broken": bad_entry}, "active": "broken"}, f)
        with pytest.raises(ConfigurationError):
            pm.get_profile("broken")


def test_set_and_delete_profile_validate_name(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    with pytest.raises(ConfigurationError):
        pm.set_active_profile("bad name")

    with pytest.raises(ConfigurationError):
        pm.delete_profile("bad name")


def test_get_profile_validates_password_type(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    with open(config_file, "w", encoding="utf-8") as f:
        json.dump(
            {
                "profiles": {
                    "bad_pw": {"host": "localhost", "port": 3306, "user": "root", "password": 123, "database": "db"}
                },
                "active": "bad_pw",
            },
            f,
        )
    with pytest.raises(ConfigurationError):
        pm.get_profile("bad_pw")

    with open(config_file, "w", encoding="utf-8") as f:
        json.dump(
            {
                "profiles": {
                    "none_pw": {"host": "localhost", "port": 3306, "user": "root", "password": None, "database": "db"}
                },
                "active": "none_pw",
            },
            f,
        )
    _, prof = pm.get_profile("none_pw")
    assert prof["password"] == ""


def test_save_and_load_reject_control_characters_in_fields(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    with pytest.raises(ConfigurationError, match="control characters"):
        pm.save_profile("dev", "localhost\x1b[31m", 3306, "root", "", "db")

    with pytest.raises(ConfigurationError, match="control characters"):
        pm.save_profile("dev", "localhost", 3306, "root\n", "", "db")

    with pytest.raises(ConfigurationError, match="control characters"):
        pm.save_profile("dev", "localhost", 3306, "root", "", "db\x07")


def test_load_profiles_rejects_invalid_profiles_or_active_type(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    with open(config_file, "w", encoding="utf-8") as f:
        json.dump({"profiles": None, "active": None}, f)
    with pytest.raises(ConfigurationError):
        pm.load_profiles()

    with open(config_file, "w", encoding="utf-8") as f:
        json.dump({"profiles": {}, "active": 123}, f)
    with pytest.raises(ConfigurationError):
        pm.load_profiles()


def test_save_profile_rejects_bool_port_and_whitespace_fields(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    with pytest.raises(ConfigurationError):
        pm.save_profile("dev", "localhost", True, "root", "", "db")  # type: ignore[arg-type]

    with pytest.raises(ConfigurationError):
        pm.save_profile("dev", "   ", 3306, "root", "", "db")

    with pytest.raises(ConfigurationError):
        pm.save_profile("dev", "localhost", 3306, "   ", "", "db")

    with pytest.raises(ConfigurationError):
        pm.save_profile("dev", "localhost", 3306, "root", "", "   ")


def test_profile_keyring_roundtrip_and_delete(temp_profile_dir, monkeypatch):
    import sys
    from unittest.mock import MagicMock

    store = {}
    mock_keyring = MagicMock()
    mock_keyring.set_password.side_effect = lambda svc, user, pwd: store.__setitem__((svc, user), pwd)
    mock_keyring.get_password.side_effect = lambda svc, user: store.get((svc, user))
    mock_keyring.delete_password.side_effect = lambda svc, user: store.pop((svc, user), None)
    monkeypatch.setitem(sys.modules, "keyring", mock_keyring)

    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)
    pm.save_profile("prod", "db.example.com", 3306, "ro_user", "top_secret", "app", use_keyring=True)

    with open(config_file, "r", encoding="utf-8") as f:
        raw = json.load(f)
    assert "password" not in raw["profiles"]["prod"]
    assert raw["profiles"]["prod"]["password_source"] == "keyring"

    _, prof = pm.get_profile("prod")
    assert prof["password"] == "top_secret"

    assert pm.delete_profile("prod") is True
    assert ("oxtan", "prod") not in store


def test_profile_keyring_missing_secret_raises(temp_profile_dir, monkeypatch):
    import sys
    from unittest.mock import MagicMock

    mock_keyring = MagicMock()
    mock_keyring.get_password.return_value = None
    monkeypatch.setitem(sys.modules, "keyring", mock_keyring)

    config_file = os.path.join(temp_profile_dir, "profiles.json")
    with open(config_file, "w", encoding="utf-8") as f:
        json.dump(
            {
                "active": "prod",
                "profiles": {
                    "prod": {
                        "host": "db.example.com",
                        "port": 3306,
                        "user": "ro",
                        "database": "app",
                        "password_source": "keyring",
                    }
                },
            },
            f,
        )

    pm = ProfileManager(config_file)
    with pytest.raises(ConfigurationError, match="No password found in OS keyring"):
        pm.get_profile("prod")


def test_profile_ssl_options_validation(temp_profile_dir):
    config_file = os.path.join(temp_profile_dir, "profiles.json")
    pm = ProfileManager(config_file)

    pm.save_profile(
        "tls",
        "db.example.com",
        3306,
        "ro",
        "pw",
        "app",
        ssl_ca="/etc/ssl/ca.pem",
        ssl_verify_cert=True,
        ssl_verify_identity=True,
    )
    _, prof = pm.get_profile("tls")
    assert prof["ssl_ca"] == "/etc/ssl/ca.pem"
    assert prof["ssl_verify_cert"] is True
    assert prof["ssl_verify_identity"] is True

    with pytest.raises(ConfigurationError, match="Cannot combine ssl_disabled"):
        pm.save_profile(
            "bad_tls",
            "db.example.com",
            3306,
            "ro",
            "pw",
            "app",
            ssl_ca="/etc/ssl/ca.pem",
            ssl_disabled=True,
        )

    with pytest.raises(ConfigurationError, match="must be a boolean"):
        pm.save_profile(
            "bad_bool",
            "db.example.com",
            3306,
            "ro",
            "pw",
            "app",
            ssl_verify_cert="yes",  # type: ignore[arg-type]
        )
