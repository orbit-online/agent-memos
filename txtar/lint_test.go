package txtar

import (
	"fmt"
	"slices"
	"testing"
)

// Linting 1 to 3: blank lines count in key-value sections only, outside
// here-documents, and store entries aren't a memo's.
func TestLint(t *testing.T) {
	src := "\xef\xbb\xbf\n" +
		"-- store/properties --\n" + // 2
		"version=1.0\n" +
		"name=x.memo\n" +
		"\n" + // 5
		"-- store/docs --\n" +
		"\n" +
		"-- a/pragmas --\n" + // 8
		"filter=<<E\n" +
		"\n" + // 10: no here-document in filter
		"E\n" +
		"-- store/types --\n" +
		"-- a/annotations --\n" + // 13
		"rationale=<<E\n" +
		"\n" +
		"E\n" +
		"-- a/instructions --\n" +
		"\n"
	var got []string
	for _, p := range Lint([]byte(src), "x", "x") {
		got = append(got, fmt.Sprintf("%s %s:%d", p.Name, p.Where, p.Line))
	}
	want := []string{"bom :1", "blank-line store/properties:5", "blank-line a/pragmas:10", "scattered-memo a/annotations:13"}
	if !slices.Equal(got, want) {
		t.Errorf("lint %q, want %q", got, want)
	}
}
