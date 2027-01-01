package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Elitsuv/Oxtan/internal/core"
	"golang.org/x/term"
)

func readPassword(user, host string) (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		if envPass, ok := os.LookupEnv("OXTAN_PASSWORD"); ok {
			return envPass, nil
		}
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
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
