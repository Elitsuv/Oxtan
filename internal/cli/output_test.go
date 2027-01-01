package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Elitsuv/Oxtan/internal/core"
)

func TestSanitizeCSVValue(t *testing.T) {
	cases := map[string]string{
		"hello":    "hello",
		"=SUM(A1)": "'=SUM(A1)",
		"+cmd":     "'+cmd",
		"-1":       "'-1",
		"@evil":    "'@evil",
		"  =1+1":   "'  =1+1",
		"ab\x00cd": "abcd",
	}
	for in, want := range cases {
		if got := SanitizeCSVValue(in); got != want {
			t.Errorf("SanitizeCSVValue(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatCSVPreservesNegativeNumbersAndNeutralizesStrings(t *testing.T) {
	cols := []string{"id", "formula", "neg_num", "raw"}
	rows := []core.Row{
		{"id": 1, "formula": "=CMD|'/C calc'!A0", "neg_num": -42, "raw": []byte{1, 2}},
		{"id": 2, "formula": "+1+1", "neg_num": -3.5, "raw": nil},
	}
	got, err := FormatCSV(cols, rows)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 CSV lines, got %d:\n%s", len(lines), got)
	}
	if lines[1] != "1,'=CMD|'/C calc'!A0,-42,<blob: 2 bytes>" {
		t.Errorf("unexpected line 1: %s", lines[1])
	}
	if lines[2] != "2,'+1+1,-3.5," {
		t.Errorf("unexpected line 2: %s", lines[2])
	}
}

func TestFormatTableSanitizesAndTruncates(t *testing.T) {
	out := FormatTable([]string{"\x1b[31mid\x1b[0m\x07", "name"}, []core.Row{
		{"\x1b[31mid\x1b[0m\x07": 1, "name": "alice"},
		{"\x1b[31mid\x1b[0m\x07": 2, "name": nil},
		{"\x1b[31mid\x1b[0m\x07": 3, "name": "\x1b]0;pwned\x07safe"},
	}, 40)
	if strings.Contains(out, "\x1b") || strings.Contains(out, "\x07") {
		t.Fatalf("table output leaked ANSI/control chars: %q", out)
	}
	if !strings.Contains(out, "alice") || !strings.Contains(out, "NULL") || !strings.Contains(out, "safe") {
		t.Fatalf("unexpected table output:\n%s", out)
	}
}

func TestStreamWriterJSONAndEmpty(t *testing.T) {
	var out, errBuf bytes.Buffer
	onCols, onRow, finish := NewStreamWriter("json", true, &out, &errBuf)
	if err := onCols([]string{"id"}); err != nil {
		t.Fatal(err)
	}
	if err := onRow(core.Row{"id": 1}); err != nil {
		t.Fatal(err)
	}
	if err := finish(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"id":1`) {
		t.Fatalf("unexpected json output: %s", out.String())
	}

	var emptyOut bytes.Buffer
	eCols, _, eFinish := NewStreamWriter("json", true, &emptyOut, &errBuf)
	_ = eCols([]string{"id"})
	_ = eFinish()
	if emptyOut.String() != "[]\n" {
		t.Fatalf("expected empty json array, got %q", emptyOut.String())
	}
}
