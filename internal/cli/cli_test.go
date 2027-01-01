package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Elitsuv/Oxtan/internal/core"
)

func TestReorderInterspersedArgs(t *testing.T) {
	fs := newSubFlagSet("add-db")
	fs.String("host", "localhost", "")
	fs.Int("port", 3306, "")
	fs.String("database", "", "")
	fs.Bool("ssl-disabled", false, "")

	reordered := reorderInterspersedArgs(fs, []string{
		"dev",
		"--host", "127.0.0.1",
		"--ssl-disabled",
		"--port=3307",
		"--database", "mydb",
	})
	if err := fs.Parse(reordered); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if fs.Arg(0) != "dev" {
		t.Fatalf("expected positional 'dev', got %q", fs.Arg(0))
	}
	if fs.Lookup("host").Value.String() != "127.0.0.1" {
		t.Fatalf("expected host 127.0.0.1, got %s", fs.Lookup("host").Value.String())
	}
	if fs.Lookup("port").Value.String() != "3307" {
		t.Fatalf("expected port 3307, got %s", fs.Lookup("port").Value.String())
	}
	if fs.Lookup("database").Value.String() != "mydb" {
		t.Fatalf("expected database mydb, got %s", fs.Lookup("database").Value.String())
	}
	if fs.Lookup("ssl-disabled").Value.String() != "true" {
		t.Fatalf("expected ssl-disabled true, got %s", fs.Lookup("ssl-disabled").Value.String())
	}
}

func TestDispatchSubcommandsIsolatedHome(t *testing.T) {
	tmp := t.TempDir()
	pm, err := core.NewProfileManager(filepath.Join(tmp, "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("OXTAN_PASSWORD", "testpw")

	ctx := context.Background()

	// add-db with positional name BEFORE flags (matching README Quickstart)
	code, err := dispatch(ctx, "add-db", []string{"dev", "--host", "127.0.0.1", "--port", "3306", "--user", "ro", "--database", "sample"}, pm, globalFlags{quiet: true})
	if err != nil || code != 0 {
		t.Fatalf("add-db failed: code=%d err=%v", code, err)
	}

	// dbs json
	code, err = dispatch(ctx, "dbs", []string{"--format", "json"}, pm, globalFlags{quiet: true})
	if err != nil || code != 0 {
		t.Fatalf("dbs failed: code=%d err=%v", code, err)
	}

	// current
	code, err = dispatch(ctx, "current", nil, pm, globalFlags{quiet: true})
	if err != nil || code != 0 {
		t.Fatalf("current failed: code=%d err=%v", code, err)
	}

	// query --write without --yes fails in non-TTY test runner
	code, err = dispatch(ctx, "query", []string{"DELETE FROM users", "--write"}, pm, globalFlags{quiet: true})
	if err == nil || code != 2 {
		t.Fatalf("expected non-TTY --write without --yes to return (2, err), got (%d, %v)", code, err)
	}

	// invalid --format returns usage error (2)
	code, err = dispatch(ctx, "dbs", []string{"--format", "xml"}, pm, globalFlags{quiet: true})
	if err == nil || code != 2 {
		t.Fatalf("expected invalid format to return (2, err), got (%d, %v)", code, err)
	}

	// remove-db
	code, err = dispatch(ctx, "remove-db", []string{"dev"}, pm, globalFlags{quiet: true})
	if err != nil || code != 0 {
		t.Fatalf("remove-db failed: code=%d err=%v", code, err)
	}

	// unknown command returns 2
	code, err = dispatch(ctx, "nope", nil, pm, globalFlags{quiet: true})
	if err == nil || code != 2 {
		t.Fatalf("expected unknown command to return (2, err), got (%d, %v)", code, err)
	}

	// extra positional arg rejected cleanly
	code, err = dispatch(ctx, "remove-db", []string{"dev", "extra"}, pm, globalFlags{quiet: true})
	if err == nil || code != 2 {
		t.Fatalf("expected extra arg to return (2, err), got (%d, %v)", code, err)
	}

	// value-taking subcommand flags preserve values that look like global flags
	gf, rest, showVer, showHelp, err := extractGlobalFlags([]string{"query", "SELECT %s", "--param", "--quiet", "--param", "--version"})
	if err != nil || showVer || showHelp || gf.quiet {
		t.Fatalf("global flags leaked from --param values: gf=%+v ver=%v help=%v err=%v", gf, showVer, showHelp, err)
	}
	if len(rest) != 6 || rest[3] != "--quiet" || rest[5] != "--version" {
		t.Fatalf("unexpected rest args: %v", rest)
	}

	// subcommand --help returns flag.ErrHelp -> Main returns 0
	if got := Main([]string{"query", "--help"}); got != 0 {
		t.Fatalf("expected 'oxtan query --help' exit 0, got %d", got)
	}

	// version returns 0
	if got := Main([]string{"--version"}); got != 0 {
		t.Fatalf("expected 'oxtan --version' exit 0, got %d", got)
	}

	// confirm profile file written cleanly
	if _, err := os.Stat(pm.ConfigPath); err != nil {
		t.Fatalf("expected profiles.json to exist: %v", err)
	}
}
