package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProfileLifecycle(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "profiles.json")
	pm, err := NewProfileManager(tmp)
	if err != nil {
		t.Fatalf("NewProfileManager: %v", err)
	}

	if err := pm.SaveProfile("dev", Profile{
		Host:     "127.0.0.1",
		Port:     3306,
		User:     "reader",
		Password: "secret",
		Database: "app_dev",
	}); err != nil {
		t.Fatalf("SaveProfile dev: %v", err)
	}
	if err := pm.SaveProfile("staging", Profile{
		Host:     "10.0.0.2",
		Port:     3307,
		User:     "ro",
		Password: "",
		Database: "app_stage",
	}); err != nil {
		t.Fatalf("SaveProfile staging: %v", err)
	}

	active, err := pm.GetActiveProfile()
	if err != nil || active != "dev" {
		t.Fatalf("GetActiveProfile = (%q, %v), want (dev, nil)", active, err)
	}

	if err := pm.SetActiveProfile("staging"); err != nil {
		t.Fatalf("SetActiveProfile: %v", err)
	}
	name, prof, err := pm.GetProfile("")
	if err != nil || name != "staging" || prof.Database != "app_stage" || prof.Port != 3307 {
		t.Fatalf("GetProfile() = (%q, %+v, %v)", name, prof, err)
	}

	names, err := pm.ListProfiles()
	if err != nil || len(names) != 2 || names[0] != "dev" || names[1] != "staging" {
		t.Fatalf("ListProfiles() = (%v, %v)", names, err)
	}

	deleted, err := pm.DeleteProfile("staging")
	if err != nil || !deleted {
		t.Fatalf("DeleteProfile = (%v, %v), want (true, nil)", deleted, err)
	}
	active, _ = pm.GetActiveProfile()
	if active != "" {
		t.Fatalf("expected active profile cleared after delete, got %q", active)
	}
	deleted, err = pm.DeleteProfile("nonexistent")
	if err != nil || deleted {
		t.Fatalf("DeleteProfile nonexistent = (%v, %v), want (false, nil)", deleted, err)
	}
}

func TestLoadProfilesStrictValidation(t *testing.T) {
	cases := map[string]string{
		"corrupt json":   `{invalid json`,
		"array root":     `[1, 2, 3]`,
		"profiles null":  `{"profiles": null, "active": null}`,
		"active number":  `{"profiles": {}, "active": 123}`,
		"bad entry type": `{"profiles": {"b": "not-an-object"}, "active": "b"}`,
		"bool port":      `{"profiles": {"b": {"host":"h","port":true,"user":"u","database":"d"}}, "active": "b"}`,
		"string port":    `{"profiles": {"b": {"host":"h","port":"3306","user":"u","database":"d"}}, "active": "b"}`,
		"number pw":      `{"profiles": {"b": {"host":"h","port":3306,"user":"u","password":123,"database":"d"}}, "active": "b"}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "profiles.json")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			pm, err := NewProfileManager(path)
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = pm.GetProfile("")
			if err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}
}

func TestValidateProfileRejectsInvalidFieldsAndSSLCombo(t *testing.T) {
	disabled := true
	if _, _, err := ValidateProfile("prod", Profile{
		Host:        "db.example.com",
		Port:        3306,
		User:        "app",
		Database:    "prod",
		SSLDisabled: &disabled,
		SSLCA:       "/etc/ssl/ca.pem",
	}, ""); err == nil {
		t.Fatal("expected error combining ssl_disabled and ssl_ca")
	}
	if _, _, err := ValidateProfile("bad name", Profile{Host: "h", Port: 3306, User: "u", Database: "d"}, ""); err == nil {
		t.Fatal("expected error for space in profile name")
	}
	if _, _, err := ValidateProfile("dev", Profile{Host: "localhost\x1b[31m", Port: 3306, User: "u", Database: "d"}, ""); err == nil {
		t.Fatal("expected error for ANSI control char in host")
	}
	if _, _, err := ValidateProfile("dev", Profile{Host: "localhost", Port: 70000, User: "u", Database: "d"}, ""); err == nil {
		t.Fatal("expected error for out-of-range port")
	}
}

func TestGetProfileKeyringReturnsHelpfulError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	content := `{"active":"prod","profiles":{"prod":{"host":"db.example.com","port":3306,"user":"ro","database":"app","password_source":"keyring"}}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	pm, err := NewProfileManager(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := pm.GetProfile("prod"); err == nil {
		t.Fatal("expected error for keyring profile in Go engine")
	}
	name, meta, err := pm.GetProfileMetadata("prod")
	if err != nil || name != "prod" || meta.Host != "db.example.com" {
		t.Fatalf("GetProfileMetadata failed for keyring profile: name=%q meta=%+v err=%v", name, meta, err)
	}
}

func TestLoadProfilesStripsUTF8BOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"active":"dev","profiles":{"dev":{"host":"127.0.0.1","port":3306,"user":"ro","database":"app"}}}`)...)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	pm, err := NewProfileManager(path)
	if err != nil {
		t.Fatal(err)
	}
	name, prof, err := pm.GetProfile("")
	if err != nil || name != "dev" || prof.Database != "app" {
		t.Fatalf("expected BOM-prefixed profiles.json to load cleanly, got name=%q prof=%+v err=%v", name, prof, err)
	}
}
