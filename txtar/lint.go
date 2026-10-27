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
	// Only the entries the decoder uses: not those a later entry of the
	// same name replaces (Entry names 2), nor reserved or misnamed ones.
	f := Split(src)
	used := (&decoder{s: &store.Store{Source: source}}).entries(f)
	var entries []*Entry
	for i := range f.Entries {
		if e := &f.Entries[i]; used[e.Name] == e {
			entries = append(entries, e)
		}
	}
	last := map[string]int{} // slug → index of its last entry
	for i, e := range entries {
		slug, section, memo := strings.Cut(e.Name, "/")
		if memo && slug != "store" && !strings.Contains(section, "/") {
			if j, ok := last[slug]; ok && j != i-1 {
				warn("scattered-memo", e.Name, e.Line, "the entries of memo "+slug+" are not adjacent")
			}
			last[slug] = i
		}
		if !(storeSections[e.Name] && e.Name != "store/docs" || slug != "store" && (section == "pragmas" || section == "annotations")) {
			continue
		}
		// Lines of the entry itself: here-document bodies aren't.
		for _, n := range e.Node.Kids {
			if n.Kind == KBlank {
				l, _ := e.lines.Pos(n.Span.Start)
				warn("blank-line", e.Name, l, "a blank line in a key-value section")
			}
		}
	}
	return out
}
