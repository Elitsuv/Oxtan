// Package cli implements Oxtan's command registry, banner, and output formatting.
package cli

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Elitsuv/Oxtan/internal/core"
)

var (
	ansiEscapeRE  = regexp.MustCompile(`\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|\[[0-9;?]*[ -/]*[@-~])`)
	controlCharRE = regexp.MustCompile(`[\x00-\x1f\x7f]`)
)

// SanitizeTerminalText strips ANSI escape sequences and control characters.
func SanitizeTerminalText(text string) string {
	s := strings.ReplaceAll(text, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = ansiEscapeRE.ReplaceAllString(s, "")
	return controlCharRE.ReplaceAllString(s, "")
}

// SanitizeCSVValue neutralizes spreadsheet formula injection (CWE-1236) and strips NUL bytes.
func SanitizeCSVValue(val string) string {
	cleaned := strings.ReplaceAll(val, "\x00", "")
	if cleaned == "" {
		return ""
	}
	first := cleaned[0]
	stripped := strings.TrimLeft(cleaned, " \t\r\n")
	if first == '=' || first == '+' || first == '-' || first == '@' || first == '\t' || first == '\r' || first == '\n' {
		return "'" + cleaned
	}
	if len(stripped) > 0 {
		sf := stripped[0]
		if sf == '=' || sf == '+' || sf == '-' || sf == '@' {
			return "'" + cleaned
		}
	}
	return cleaned
}

func formatCellRaw(val any) string {
	switch v := val.(type) {
	case nil:
		return "NULL"
	case []byte:
		return fmt.Sprintf("blob(%dB)", len(v))
	default:
		return SanitizeTerminalText(fmt.Sprint(v))
	}
}

func formatStructuredValue(val any) any {
	switch v := val.(type) {
	case []byte:
		return fmt.Sprintf("<blob: %d bytes>", len(v))
	default:
		return v
	}
}

// TruncateCell formats and truncates a cell value to maxWidth runes.
func TruncateCell(val any, maxWidth int) string {
	s := formatCellRaw(val)
	if maxWidth <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxWidth {
		return s
	}
	runes := []rune(s)
	if maxWidth < 4 {
		return string(runes[:maxWidth])
	}
	return string(runes[:maxWidth-3]) + "..."
}

func padRight(s string, width int) string {
	n := utf8.RuneCountInString(s)
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}

// FormatTable renders columns and rows as an aligned ASCII table.
func FormatTable(cols []string, rows []core.Row, maxColWidth int) string {
	if len(cols) == 0 {
		return "(no columns)"
	}
	dispCols := make([]string, len(cols))
	widths := make([]int, len(cols))
	for i, c := range cols {
		d := SanitizeTerminalText(c)
		dispCols[i] = d
		widths[i] = utf8.RuneCountInString(d)
	}
	for _, r := range rows {
		for i, c := range cols {
			cell := TruncateCell(r[c], maxColWidth)
			if n := utf8.RuneCountInString(cell); n > widths[i] {
				widths[i] = n
			}
		}
	}

	var b strings.Builder
	for i, d := range dispCols {
		if i > 0 {
			b.WriteString(" | ")
		}
		b.WriteString(padRight(d, widths[i]))
	}
	b.WriteByte('\n')
	for i, w := range widths {
		if i > 0 {
			b.WriteString("-+-")
		}
		b.WriteString(strings.Repeat("-", w))
	}
	if len(rows) == 0 {
		b.WriteString("\n(0 rows)")
		return b.String()
	}
	for _, r := range rows {
		b.WriteByte('\n')
		for i, c := range cols {
			if i > 0 {
				b.WriteString(" | ")
			}
			b.WriteString(padRight(TruncateCell(r[c], maxColWidth), widths[i]))
		}
	}
	return b.String()
}

// FormatJSON renders rows as a pretty-printed JSON array.
func FormatJSON(rows []core.Row) (string, error) {
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := make(map[string]any, len(r))
		for k, v := range r {
			m[k] = formatStructuredValue(v)
		}
		out = append(out, m)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// FormatCSV renders rows as RFC 4180 CSV with formula-injection neutralization on strings only.
func FormatCSV(cols []string, rows []core.Row) (string, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.UseCRLF = false

	header := make([]string, len(cols))
	for i, c := range cols {
		header[i] = SanitizeCSVValue(c)
	}
	if err := w.Write(header); err != nil {
		return "", err
	}
	rec := make([]string, len(cols))
	for _, r := range rows {
		for i, c := range cols {
			rec[i] = formatCSVCell(r[c])
		}
		if err := w.Write(rec); err != nil {
			return "", err
		}
	}
	w.Flush()
	return b.String(), w.Error()
}

func formatCSVCell(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case []byte:
		return fmt.Sprintf("<blob: %d bytes>", len(val))
	case string:
		return SanitizeCSVValue(val)
	default:
		return fmt.Sprint(val)
	}
}

// PrintResults writes formatted data to out and row counts to err.
func PrintResults(cols []string, rows []core.Row, format string, quiet bool, out, errOut io.Writer) error {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "json":
		s, err := FormatJSON(rows)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, s)
		return err
	case "csv":
		s, err := FormatCSV(cols, rows)
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, s)
		return err
	default:
		if _, err := fmt.Fprintln(out, FormatTable(cols, rows, 40)); err != nil {
			return err
		}
		if !quiet {
			label := fmt.Sprintf("%d rows", len(rows))
			if len(rows) == 1 {
				label = "1 row"
			}
			_, _ = fmt.Fprintf(errOut, "(%s)\n", label)
		}
		return nil
	}
}

// NewStreamWriter returns callbacks that stream CSV/JSON directly to out, or buffer for aligned table output.
func NewStreamWriter(format string, quiet bool, out, errOut io.Writer) (func([]string) error, func(core.Row) error, func() error) {
	fmtClean := strings.ToLower(strings.TrimSpace(format))
	var cols []string
	var rows []core.Row

	switch fmtClean {
	case "csv":
		w := csv.NewWriter(out)
		w.UseCRLF = false
		return func(c []string) error {
				cols = c
				header := make([]string, len(c))
				for i, name := range c {
					header[i] = SanitizeCSVValue(name)
				}
				if err := w.Write(header); err != nil {
					return err
				}
				w.Flush()
				return w.Error()
			}, func(r core.Row) error {
				rec := make([]string, len(cols))
				for i, c := range cols {
					rec[i] = formatCSVCell(r[c])
				}
				if err := w.Write(rec); err != nil {
					return err
				}
				w.Flush()
				return w.Error()
			}, func() error {
				w.Flush()
				return w.Error()
			}
	case "json":
		first := true
		return func(c []string) error {
				cols = c
				_, err := io.WriteString(out, "[")
				return err
			}, func(r core.Row) error {
				m := make(map[string]any, len(r))
				for k, v := range r {
					m[k] = formatStructuredValue(v)
				}
				data, err := json.Marshal(m)
				if err != nil {
					return err
				}
				if first {
					first = false
					if _, err := io.WriteString(out, "\n  "); err != nil {
						return err
					}
				} else {
					if _, err := io.WriteString(out, ",\n  "); err != nil {
						return err
					}
				}
				_, err = out.Write(data)
				return err
			}, func() error {
				if first {
					_, err := io.WriteString(out, "]\n")
					return err
				}
				_, err := io.WriteString(out, "\n]\n")
				return err
			}
	default:
		return func(c []string) error {
				cols = c
				return nil
			}, func(r core.Row) error {
				rows = append(rows, r)
				return nil
			}, func() error {
				return PrintResults(cols, rows, fmtClean, quiet, out, errOut)
			}
	}
}
