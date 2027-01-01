package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Elitsuv/Oxtan/internal/version"
	"golang.org/x/term"
)

var doodleLines = []string{
	`  ___  _  _ _____ _   _  _ `,
	` / _ \ \/ /_   _/_\ | \| |`,
	`| (_) |  /  | |/ _ \| .` + "`" + ` |`,
	` \___/ _/\_ | /_/ \_\_|\_|`,
}

func cheatSheet() string {
	return fmt.Sprintf(`OxtanDB v%s - Fast, safe command-line tool for MySQL
Created by Suvro Bhowmick

Commands:
  add-db <name>          Save a database connection profile
  remove-db <name>       Remove a saved connection profile
  use <name>             Switch the active database profile
  dbs                    List all saved connection profiles
  current                Show active connection profile
  tables, t              List tables in active database
  schema, s <table>      Show table column schema
  peek, p <table>        Preview top rows (--limit, default: 5)
  count <table>          Count total rows in a table
  query, q "<sql>"       Run query (READ-ONLY by default; use --write)
  doctor                 Diagnose environment & connectivity
  about                  Show banner and cheat sheet

Options:
  --format table|json|csv  Output format (default: table)
  --version                Show version
  --quiet                  Suppress notes and banner
  --no-color               Disable ANSI color
  --debug                  Show extra error details
`, version.Version)
}

func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

func isColorEnabled(noColorFlag bool, w io.Writer) bool {
	if noColorFlag || strings.TrimSpace(os.Getenv("NO_COLOR")) != "" {
		return false
	}
	return isTTY(w)
}

// PrintBannerAndCheatSheet prints the ASCII doodle and cheat sheet when not quiet and attached to a TTY.
func PrintBannerAndCheatSheet(quiet, noColor bool, out io.Writer) {
	if quiet || !isTTY(out) {
		return
	}
	color := isColorEnabled(noColor, out)
	cyan, reset := "", ""
	if color {
		cyan = "\033[36m"
		reset = "\033[0m"
	}
	var b strings.Builder
	b.WriteByte('\n')
	for _, line := range doodleLines {
		b.WriteString(cyan)
		b.WriteString(line)
		b.WriteString(reset)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(cheatSheet())
	b.WriteByte('\n')
	_, _ = io.WriteString(out, b.String())
}
