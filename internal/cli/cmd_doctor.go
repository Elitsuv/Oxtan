package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/Elitsuv/Oxtan/internal/core"
)

func emitCheck(passed bool, msg, hint string, quiet bool) bool {
	tag := "[PASS]"
	if !passed {
		tag = "[FAIL]"
	}
	fmt.Fprintf(os.Stdout, "%s %s\n", tag, msg)
	if !passed && hint != "" && !quiet {
		fmt.Fprintf(os.Stderr, "       Hint: %s\n", hint)
	}
	return passed
}

func cmdDoctor(ctx context.Context, pm *core.ProfileManager, gf globalFlags) (int, error) {
	allPassed := true
	emitCheck(true, fmt.Sprintf("Runtime: %s (%s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH), "", gf.quiet)
	emitCheck(true, "MySQL Driver: github.com/go-sql-driver/mysql (MPL-2.0)", "", gf.quiet)

	active, err := pm.GetActiveProfile()
	if err != nil {
		emitCheck(false, fmt.Sprintf("Active Profile: Error loading config (%v)", err), "Inspect ~/.oxtan/profiles.json.", gf.quiet)
		return 1, nil
	}
	if active == "" {
		emitCheck(false, "Active Profile: No active profile configured", "Add a profile with 'oxtan add-db <name> --database <db>' and activate with 'oxtan use <name>'.", gf.quiet)
		return 1, nil
	}
	name, p, err := pm.GetProfile(active)
	if err != nil {
		emitCheck(false, fmt.Sprintf("Active Profile: Corrupt configuration (%v)", err), "Inspect or re-create profile with 'oxtan add-db'.", gf.quiet)
		return 1, nil
	}
	emitCheck(true, fmt.Sprintf("Active Profile: '%s' (%s@%s:%d/%s)", name, p.User, p.Host, p.Port, p.Database), "", gf.quiet)

	ver, latencyMs, err := core.TestConnection(ctx, p)
	if err != nil {
		allPassed = false
		hint := "Verify host, port, credentials, and network status."
		var oxErr *core.OxtanError
		if errors.As(err, &oxErr) && oxErr.FixHint != "" {
			hint = oxErr.FixHint
		}
		emitCheck(false, fmt.Sprintf("MySQL Connection: %v", err), hint, gf.quiet)
	} else {
		emitCheck(true, fmt.Sprintf("MySQL Connection: Connected to MySQL %s (%.1fms round-trip)", ver, latencyMs), "", gf.quiet)
	}
	if !allPassed {
		return 1, nil
	}
	return 0, nil
}
