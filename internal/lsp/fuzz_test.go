package lsp

import (
	"strings"
	"testing"
)

// Tokens stay inside their lines, in order, for any text.
func FuzzTokens(f *testing.F) {
	f.Add(doc)
	f.Add(team)
	f.Fuzz(func(t *testing.T, text string) {
		lines := strings.Split(text, "\n")
		prev := token{line: -1}
		for _, tk := range tokens(text) {
			if tk.line >= len(lines) || tk.start < 0 || tk.start >= tk.end || tk.end > len(lines[tk.line]) {
				t.Fatalf("token %+v outside its line", tk)
			}
			if tk.line < prev.line || tk.line == prev.line && tk.start < prev.end {
				t.Fatalf("token %+v overlaps %+v", tk, prev)
			}
			prev = tk
		}
	})
}
