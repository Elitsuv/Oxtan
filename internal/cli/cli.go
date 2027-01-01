package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/Elitsuv/Oxtan/internal/core"
	"github.com/Elitsuv/Oxtan/internal/version"
)

type globalFlags struct {
	quiet   bool
	noColor bool
	debug   bool
}

// Main runs the CLI and returns the process exit code (0 ok, 1 runtime, 2 usage, 130 SIGINT).
func Main(args []string) int {
	if len(args) == 0 {
		PrintBannerAndCheatSheet(false, false, os.Stdout)
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	gf, rest, showVersion, showHelp, err := extractGlobalFlags(args)
	if err != nil {
		writeError(err, gf.debug, gf.quiet)
		return 2
	}
	if showVersion {
		fmt.Fprintf(os.Stdout, "oxtan %s\n", version.Version)
		return 0
	}
	if showHelp || len(rest) == 0 {
		PrintBannerAndCheatSheet(gf.quiet, gf.noColor, os.Stdout)
		if !isTTY(os.Stdout) && showHelp {
			fmt.Fprint(os.Stdout, cheatSheet())
		}
		return 0
	}

	pm, err := core.NewProfileManager("")
	if err != nil {
		writeError(err, gf.debug, gf.quiet)
		return 1
	}

	code, err := dispatch(ctx, rest[0], rest[1:], pm, gf)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr)
		return 130
	}
	if err != nil {
		writeError(err, gf.debug, gf.quiet)
		var oxErr *core.OxtanError
		if errors.As(err, &oxErr) && oxErr.Kind == core.ErrKindUsage {
			return 2
		}
		return 1
	}
	return code
}

func dispatch(ctx context.Context, cmd string, args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	switch cmd {
	case "add-db":
		return cmdAddDB(args, pm, gf)
	case "remove-db":
		return cmdRemoveDB(args, pm, gf)
	case "use":
		return cmdUse(args, pm, gf)
	case "dbs":
		return cmdDBs(args, pm, gf)
	case "current":
		fs := newSubFlagSet("current")
		if err := parseSubFlags(fs, args); err != nil {
			return 2, err
		}
		return cmdCurrent(pm)
	case "tables", "t":
		return cmdTables(ctx, args, pm, gf)
	case "schema", "s":
		return cmdSchema(ctx, args, pm, gf)
	case "peek", "p":
		return cmdPeek(ctx, args, pm, gf)
	case "count":
		return cmdCount(ctx, args, pm)
	case "query", "q":
		return cmdQuery(ctx, args, pm, gf)
	case "doctor":
		fs := newSubFlagSet("doctor")
		if err := parseSubFlags(fs, args); err != nil {
			return 2, err
		}
		return cmdDoctor(ctx, pm, gf)
	case "about":
		PrintBannerAndCheatSheet(gf.quiet, gf.noColor, os.Stdout)
		return 0, nil
	default:
		return 2, core.NewUsageError(
			fmt.Sprintf("Unknown command '%s'.", cmd),
			"Run 'oxtan --help' for available commands and options.",
		)
	}
}

func writeError(err error, debug, quiet bool) {
	var oxErr *core.OxtanError
	if errors.As(err, &oxErr) {
		fmt.Fprintln(os.Stderr, oxErr.FormatError(!quiet))
		if debug {
			fmt.Fprintf(os.Stderr, "Debug: error kind=%d\n", oxErr.Kind)
		}
		return
	}
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	if !quiet {
		fmt.Fprintln(os.Stderr, "Hint: Run with --debug for more details.")
	}
}
