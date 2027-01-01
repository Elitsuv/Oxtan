package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

var (
	profileNameRE = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	controlCharRE = regexp.MustCompile(`[\x00-\x1f\x7f]`)
)

// Profile represents a single MySQL connection profile stored in ~/.oxtan/profiles.json.
type Profile struct {
	Host              string `json:"host"`
	Port              int    `json:"port"`
	User              string `json:"user"`
	Password          string `json:"password,omitempty"`
	PasswordSource    string `json:"password_source,omitempty"`
	Database          string `json:"database"`
	SSLCA             string `json:"ssl_ca,omitempty"`
	SSLVerifyCert     *bool  `json:"ssl_verify_cert,omitempty"`
	SSLVerifyIdentity *bool  `json:"ssl_verify_identity,omitempty"`
	SSLDisabled       *bool  `json:"ssl_disabled,omitempty"`
}

// ConfigFile is the top-level structure of ~/.oxtan/profiles.json.
type ConfigFile struct {
	Profiles map[string]Profile `json:"profiles"`
	Active   *string            `json:"active"`
}

// ProfileManager manages database connection profiles on disk.
type ProfileManager struct {
	ConfigPath string
}

// NewProfileManager returns a manager backed by configPath (or ~/.oxtan/profiles.json if empty).
func NewProfileManager(configPath string) (*ProfileManager, error) {
	if configPath != "" {
		abs, err := filepath.Abs(expandHome(configPath))
		if err != nil {
			return nil, NewConfigError(fmt.Sprintf("Invalid config path: %v", err), "Check the configuration path.")
		}
		return &ProfileManager{ConfigPath: abs}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, NewConfigError(fmt.Sprintf("Unable to determine home directory: %v", err), "Ensure HOME/USERPROFILE is set.")
	}
	return &ProfileManager{ConfigPath: filepath.Join(home, ".oxtan", "profiles.json")}, nil
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

func (pm *ProfileManager) warnIfPermissivePermissions() {
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(pm.ConfigPath)
	if err != nil {
		return
	}
	mode := info.Mode().Perm()
	if mode&0o077 != 0 {
		fmt.Fprintf(os.Stderr, "Warning: '%s' has permissive mode %#o. Run 'chmod 600' to protect credentials.\n", pm.ConfigPath, mode)
	}
}

func (pm *ProfileManager) atomicWrite(cfg *ConfigFile) error {
	parent := filepath.Dir(pm.ConfigPath)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return NewConfigError(
			fmt.Sprintf("Failed to create configuration directory '%s': %v", parent, err),
			"Check directory permissions or disk space.",
		)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(parent, 0o700)
	}

	serialized, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return NewConfigError(fmt.Sprintf("Failed to serialize configuration: %v", err), "")
	}
	serialized = append(serialized, '\n')

	tmp, err := os.CreateTemp(parent, "oxtan_*.tmp")
	if err != nil {
		return NewConfigError(
			fmt.Sprintf("Failed to write configuration file '%s': %v", pm.ConfigPath, err),
			"Check directory permissions or disk space.",
		)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := tmp.Write(serialized); err != nil {
		_ = tmp.Close()
		cleanup()
		return NewConfigError(fmt.Sprintf("Failed to write configuration file: %v", err), "Check disk space.")
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return NewConfigError(fmt.Sprintf("Failed to sync configuration file: %v", err), "Check disk space.")
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return NewConfigError(fmt.Sprintf("Failed to close temporary file: %v", err), "Check disk space.")
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(tmpPath, 0o600)
	}
	if err := os.Rename(tmpPath, pm.ConfigPath); err != nil {
		cleanup()
		return NewConfigError(
			fmt.Sprintf("Failed to replace configuration file '%s': %v", pm.ConfigPath, err),
			"Check directory permissions.",
		)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(pm.ConfigPath, 0o600)
	}
	return nil
}

// LoadProfiles reads and validates profiles.json. Returns an empty ConfigFile if missing.
func (pm *ProfileManager) LoadProfiles() (*ConfigFile, error) {
	if _, err := os.Stat(pm.ConfigPath); os.IsNotExist(err) {
		return &ConfigFile{Profiles: map[string]Profile{}, Active: nil}, nil
	}
	pm.warnIfPermissivePermissions()

	raw, err := os.ReadFile(pm.ConfigPath)
	if err != nil {
		return nil, NewConfigError(
			fmt.Sprintf("Failed to read configuration file: %v", err),
			"Check file read permissions.",
		)
	}
	// Strip UTF-8 BOM so files saved by Windows PowerShell/Notepad still parse cleanly.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, NewConfigError(
			fmt.Sprintf("Configuration file at '%s' is corrupted: %v", pm.ConfigPath, err),
			fmt.Sprintf("Fix the JSON syntax in %s or delete it to reset.", pm.ConfigPath),
		)
	}
	if top == nil {
		return nil, NewConfigError(
			"Profile configuration must be a JSON object.",
			"Ensure the top-level element in profiles.json is an object.",
		)
	}

	cfg := &ConfigFile{Profiles: map[string]Profile{}}
	if profRaw, ok := top["profiles"]; ok {
		trimmed := strings.TrimSpace(string(profRaw))
		if trimmed == "null" || !strings.HasPrefix(trimmed, "{") {
			return nil, NewConfigError(
				"Profile configuration 'profiles' must be a JSON object.",
				"Ensure 'profiles' in profiles.json is a JSON object.",
			)
		}
		if err := json.Unmarshal(profRaw, &cfg.Profiles); err != nil {
			return nil, NewConfigError(
				"Profile configuration 'profiles' must be a JSON object.",
				"Ensure 'profiles' in profiles.json is a JSON object.",
			)
		}
		if cfg.Profiles == nil {
			cfg.Profiles = map[string]Profile{}
		}
	}
	if actRaw, ok := top["active"]; ok && strings.TrimSpace(string(actRaw)) != "null" {
		var active string
		if err := json.Unmarshal(actRaw, &active); err != nil {
			return nil, NewConfigError(
				"Profile configuration 'active' must be a string or null.",
				"Ensure 'active' in profiles.json is a profile name or null.",
			)
		}
		cfg.Active = &active
	}
	return cfg, nil
}

// ValidateProfileName checks profile naming rules.
func ValidateProfileName(name string) (string, error) {
	if name == "" {
		return "", NewConfigError(
			"Profile name cannot be empty.",
			"Provide an alphanumeric profile name, e.g. 'dev' or 'prod'.",
		)
	}
	if len(name) > 64 {
		return "", NewConfigError(
			fmt.Sprintf("Profile name '%s...' exceeds 64 characters.", name[:15]),
			"Use a shorter profile name.",
		)
	}
	if !profileNameRE.MatchString(name) {
		return "", NewConfigError(
			fmt.Sprintf("Invalid profile name '%s'. Use letters, numbers, hyphens, and underscores only.", name),
			"Remove spaces or special characters.",
		)
	}
	return name, nil
}

func validateTextField(value, label, hint string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", NewConfigError(fmt.Sprintf("%s cannot be empty.", label), hint)
	}
	if controlCharRE.MatchString(value) {
		return "", NewConfigError(fmt.Sprintf("%s contains invalid control characters.", label), hint)
	}
	return trimmed, nil
}

// ValidateProfile validates profile name, required connection fields, and SSL options.
func ValidateProfile(name string, p Profile, contextName string) (string, Profile, error) {
	validName, err := ValidateProfileName(name)
	if err != nil {
		return "", Profile{}, err
	}
	hintSuffix := ""
	if contextName != "" {
		hintSuffix = fmt.Sprintf(" Re-save with 'oxtan add-db %s'.", contextName)
	}
	host, err := validateTextField(p.Host, "Host", "Specify a valid hostname or IP."+hintSuffix)
	if err != nil {
		return "", Profile{}, err
	}
	if p.Port < 1 || p.Port > 65535 {
		return "", Profile{}, NewConfigError(
			"Port must be an integer between 1 and 65535.",
			"Use port 3306 for MySQL."+hintSuffix,
		)
	}
	user, err := validateTextField(p.User, "User", "Specify a valid database username."+hintSuffix)
	if err != nil {
		return "", Profile{}, err
	}
	db, err := validateTextField(p.Database, "Database name", "Pass --database <db> with a valid database name."+hintSuffix)
	if err != nil {
		return "", Profile{}, err
	}
	sslCA := p.SSLCA
	if sslCA != "" {
		sslCA, err = validateTextField(sslCA, "SSL CA path", "Specify a valid CA certificate path."+hintSuffix)
		if err != nil {
			return "", Profile{}, err
		}
	}
	disabled := p.SSLDisabled != nil && *p.SSLDisabled
	if disabled && (sslCA != "" || (p.SSLVerifyCert != nil && *p.SSLVerifyCert) || (p.SSLVerifyIdentity != nil && *p.SSLVerifyIdentity)) {
		return "", Profile{}, NewConfigError(
			"Cannot combine ssl_disabled with ssl_ca, ssl_verify_cert, or ssl_verify_identity.",
			"Remove --ssl-disabled or omit certificate verification flags.",
		)
	}

	clean := Profile{
		Host:              host,
		Port:              p.Port,
		User:              user,
		Password:          p.Password,
		PasswordSource:    p.PasswordSource,
		Database:          db,
		SSLCA:             sslCA,
		SSLVerifyCert:     p.SSLVerifyCert,
		SSLVerifyIdentity: p.SSLVerifyIdentity,
		SSLDisabled:       p.SSLDisabled,
	}
	return validName, clean, nil
}

// SaveProfile validates and persists a profile to disk.
func (pm *ProfileManager) SaveProfile(name string, p Profile) error {
	validName, clean, err := ValidateProfile(name, p, "")
	if err != nil {
		return err
	}
	cfg, err := pm.LoadProfiles()
	if err != nil {
		return err
	}
	cfg.Profiles[validName] = clean
	if cfg.Active == nil || *cfg.Active == "" {
		active := validName
		cfg.Active = &active
	}
	return pm.atomicWrite(cfg)
}

// GetProfileMetadata returns a validated profile without requiring its secret
// to be readable (so `oxtan dbs` still lists keyring-backed profiles).
func (pm *ProfileManager) GetProfileMetadata(name string) (string, Profile, error) {
	cfg, err := pm.LoadProfiles()
	if err != nil {
		return "", Profile{}, err
	}
	raw, ok := cfg.Profiles[name]
	if !ok {
		return "", Profile{}, NewProfileNotFoundError(
			fmt.Sprintf("Profile '%s' not found.", name),
			"List available profiles with 'oxtan dbs' or create one with 'oxtan add-db'.",
		)
	}
	_, clean, err := ValidateProfile(name, raw, name)
	if err != nil {
		return "", Profile{}, err
	}
	return name, clean, nil
}

// GetProfile retrieves a named profile, or the active profile if name is empty.
func (pm *ProfileManager) GetProfile(name string) (string, Profile, error) {
	cfg, err := pm.LoadProfiles()
	if err != nil {
		return "", Profile{}, err
	}
	target := name
	if target == "" {
		if cfg.Active == nil || *cfg.Active == "" {
			return "", Profile{}, NewProfileNotFoundError(
				"No active database profile selected.",
				"Use 'oxtan use <profile>' or 'oxtan add-db <profile>' to set one.",
			)
		}
		target = *cfg.Active
	}
	raw, ok := cfg.Profiles[target]
	if !ok {
		return "", Profile{}, NewProfileNotFoundError(
			fmt.Sprintf("Profile '%s' not found.", target),
			"List available profiles with 'oxtan dbs' or create one with 'oxtan add-db'.",
		)
	}
	_, clean, err := ValidateProfile(target, raw, target)
	if err != nil {
		return "", Profile{}, err
	}
	if clean.PasswordSource == "keyring" {
		return "", Profile{}, NewConfigError(
			fmt.Sprintf("Profile '%s' uses OS keyring storage, which is not yet supported in the Go engine.", target),
			fmt.Sprintf("Re-save with 'oxtan add-db %s' without --keyring or pass OXTAN_PASSWORD.", target),
		)
	}
	return target, clean, nil
}

// GetActiveProfile returns the active profile name (empty string if unset).
func (pm *ProfileManager) GetActiveProfile() (string, error) {
	cfg, err := pm.LoadProfiles()
	if err != nil {
		return "", err
	}
	if cfg.Active == nil {
		return "", nil
	}
	return *cfg.Active, nil
}

// SetActiveProfile switches the active profile.
func (pm *ProfileManager) SetActiveProfile(name string) error {
	validName, err := ValidateProfileName(name)
	if err != nil {
		return err
	}
	cfg, err := pm.LoadProfiles()
	if err != nil {
		return err
	}
	if _, ok := cfg.Profiles[validName]; !ok {
		return NewProfileNotFoundError(
			fmt.Sprintf("Profile '%s' does not exist.", validName),
			"Add this profile first with 'oxtan add-db' or check 'oxtan dbs'.",
		)
	}
	cfg.Active = &validName
	return pm.atomicWrite(cfg)
}

// DeleteProfile removes a profile and clears active if it was selected.
func (pm *ProfileManager) DeleteProfile(name string) (bool, error) {
	validName, err := ValidateProfileName(name)
	if err != nil {
		return false, err
	}
	cfg, err := pm.LoadProfiles()
	if err != nil {
		return false, err
	}
	if _, ok := cfg.Profiles[validName]; !ok {
		return false, nil
	}
	delete(cfg.Profiles, validName)
	if cfg.Active != nil && *cfg.Active == validName {
		cfg.Active = nil
	}
	if err := pm.atomicWrite(cfg); err != nil {
		return false, err
	}
	return true, nil
}

// ListProfiles returns sorted profile names.
func (pm *ProfileManager) ListProfiles() ([]string, error) {
	cfg, err := pm.LoadProfiles()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(cfg.Profiles))
	for k := range cfg.Profiles {
		names = append(names, k)
	}
	sort.Strings(names)
	return names, nil
}
