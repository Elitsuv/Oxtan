package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"

	"github.com/Elitsuv/Oxtan/internal/core"
	"github.com/Elitsuv/Oxtan/internal/version"
	"golang.org/x/term"
)

type globalFlags struct {
	quiet   bool
	noColor bool
	debug   bool
}

type repeatableFlag []string

func (r *repeatableFlag) String() string { return strings.Join(*r, ",") }
func (r *repeatableFlag) Set(v string) error {
	*r = append(*r, v)
	return nil
}

// Main is the Oxtan CLI entrypoint.
// Exit codes: 0 ok, 1 runtime/db error, 2 usage error, 130 SIGINT.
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

	cmd := rest[0]
	cmdArgs := rest[1:]

	pm, err := core.NewProfileManager("")
	if err != nil {
		writeError(err, gf.debug, gf.quiet)
		return 1
	}

	code, err := dispatch(ctx, cmd, cmdArgs, pm, gf)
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

func extractGlobalFlags(args []string) (globalFlags, []string, bool, bool, error) {
	var gf globalFlags
	var showVersion, showHelp bool
	rest := make([]string, 0, len(args))
	afterDoubleDash := false

	for i := 0; i < len(args); i++ {
		a := args[i]
		if afterDoubleDash {
			rest = append(rest, a)
			continue
		}
		if a == "--" {
			afterDoubleDash = true
			rest = append(rest, a)
			continue
		}
		// Preserve values for known value-taking subcommand flags (e.g. --param --quiet).
		if a == "--param" || a == "--host" || a == "--port" || a == "--user" ||
			a == "--database" || a == "--name" || a == "--ssl-ca" || a == "--limit" || a == "--format" {
			rest = append(rest, a)
			if i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}
			continue
		}
		switch a {
		case "--quiet":
			gf.quiet = true
		case "--no-color":
			gf.noColor = true
		case "--debug":
			gf.debug = true
		case "--version":
			showVersion = true
		case "-h", "--help":
			if len(rest) == 0 {
				showHelp = true
			} else {
				rest = append(rest, a)
			}
		default:
			rest = append(rest, a)
		}
	}
	return gf, rest, showVersion, showHelp, nil
}

func newSubFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

type boolFlag interface {
	IsBoolFlag() bool
}

// reorderInterspersedArgs moves flags (and their values) before positional arguments
// so users can run commands like `oxtan add-db dev --database mydb` or
// `oxtan peek users --limit 5 --format json`, matching argparse semantics.
func reorderInterspersedArgs(fs *flag.FlagSet, args []string) []string {
	var flags, positional []string
	afterDoubleDash := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if afterDoubleDash {
			positional = append(positional, a)
			continue
		}
		if a == "--" {
			afterDoubleDash = true
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				continue
			}
			f := fs.Lookup(name)
			if f == nil {
				continue
			}
			if bf, ok := f.Value.(boolFlag); ok && bf.IsBoolFlag() {
				continue
			}
			if i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	if afterDoubleDash {
		return append(append(flags, "--"), positional...)
	}
	return append(flags, positional...)
}

func printSubcommandHelp(fs *flag.FlagSet) {
	fmt.Fprintf(os.Stdout, "Usage: oxtan %s [options]\n", fs.Name())
	var hasFlags bool
	fs.VisitAll(func(*flag.Flag) { hasFlags = true })
	if hasFlags {
		fmt.Fprintln(os.Stdout, "\nOptions:")
		fs.SetOutput(os.Stdout)
		fs.PrintDefaults()
		fs.SetOutput(io.Discard)
	}
}

func parseSubFlags(fs *flag.FlagSet, args []string) error {
	reordered := reorderInterspersedArgs(fs, args)
	if err := fs.Parse(reordered); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printSubcommandHelp(fs)
			return flag.ErrHelp
		}
		return core.NewUsageError(err.Error(), "Run 'oxtan --help' for available commands and options.")
	}
	return nil
}

func validateFormat(format string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(format))
	switch clean {
	case "table", "json", "csv":
		return clean, nil
	default:
		return "", core.NewUsageError(
			fmt.Sprintf("Invalid --format '%s'. Choose from: table, json, csv.", format),
			"Use --format table, --format json, or --format csv.",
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

func readPassword(user, host string) (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		if envPass, ok := os.LookupEnv("OXTAN_PASSWORD"); ok {
			return envPass, nil
		}
		r := bufio.NewReader(os.Stdin)
		line, err := r.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprintf(os.Stderr, "Enter password for %s@%s: ", user, host)
	pw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", core.NewUsageError(
			"Password input cancelled.",
			"Re-run 'oxtan add-db' and enter a password or press Enter for empty.",
		)
	}
	return string(pw), nil
}

func boolPtrIfSet(fs *flag.FlagSet, name string, val bool) *bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	if !found {
		return nil
	}
	v := val
	return &v
}

func cmdAddDB(args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	fs := newSubFlagSet("add-db")
	flagName := fs.String("name", "", "Profile name")
	host := fs.String("host", "localhost", "Database host")
	port := fs.Int("port", 3306, "Database port")
	user := fs.String("user", "root", "Database user")
	database := fs.String("database", "", "Database name")
	useKeyring := fs.Bool("keyring", false, "Store password in OS keyring")
	sslCA := fs.String("ssl-ca", "", "Path to CA certificate")
	sslVerifyCert := fs.Bool("ssl-verify-cert", false, "Verify server TLS certificate")
	sslVerifyIdentity := fs.Bool("ssl-verify-identity", false, "Verify server hostname matches TLS cert")
	sslDisabled := fs.Bool("ssl-disabled", false, "Disable TLS encryption")

	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	if *useKeyring {
		return 1, core.NewConfigError(
			"OS keyring storage is not yet supported in the Go engine.",
			"Omit --keyring or pass OXTAN_PASSWORD in non-interactive mode.",
		)
	}

	if fs.NArg() > 1 {
		return 2, core.NewUsageError(
			fmt.Sprintf("Unexpected argument '%s'.", fs.Arg(1)),
			"Usage: oxtan add-db <name> --database <db> [options]",
		)
	}
	posName := ""
	if fs.NArg() == 1 {
		posName = fs.Arg(0)
	}
	if posName != "" && *flagName != "" && posName != *flagName {
		return 2, core.NewUsageError(
			"Conflicting profile names were provided.",
			"Pass the profile name once, either as a positional argument or with --name.",
		)
	}
	name := posName
	if name == "" {
		name = *flagName
	}
	if name == "" {
		return 2, core.NewUsageError(
			"Profile name is required.",
			"Provide a profile name, e.g. 'oxtan add-db dev --database mydb'.",
		)
	}

	prof := core.Profile{
		Host:              *host,
		Port:              *port,
		User:              *user,
		Database:          *database,
		SSLCA:             *sslCA,
		SSLVerifyCert:     boolPtrIfSet(fs, "ssl-verify-cert", *sslVerifyCert),
		SSLVerifyIdentity: boolPtrIfSet(fs, "ssl-verify-identity", *sslVerifyIdentity),
		SSLDisabled:       boolPtrIfSet(fs, "ssl-disabled", *sslDisabled),
	}
	validName, clean, err := core.ValidateProfile(name, prof, "")
	if err != nil {
		var oxErr *core.OxtanError
		if errors.As(err, &oxErr) {
			return 2, core.NewUsageError(oxErr.Message, oxErr.FixHint)
		}
		return 2, err
	}

	pw, err := readPassword(clean.User, clean.Host)
	if err != nil {
		return 2, err
	}
	clean.Password = pw

	if err := pm.SaveProfile(validName, clean); err != nil {
		return 1, err
	}
	if !gf.quiet {
		fmt.Fprintf(os.Stderr, "Saved profile '%s'.\n", validName)
	}
	return 0, nil
}

func cmdRemoveDB(args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	fs := newSubFlagSet("remove-db")
	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	if fs.NArg() != 1 {
		return 2, core.NewUsageError("Exactly one profile name is required.", "Usage: oxtan remove-db <name>")
	}
	name := fs.Arg(0)
	deleted, err := pm.DeleteProfile(name)
	if err != nil {
		return 1, err
	}
	if !deleted {
		return 1, core.NewProfileNotFoundError(
			fmt.Sprintf("Profile '%s' not found.", name),
			"List available profiles with 'oxtan dbs'.",
		)
	}
	if !gf.quiet {
		fmt.Fprintf(os.Stderr, "Removed profile '%s'.\n", name)
	}
	return 0, nil
}

func cmdUse(args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	fs := newSubFlagSet("use")
	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	if fs.NArg() != 1 {
		return 2, core.NewUsageError("Exactly one profile name is required.", "Usage: oxtan use <name>")
	}
	name := fs.Arg(0)
	if err := pm.SetActiveProfile(name); err != nil {
		return 1, err
	}
	if !gf.quiet {
		fmt.Fprintf(os.Stderr, "Switched to profile '%s'.\n", name)
	}
	return 0, nil
}

func cmdDBs(args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	fs := newSubFlagSet("dbs")
	format := fs.String("format", "table", "Output format")
	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	fmtClean, err := validateFormat(*format)
	if err != nil {
		return 2, err
	}

	cols := []string{"active", "name", "host", "port", "user", "database"}
	active, err := pm.GetActiveProfile()
	if err != nil {
		return 1, err
	}
	names, err := pm.ListProfiles()
	if err != nil {
		return 1, err
	}
	if len(names) == 0 {
		if fmtClean == "json" || fmtClean == "csv" {
			return 0, PrintResults(cols, nil, fmtClean, gf.quiet, os.Stdout, os.Stderr)
		}
		if !gf.quiet {
			fmt.Fprintln(os.Stderr, "No profiles saved yet. Use 'oxtan add-db <name>' to add one.")
		}
		return 0, nil
	}

	rows := make([]core.Row, 0, len(names))
	for _, n := range names {
		_, p, err := pm.GetProfileMetadata(n)
		if err != nil {
			return 1, err
		}
		mark := ""
		if n == active {
			mark = "*"
		}
		rows = append(rows, core.Row{
			"active":   mark,
			"name":     n,
			"host":     p.Host,
			"port":     p.Port,
			"user":     p.User,
			"database": p.Database,
		})
	}
	return 0, PrintResults(cols, rows, fmtClean, gf.quiet, os.Stdout, os.Stderr)
}

func cmdCurrent(pm *core.ProfileManager) (int, error) {
	name, p, err := pm.GetProfile("")
	if err != nil {
		return 1, err
	}
	fmt.Fprintf(os.Stdout, "Profile:  %s\n", name)
	fmt.Fprintf(os.Stdout, "Host:     %s:%d\n", p.Host, p.Port)
	fmt.Fprintf(os.Stdout, "User:     %s\n", p.User)
	fmt.Fprintf(os.Stdout, "Database: %s\n", p.Database)
	return 0, nil
}

func cmdTables(ctx context.Context, args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	fs := newSubFlagSet("tables")
	format := fs.String("format", "table", "Output format")
	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	fmtClean, err := validateFormat(*format)
	if err != nil {
		return 2, err
	}
	_, p, err := pm.GetProfile("")
	if err != nil {
		return 1, err
	}
	cols, rows, err := core.ExecuteQuery(ctx, p, "SHOW TABLES", core.QueryOptions{ReadOnly: true})
	if err != nil {
		return 1, err
	}
	norm := make([]core.Row, 0, len(rows))
	for _, r := range rows {
		tableName := ""
		if len(cols) > 0 && r[cols[0]] != nil {
			tableName = fmt.Sprint(r[cols[0]])
		}
		norm = append(norm, core.Row{"table": tableName})
	}
	return 0, PrintResults([]string{"table"}, norm, fmtClean, gf.quiet, os.Stdout, os.Stderr)
}

func cmdSchema(ctx context.Context, args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	fs := newSubFlagSet("schema")
	format := fs.String("format", "table", "Output format")
	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	fmtClean, err := validateFormat(*format)
	if err != nil {
		return 2, err
	}
	if fs.NArg() != 1 {
		return 2, core.NewUsageError("Exactly one table name is required.", "Usage: oxtan schema <table>")
	}
	quoted, err := core.QuoteIdentifier(fs.Arg(0))
	if err != nil {
		return 1, err
	}
	_, p, err := pm.GetProfile("")
	if err != nil {
		return 1, err
	}
	cols, rows, err := core.ExecuteQuery(ctx, p, "DESCRIBE "+quoted, core.QueryOptions{ReadOnly: true})
	if err != nil {
		return 1, err
	}
	return 0, PrintResults(cols, rows, fmtClean, gf.quiet, os.Stdout, os.Stderr)
}

func cmdPeek(ctx context.Context, args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	fs := newSubFlagSet("peek")
	limit := fs.Int("limit", 5, "Maximum rows to fetch")
	format := fs.String("format", "table", "Output format")
	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	fmtClean, err := validateFormat(*format)
	if err != nil {
		return 2, err
	}
	if fs.NArg() != 1 {
		return 2, core.NewUsageError("Exactly one table name is required.", "Usage: oxtan peek <table>")
	}
	quoted, err := core.QuoteIdentifier(fs.Arg(0))
	if err != nil {
		return 1, err
	}
	if *limit < 1 {
		return 2, core.NewUsageError("Limit must be a positive integer.", "Use --limit 5")
	}
	_, p, err := pm.GetProfile("")
	if err != nil {
		return 1, err
	}
	cols, rows, err := core.ExecuteQuery(ctx, p, "SELECT * FROM "+quoted+" LIMIT ?", core.QueryOptions{
		ReadOnly: true,
		Params:   []any{*limit},
	})
	if err != nil {
		return 1, err
	}
	return 0, PrintResults(cols, rows, fmtClean, gf.quiet, os.Stdout, os.Stderr)
}

func cmdCount(ctx context.Context, args []string, pm *core.ProfileManager) (int, error) {
	fs := newSubFlagSet("count")
	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	if fs.NArg() != 1 {
		return 2, core.NewUsageError("Exactly one table name is required.", "Usage: oxtan count <table>")
	}
	quoted, err := core.QuoteIdentifier(fs.Arg(0))
	if err != nil {
		return 1, err
	}
	_, p, err := pm.GetProfile("")
	if err != nil {
		return 1, err
	}
	_, rows, err := core.ExecuteQuery(ctx, p, "SELECT COUNT(*) AS total FROM "+quoted, core.QueryOptions{ReadOnly: true})
	if err != nil {
		return 1, err
	}
	var total any = 0
	if len(rows) > 0 && rows[0]["total"] != nil {
		total = rows[0]["total"]
	}
	fmt.Fprintf(os.Stdout, "%v\n", total)
	return 0, nil
}

func confirmWrite(database string) (bool, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, core.NewUsageError(
			"Modifying queries in non-interactive mode require --yes.",
			"Pass --yes to confirm changes.",
		)
	}
	fmt.Fprintf(os.Stderr, "Execute modifying query on '%s'? [y/N]: ", database)
	r := bufio.NewReader(os.Stdin)
	line, err := r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, nil
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes", nil
}

func cmdQuery(ctx context.Context, args []string, pm *core.ProfileManager, gf globalFlags) (int, error) {
	fs := newSubFlagSet("query")
	write := fs.Bool("write", false, "Allow modifying statements")
	yes := fs.Bool("yes", false, "Skip confirmation prompt")
	yesShort := fs.Bool("y", false, "Skip confirmation prompt")
	var params repeatableFlag
	fs.Var(&params, "param", "Bind parameter for query placeholders (repeatable)")
	format := fs.String("format", "table", "Output format")

	if err := parseSubFlags(fs, args); err != nil {
		return 2, err
	}
	fmtClean, err := validateFormat(*format)
	if err != nil {
		return 2, err
	}
	if fs.NArg() != 1 {
		return 2, core.NewUsageError("Exactly one SQL query string is required.", "Usage: oxtan query \"SELECT 1\"")
	}
	querySQL := fs.Arg(0)

	_, p, err := pm.GetProfile("")
	if err != nil {
		return 1, err
	}
	if *write && !*yes && !*yesShort {
		ok, err := confirmWrite(p.Database)
		if err != nil {
			return 2, err
		}
		if !ok {
			fmt.Fprintln(os.Stderr, "Operation cancelled.")
			return 0, nil
		}
	}

	anyParams := make([]any, len(params))
	for i, v := range params {
		anyParams[i] = v
	}

	onCols, onRow, finish := NewStreamWriter(fmtClean, gf.quiet, os.Stdout, os.Stderr)
	if err := core.StreamQuery(ctx, p, querySQL, core.QueryOptions{
		ReadOnly: !*write,
		Params:   anyParams,
	}, onCols, onRow); err != nil {
		return 1, err
	}
	if err := finish(); err != nil {
		return 1, err
	}
	return 0, nil
}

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
	emitCheck(true, fmt.Sprintf("Runtime: Go %s (%s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH), "", gf.quiet)
	emitCheck(true, "MySQL Driver: github.com/go-sql-driver/mysql (MPL-2.0, pure Go)", "", gf.quiet)

	active, err := pm.GetActiveProfile()
	if err != nil {
		emitCheck(false, fmt.Sprintf("Active Profile: Error loading config (%v)", err), "Inspect ~/.oxtan/profiles.json.", gf.quiet)
		return 1, nil
	}
	if active == "" {
		emitCheck(false, "Active Profile: No active profile configured", "Add a profile with 'oxtan add-db <name>' and activate with 'oxtan use <name>'.", gf.quiet)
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
