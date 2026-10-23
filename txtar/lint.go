package txtar

import (
	"bytes"
	"strings"

	"github.com/orbit-online/agent-memos/store"
)

// Lint returns the likely mistakes of this encoding's Linting 1 to 3 in
// the store found at source, named label in the details.
func Lint(src []byte, source, label string) []store.Problem {
	var out []store.Problem
	warn := func(name, where string, line int, msg string) {
		out = append(out, store.Problem{Name: name, Source: source, Store: label, Where: where, Loc: store.Loc{Line: line}, Msg: msg})
	}
	if bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
		warn("bom", "", 1, "the file starts with a byte order mark")
	}
	last := map[string]int{} // slug → index of its last entry
	for i, e := range Split(src).Entries {
		slug, section, memo := strings.Cut(e.Name, "/")
		if memo && !strings.Contains(section, "/") {
			if j, ok := last[slug]; ok && j != i-1 {
				warn("scattered-memo", e.Name, e.Line, "the entries of memo "+slug+" are not adjacent")
			}
			last[slug] = i
		}
		if !(storeSections[e.Name] || section == "pragmas" || section == "annotations") {
			continue
		}
		word := ""
		for _, l := range e.Content {
			switch {
			case word != "":
				if l.Text == word {
					word = ""
				}
			case blank(l.Text):
				warn("blank-line", e.Name, l.Num, "a blank line in a key-value section")
			default:
				if _, v, ok := strings.Cut(l.Text, "="); ok && strings.HasPrefix(v, "<<") && len(v) > 2 && !strings.ContainsAny(v, " \t") {
					word = v[2:]
				}
			}
		}
	}
	return out
}
