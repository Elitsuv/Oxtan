"""Connection profile management for Oxtan.

Profiles are stored in ~/.oxtan/profiles.json with atomic writes and
restricted permissions on POSIX systems (0o600).
"""

import contextlib
import json
import os
import re
import stat
import sys
import tempfile
from typing import Any, Dict, List, Optional, Tuple

from oxtan.core.errors import ConfigurationError, ProfileNotFoundError

_PROFILE_NAME_REGEX = re.compile(r"^[a-zA-Z0-9_-]+$")
_CONTROL_CHAR_RE = re.compile(r"[\x00-\x1f\x7f]")
_KEYRING_SERVICE = "oxtan"


def _load_keyring() -> Any:
    """Lazy-import optional keyring dependency."""
    try:
        import keyring
    except ImportError as e:
        raise ConfigurationError(
            "OS keyring support requires the 'keyring' package.",
            fix_hint="Install it with 'pip install keyring' or omit --keyring.",
        ) from e
    return keyring


class ProfileManager:
    """Manages database connection profiles."""

    def __init__(self, config_path: Optional[str] = None) -> None:
        if config_path:
            self.config_path = os.path.abspath(os.path.expanduser(config_path))
        else:
            self.config_path = os.path.abspath(os.path.expanduser("~/.oxtan/profiles.json"))

    def _ensure_dir(self) -> None:
        """Ensure the parent directory exists."""
        parent = os.path.dirname(self.config_path)
        if parent:
            os.makedirs(parent, mode=0o700, exist_ok=True)

    def _atomic_write(self, data: Dict[str, Any]) -> None:
        """Write configuration atomically using a temporary file and restricted permissions."""
        try:
            self._ensure_dir()
            parent = os.path.dirname(self.config_path)
            if os.name == "posix" and parent:
                os.chmod(parent, 0o700)
            serialized = json.dumps(data, indent=2)

            # Create temporary file in same directory for atomic replace
            fd, temp_path = tempfile.mkstemp(dir=parent, prefix="oxtan_", suffix=".tmp")
            try:
                with open(fd, "w", encoding="utf-8") as f:
                    f.write(serialized)
                    f.flush()
                    os.fsync(f.fileno())

                # Set 0o600 permissions on POSIX
                if os.name == "posix":
                    os.chmod(temp_path, 0o600)

                os.replace(temp_path, self.config_path)

                if os.name == "posix":
                    os.chmod(self.config_path, 0o600)
            except Exception:
                if os.path.exists(temp_path):
                    with contextlib.suppress(OSError):
                        os.remove(temp_path)
                raise
        except OSError as e:
            raise ConfigurationError(
                f"Failed to write configuration file '{self.config_path}': {e}",
                fix_hint="Check directory permissions or disk space.",
            ) from e

    def _warn_if_permissive_permissions(self) -> None:
        """Warn on POSIX when profiles.json is readable or writable by group/others."""
        if os.name != "posix":
            return
        try:
            mode = stat.S_IMODE(os.stat(self.config_path).st_mode)
        except OSError:
            return
        if mode & 0o077:
            sys.stderr.write(
                f"Warning: '{self.config_path}' has permissive mode {oct(mode)}. "
                "Run 'chmod 600' to protect credentials.\n"
            )

    def _validate_config_structure(self, data: Any) -> Dict[str, Any]:
        """Validate the top-level JSON structure of profiles.json."""
        if not isinstance(data, dict):
            raise ConfigurationError(
                "Profile configuration must be a JSON object.",
                fix_hint="Ensure the top-level element in profiles.json is an object.",
            )
        data.setdefault("profiles", {})
        data.setdefault("active", None)
        if not isinstance(data["profiles"], dict):
            raise ConfigurationError(
                "Profile configuration 'profiles' must be a JSON object.",
                fix_hint="Ensure 'profiles' in profiles.json is a JSON object.",
            )
        if data["active"] is not None and not isinstance(data["active"], str):
            raise ConfigurationError(
                "Profile configuration 'active' must be a string or null.",
                fix_hint="Ensure 'active' in profiles.json is a profile name or null.",
            )
        return data

    def load_profiles(self) -> Dict[str, Any]:
        """Load profiles from disk. Returns empty structure if file does not exist."""
        if not os.path.exists(self.config_path):
            return {"profiles": {}, "active": None}

        self._warn_if_permissive_permissions()

        try:
            with open(self.config_path, "r", encoding="utf-8") as f:
                data = json.load(f)
        except json.JSONDecodeError as e:
            raise ConfigurationError(
                f"Configuration file at '{self.config_path}' is corrupted: {e}",
                fix_hint=f"Fix the JSON syntax in {self.config_path} or delete it to reset.",
            ) from e
        except OSError as e:
            raise ConfigurationError(
                f"Failed to read configuration file: {e}",
                fix_hint="Check file read permissions.",
            ) from e

        return self._validate_config_structure(data)

    def validate_profile_name(self, name: str) -> str:
        """Validate profile name format."""
        if not name or not isinstance(name, str):
            raise ConfigurationError(
                "Profile name cannot be empty.",
                fix_hint="Provide an alphanumeric profile name, e.g. 'dev' or 'prod'.",
            )
        if len(name) > 64:
            raise ConfigurationError(
                f"Profile name '{name[:15]}...' exceeds 64 characters.",
                fix_hint="Use a shorter profile name.",
            )
        if not _PROFILE_NAME_REGEX.match(name):
            raise ConfigurationError(
                f"Invalid profile name '{name}'. Use letters, numbers, hyphens, and underscores only.",
                fix_hint="Remove spaces or special characters.",
            )
        return name

    def _validate_text_field(self, value: Any, label: str, hint: str) -> str:
        """Validate a non-empty profile string field free of control characters."""
        if not value or not isinstance(value, str) or not value.strip():
            raise ConfigurationError(f"{label} cannot be empty.", fix_hint=hint)
        if _CONTROL_CHAR_RE.search(value):
            raise ConfigurationError(f"{label} contains invalid control characters.", fix_hint=hint)
        return value.strip()

    def _validate_profile_fields(
        self,
        host: Any,
        port: Any,
        user: Any,
        database: Any,
        context_name: Optional[str] = None,
    ) -> Tuple[str, int, str, str]:
        """Validate required profile connection fields."""
        hint_suffix = f" Re-save with 'oxtan add-db {context_name}'." if context_name else ""
        clean_host = self._validate_text_field(host, "Host", f"Specify a valid hostname or IP.{hint_suffix}")
        if isinstance(port, bool) or not isinstance(port, int) or port < 1 or port > 65535:
            raise ConfigurationError(
                "Port must be an integer between 1 and 65535.",
                fix_hint=f"Use port 3306 for MySQL.{hint_suffix}",
            )
        clean_user = self._validate_text_field(user, "User", f"Specify a valid database username.{hint_suffix}")
        clean_db = self._validate_text_field(database, "Database name", f"Specify a valid database name.{hint_suffix}")
        return clean_host, port, clean_user, clean_db

    def _validate_ssl_options(
        self,
        ssl_ca: Any = None,
        ssl_verify_cert: Any = None,
        ssl_verify_identity: Any = None,
        ssl_disabled: Any = None,
        context_name: Optional[str] = None,
    ) -> Dict[str, Any]:
        """Validate optional TLS/SSL connection settings."""
        hint_suffix = f" Re-save with 'oxtan add-db {context_name}'." if context_name else ""
        opts: Dict[str, Any] = {}
        if ssl_ca is not None:
            opts["ssl_ca"] = self._validate_text_field(
                ssl_ca,
                "SSL CA path",
                f"Specify a valid CA certificate path.{hint_suffix}",
            )
        for field_name, value in (
            ("ssl_verify_cert", ssl_verify_cert),
            ("ssl_verify_identity", ssl_verify_identity),
            ("ssl_disabled", ssl_disabled),
        ):
            if value is not None:
                if not isinstance(value, bool):
                    raise ConfigurationError(
                        f"SSL option '{field_name}' must be a boolean.",
                        fix_hint=f"Pass true/false for {field_name}.{hint_suffix}",
                    )
                opts[field_name] = value
        if opts.get("ssl_disabled") and (
            opts.get("ssl_ca") or opts.get("ssl_verify_cert") or opts.get("ssl_verify_identity")
        ):
            raise ConfigurationError(
                "Cannot combine ssl_disabled with ssl_ca, ssl_verify_cert, or ssl_verify_identity.",
                fix_hint="Remove --ssl-disabled or omit certificate verification flags.",
            )
        return opts

    def validate_profile(
        self,
        name: str,
        host: Any,
        port: Any,
        user: Any,
        database: Any,
        ssl_ca: Any = None,
        ssl_verify_cert: Any = None,
        ssl_verify_identity: Any = None,
        ssl_disabled: Any = None,
    ) -> Tuple[str, str, int, str, str]:
        """Validate profile name, connection fields, and SSL options without writing to disk."""
        valid_name = self.validate_profile_name(name)
        clean_host, clean_port, clean_user, clean_db = self._validate_profile_fields(host, port, user, database)
        self._validate_ssl_options(
            ssl_ca=ssl_ca,
            ssl_verify_cert=ssl_verify_cert,
            ssl_verify_identity=ssl_verify_identity,
            ssl_disabled=ssl_disabled,
        )
        return valid_name, clean_host, clean_port, clean_user, clean_db

    def save_profile(
        self,
        name: str,
        host: str,
        port: int,
        user: str,
        password: str,
        database: str,
        use_keyring: bool = False,
        ssl_ca: Optional[str] = None,
        ssl_verify_cert: Optional[bool] = None,
        ssl_verify_identity: Optional[bool] = None,
        ssl_disabled: Optional[bool] = None,
    ) -> None:
        """Save or update a database connection profile."""
        valid_name = self.validate_profile_name(name)
        clean_host, clean_port, clean_user, clean_db = self._validate_profile_fields(host, port, user, database)
        ssl_opts = self._validate_ssl_options(
            ssl_ca=ssl_ca,
            ssl_verify_cert=ssl_verify_cert,
            ssl_verify_identity=ssl_verify_identity,
            ssl_disabled=ssl_disabled,
        )
        if password is None:
            password = ""  # nosec B105

        entry: Dict[str, Any] = {
            "host": clean_host,
            "port": clean_port,
            "user": clean_user,
            "database": clean_db,
        }
        entry.update(ssl_opts)

        if use_keyring:
            keyring = _load_keyring()
            try:
                keyring.set_password(_KEYRING_SERVICE, valid_name, password)
            except Exception as e:
                raise ConfigurationError(
                    f"Failed to store password in OS keyring for '{valid_name}': {e}",
                    fix_hint="Verify your OS keyring backend is unlocked, or omit --keyring.",
                ) from e
            entry["password_source"] = "keyring"  # nosec B105
        else:
            entry["password"] = password

        data = self.load_profiles()
        data["profiles"][valid_name] = entry

        # If no active profile, make this the active profile
        if not data.get("active"):
            data["active"] = valid_name

        self._atomic_write(data)

    def get_profile(self, name: Optional[str] = None) -> Tuple[str, Dict[str, Any]]:
        """Retrieve a profile by name, or the active profile if name is None.

        Returns:
            Tuple of (profile_name, profile_dict)
        """
        data = self.load_profiles()
        profiles = data.get("profiles", {})

        target_name = name
        if not target_name:
            target_name = data.get("active")
            if not target_name:
                raise ProfileNotFoundError(
                    "No active database profile selected.",
                    fix_hint="Use 'oxtan use <profile>' or 'oxtan add-db <profile>' to set one.",
                )

        if target_name not in profiles:
            raise ProfileNotFoundError(
                f"Profile '{target_name}' not found.",
                fix_hint="List available profiles with 'oxtan dbs' or create one with 'oxtan add-db'.",
            )

        raw_profile = profiles[target_name]
        if not isinstance(raw_profile, dict):
            raise ConfigurationError(
                f"Profile '{target_name}' is malformed.",
                fix_hint=f"Re-create it with 'oxtan add-db {target_name}'.",
            )

        self._validate_profile_fields(
            raw_profile.get("host"),
            raw_profile.get("port"),
            raw_profile.get("user"),
            raw_profile.get("database"),
            context_name=target_name,
        )
        ssl_opts = self._validate_ssl_options(
            ssl_ca=raw_profile.get("ssl_ca"),
            ssl_verify_cert=raw_profile.get("ssl_verify_cert"),
            ssl_verify_identity=raw_profile.get("ssl_verify_identity"),
            ssl_disabled=raw_profile.get("ssl_disabled"),
            context_name=target_name,
        )
        result = dict(raw_profile)
        result.update(ssl_opts)
        password_source = raw_profile.get("password_source")
        if password_source == "keyring":  # nosec B105
            keyring = _load_keyring()
            try:
                secret = keyring.get_password(_KEYRING_SERVICE, target_name)
            except Exception as e:
                raise ConfigurationError(
                    f"Failed to read password from OS keyring for '{target_name}': {e}",
                    fix_hint=(
                        f"Verify your OS keyring backend is unlocked, or re-save with 'oxtan add-db {target_name}'."
                    ),
                ) from e
            if secret is None:
                raise ConfigurationError(
                    f"No password found in OS keyring for profile '{target_name}'.",
                    fix_hint=f"Re-save the profile with 'oxtan add-db {target_name} --keyring'.",
                )
            result["password"] = secret
            return target_name, result

        password = raw_profile.get("password", "")
        if password is not None and not isinstance(password, str):
            raise ConfigurationError(
                f"Profile '{target_name}' has an invalid password field.",
                fix_hint=f"Re-save with 'oxtan add-db {target_name}'.",
            )
        if password is None:
            result["password"] = ""  # nosec B105
        return target_name, result

    def get_active_profile(self) -> Optional[str]:
        """Return the name of the currently active profile, or None."""
        data = self.load_profiles()
        return data.get("active")

    def set_active_profile(self, name: str) -> None:
        """Set the active profile name."""
        valid_name = self.validate_profile_name(name)
        data = self.load_profiles()
        if valid_name not in data.get("profiles", {}):
            raise ProfileNotFoundError(
                f"Profile '{valid_name}' does not exist.",
                fix_hint="Add this profile first with 'oxtan add-db' or check 'oxtan dbs'.",
            )
        data["active"] = valid_name
        self._atomic_write(data)

    def delete_profile(self, name: str) -> bool:
        """Delete a profile. If active profile is deleted, active is reset to None."""
        valid_name = self.validate_profile_name(name)
        data = self.load_profiles()
        if valid_name not in data.get("profiles", {}):
            return False

        raw_profile = data["profiles"].pop(valid_name)
        if isinstance(raw_profile, dict) and raw_profile.get("password_source") == "keyring":
            with contextlib.suppress(ConfigurationError, Exception):
                keyring = _load_keyring()
                keyring.delete_password(_KEYRING_SERVICE, valid_name)
        if data.get("active") == valid_name:
            data["active"] = None

        self._atomic_write(data)
        return True

    def list_profiles(self) -> List[str]:
        """Return list of all profile names sorted alphabetically."""
        data = self.load_profiles()
        return sorted(list(data.get("profiles", {}).keys()))
