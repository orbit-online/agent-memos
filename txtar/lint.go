package txtar

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/store"
)

// Lint returns the likely mistakes the Linting table of the txtar
// encoding names in the store found at source, named label in the
// details.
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

// PUnusedIgnore is the warning of a lint-ignore directive's name that
// ignores no warning.
const PUnusedIgnore = "unused-ignore"

// LintNames are the names of the warnings Lint and store.Lint return.
var LintNames = append(slices.Clone(store.LintNames), "blank-line", "scattered-memo", "bom")

// The lint-ignore directives: comment lines of a key-value section or
// store/docs that ignore warnings by name on the next line that isn't a
// comment or in the whole memo, and lines of the file's comment that
// ignore them in the whole file.
const (
	IgnoreLine = "lint-ignore"
	IgnoreMemo = "lint-ignore-memo"
	IgnoreFile = "lint-ignore-file"
)

var ignorePlace = map[string]string{
	IgnoreLine: "a key-value section or store/docs",
	IgnoreMemo: "a memo's pragmas or annotations",
	IgnoreFile: "the file's comment",
}

type ignoreName struct {
	name string
	col  int // 1-based byte column
	used bool
}

type directive struct {
	scope     string
	names     []ignoreName
	line      int
	where     string // its entry, "" in the file's comment
	target    int    // the line a lint-ignore covers, 0 for none
	memo      string // the memo a lint-ignore-memo covers
	misplaced bool
}

// parseDirective reads the text of a comment line as a directive: `#`,
// the scope, and names separated by commas.
func parseDirective(l string) (scope string, names []ignoreName, ok bool) {
	rest, ok := strings.CutPrefix(l, "#")
	t := strings.TrimLeft(rest, " \t")
	i := strings.IndexAny(t, " \t")
	if i < 0 {
		i = len(t)
	}
	if scope = t[:i]; !ok || ignorePlace[scope] == "" {
		return "", nil, false
	}
	col := len(l) - len(t) + i + 1
	for _, n := range strings.Split(t[i:], ",") {
		trimmed := strings.TrimLeft(n, " \t")
		names = append(names, ignoreName{name: strings.TrimRight(trimmed, " \t"), col: col + len(n) - len(trimmed)})
		col += len(n) + 1
	}
	return scope, names, true
}

// ignorable reports whether a directive of scope can ignore name: only
// lint-ignore-file ignores unused-ignore.
func ignorable(scope, name string) bool {
	return slices.Contains(LintNames, name) || scope == IgnoreFile && name == PUnusedIgnore
}

// Ignore applies the lint-ignore directives of the store found at
// source to the warnings ws: it drops those of the store that a
// directive covers, and adds an unused-ignore warning for each name of
// a directive that ignores none.
func Ignore(src []byte, source, label string, ws []store.Problem) []store.Problem {
	f := Split(src)
	used := (&decoder{s: &store.Store{Source: source}}).entries(f)
	var ds []*directive
	for _, l := range f.Comment {
		if scope, names, ok := parseDirective(l.Text); ok {
			ds = append(ds, &directive{scope: scope, names: names, line: l.Num, misplaced: scope != IgnoreFile})
		}
	}
	type lines struct {
		slug     string
		from, to int
	}
	var memos []lines
	for i := range f.Entries {
		e := &f.Entries[i]
		if used[e.Name] != e {
			continue
		}
		slug, _, _ := strings.Cut(e.Name, "/")
		if slug != "store" {
			memos = append(memos, lines{slug, e.Line, e.Line + len(e.Content)})
		}
		if SectionOf(e.Name) == FreeFormSection {
			continue
		}
		for j, l := range e.Content {
			scope, names, ok := parseDirective(l.Text)
			if l.Node.Kind != KHash || !ok {
				continue
			}
			d := &directive{scope: scope, names: names, line: l.Num, where: e.Name}
			switch scope {
			case IgnoreLine:
				if k := slices.IndexFunc(e.Content[j+1:], func(l Line) bool { return l.Node.Kind != KHash }); k >= 0 {
					d.target = e.Content[j+1+k].Num
				}
			case IgnoreMemo:
				d.memo, d.misplaced = slug, slug == "store"
			case IgnoreFile:
				d.misplaced = true
			}
			ds = append(ds, d)
		}
	}
	memoOf := func(line int) string {
		for _, m := range memos {
			if m.from <= line && line <= m.to {
				return m.slug
			}
		}
		return ""
	}
	ignore := func(w store.Problem) bool {
		hit := false
		for _, d := range ds {
			switch {
			case d.misplaced,
				d.scope == IgnoreLine && (w.Line == 0 || w.Line != d.target),
				d.scope == IgnoreMemo && (w.Line == 0 || memoOf(w.Line) != d.memo):
				continue
			}
			for k := range d.names {
				if n := &d.names[k]; n.name == w.Name && ignorable(d.scope, n.name) {
					n.used, hit = true, true
				}
			}
		}
		return hit
	}
	var out []store.Problem
	for _, w := range ws {
		if w.Source != source || !ignore(w) {
			out = append(out, w)
		}
	}
	// A lint-ignore-file unused-ignore ignores the other names' warnings,
	// so its own comes last, and nothing ignores it.
	self := func(d *directive, n ignoreName) bool {
		return !d.misplaced && d.scope == IgnoreFile && n.name == PUnusedIgnore
	}
	for _, last := range []bool{false, true} {
		for _, d := range ds {
			for _, n := range d.names {
				if n.used || self(d, n) != last {
					continue
				}
				u := store.Problem{Name: PUnusedIgnore, Source: source, Store: label, Where: d.where,
					Loc: store.Loc{Line: d.line, Col: n.col, EndCol: n.col + len(n.name)}, Msg: d.scope + " " + n.name + " ignores no warning"}
				switch {
				case d.misplaced:
					u.Loc, u.Msg = store.Loc{Line: d.line}, d.scope+" belongs in "+ignorePlace[d.scope]
				case n.name == "":
					u.Msg = d.scope + " names no warning"
				case n.name == PUnusedIgnore && d.scope != IgnoreFile:
					u.Msg = "only " + IgnoreFile + " ignores " + PUnusedIgnore
				case !ignorable(d.scope, n.name):
					u.Msg = n.name + " names no warning"
				}
				if last || !ignore(u) {
					out = append(out, u)
				}
				if d.misplaced {
					break
				}
			}
		}
	}
	return out
}

// AddIgnore returns src with the warning name ignored by a directive of
// scope that covers line: added to a directive of that scope that
// covers it already, or in a new directive, written above line, as the
// first line of the memo's pragmas entry (added before the memo's first
// entry when it has none), or at the end of the file's comment.
func AddIgnore(src []byte, scope, name string, line int) ([]byte, error) {
	root := Parse(src)
	ls := parse.NewLines(string(src), false)
	num := func(n *parse.Node) int { l, _ := ls.Pos(n.Span.Start); return l }
	var entries []*parse.Node        // in file order
	last := map[string]*parse.Node{} // the entry of each name the decoder uses
	var entry *parse.Node            // the entry line is in
	for _, k := range root.Kids {
		if k.Kind == KEntry {
			entries = append(entries, k)
			last[entryName(k)] = k
			if num(k) <= line {
				entry = k
			}
		}
	}
	is := func(n *parse.Node, s string) bool {
		sc, _, ok := parseDirective(LineText(n))
		return ok && sc == s
	}
	done := func(r *parse.Node, err error) ([]byte, error) {
		if err != nil {
			return nil, err
		}
		return []byte(r.String()), nil
	}
	add := func(n *parse.Node) ([]byte, error) {
		t := strings.TrimRight(LineText(n), " \t")
		_, names, _ := parseDirective(t)
		sep := ","
		switch {
		case slices.ContainsFunc(names, func(x ignoreName) bool { return x.name == name }):
			return nil, errors.New(scope + " ignores " + name + " there already")
		case strings.HasSuffix(t, ","):
			sep = ""
		case len(names) == 1 && names[0].name == "":
			sep = " "
		}
		return done(SetComment(root, n, t+sep+name))
	}
	text := "# " + scope + " " + name
	switch scope {
	case IgnoreLine:
		i := -1
		if entry != nil && SectionOf(entryName(entry)) != FreeFormSection {
			i = slices.IndexFunc(entry.Kids, func(n *parse.Node) bool { return n.Kind != KMarker && n.Kind != KHash && num(n) == line })
		}
		if i < 0 {
			return nil, fmt.Errorf("Line %d is no line of a key-value section or store/docs", line)
		}
		for j := i - 1; j > 0 && entry.Kids[j].Kind == KHash; j-- {
			if is(entry.Kids[j], IgnoreLine) {
				return add(entry.Kids[j])
			}
		}
		return done(InsertComment(root, entry, entry.Kids[i], text))
	case IgnoreMemo:
		var slug, sec string
		if entry != nil {
			slug, sec, _ = strings.Cut(entryName(entry), "/")
		}
		if slug == "" || slug == "store" || !memoSections[sec] {
			return nil, fmt.Errorf("Line %d is in no memo", line)
		}
		var first *parse.Node
		for _, k := range entries {
			s, sec, _ := strings.Cut(entryName(k), "/")
			if s != slug || !memoSections[sec] || last[entryName(k)] != k {
				continue
			}
			if first == nil {
				first = k
			}
			for _, l := range k.Kids[1:] {
				if l.Kind == KHash && is(l, IgnoreMemo) {
					return add(l)
				}
			}
		}
		pragmas := last[slug+"/pragmas"]
		if first == nil {
			return nil, errors.New("Memo " + slug + " has no entry in use")
		}
		if pragmas == nil {
			i := slices.Index(root.Kids, first)
			r, err := InsertEntry(root, first, slug+"/pragmas")
			if err != nil {
				return nil, err
			}
			root, pragmas = r, r.Kids[i]
		}
		var before *parse.Node
		if len(pragmas.Kids) > 1 {
			before = pragmas.Kids[1]
		}
		return done(InsertComment(root, pragmas, before, text))
	case IgnoreFile:
		var first *parse.Node
		if len(root.Kids) > 0 && root.Kids[0].Kind == KComment {
			for _, l := range root.Kids[0].Kids {
				_, names, _ := parseDirective(LineText(l))
				switch {
				case !is(l, IgnoreFile):
				case slices.ContainsFunc(names, func(x ignoreName) bool { return x.name == name }):
					return nil, errors.New(IgnoreFile + " ignores " + name + " already")
				case name == PUnusedIgnore && num(l) == line && names[len(names)-1].name == "":
					// The name goes in place of the empty one the
					// warning is about.
					return nil, errors.New(IgnoreFile + " can't ignore its own " + PUnusedIgnore)
				case first == nil:
					first = l
				}
			}
		}
		if first != nil {
			return add(first)
		}
		return done(InsertComment(root, nil, nil, text))
	}
	return nil, errors.New("Not a lint-ignore directive: " + scope)
}

func entryName(e *parse.Node) string { return e.Kids[0].Kid(KName).Text }
