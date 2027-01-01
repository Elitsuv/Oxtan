package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Elitsuv/Oxtan/internal/core"
	"golang.org/x/term"
)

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
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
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
	if err := core.StreamQuery(ctx, p, fs.Arg(0), core.QueryOptions{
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
