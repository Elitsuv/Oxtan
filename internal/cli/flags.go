package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Elitsuv/Oxtan/internal/core"
)

type repeatableFlag []string

func (r *repeatableFlag) String() string { return strings.Join(*r, ",") }
func (r *repeatableFlag) Set(v string) error {
	*r = append(*r, v)
	return nil
}

type boolFlag interface {
	IsBoolFlag() bool
}

var valueFlags = map[string]bool{
	"--param": true, "--host": true, "--port": true, "--user": true,
	"--database": true, "--name": true, "--ssl-ca": true,
	"--limit": true, "--format": true,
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
		if valueFlags[a] {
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

// reorderInterspersedArgs moves flags ahead of positional args so commands like
// `oxtan add-db dev --database mydb` work with the standard library flag package.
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
			if strings.ContainsRune(name, '=') {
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
	hasFlags := false
	fs.VisitAll(func(*flag.Flag) { hasFlags = true })
	if hasFlags {
		fmt.Fprintln(os.Stdout, "\nOptions:")
		fs.SetOutput(os.Stdout)
		fs.PrintDefaults()
		fs.SetOutput(io.Discard)
	}
}

func parseSubFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(reorderInterspersedArgs(fs, args)); err != nil {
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
