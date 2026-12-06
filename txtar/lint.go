package txtar

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/store"
)

// Lint covers the Linting table of the txtar encoding. label names the
// store in the details. It leaves out the entries of the memos skip
// reports, as if the file didn't have them; skip may be nil.
func Lint(src []byte, source, label string, skip func(slug string) bool) []store.Problem {
	var out []store.Problem
	warn := func(name, where string, line int, msg string) {
		out = append(out, store.Problem{Name: name, Source: source, Store: label, Where: where, Loc: store.Loc{Line: line}, Msg: msg})
	}
	out = append(out, BOM(src, source, label)...)
	// Only the entries the decoder uses: not those a later entry of the
	// same name replaces (Entry names 2), nor reserved or misnamed ones.
	f := Split(src)
	used := usedEntries(f, source, skip)
	var entries []*Entry
	for i := range f.Entries {
		if e := &f.Entries[i]; used[e.Name] == e {
			entries = append(entries, e)
		}
	}
	last := map[string]int{} // slug → index of its last entry
	for i, e := range entries {
		slug, memo := MemoOf(e.Name)
		if memo {
			if j, ok := last[slug]; ok && j != i-1 {
				warn("scattered-memo", e.Name, e.Line, "the entries of memo "+slug+" are not adjacent")
			}
			last[slug] = i
		}
		if !(storeSections[e.Name] && e.Name != "store/docs" || memo && (e.Name == slug+"/pragmas" || e.Name == slug+"/annotations")) {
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

// usedEntries gives the entries the decoder uses, by name, without those
// of the memos skip reports.
func usedEntries(f File, source string, skip func(slug string) bool) map[string]*Entry {
	out := (&decoder{s: &store.Store{Source: source}}).entries(f)
	if skip != nil {
		maps.DeleteFunc(out, func(name string, _ *Entry) bool {
			slug, memo := MemoOf(name)
			return memo && skip(slug)
		})
	}
	return out
}

// BOM is the case bom, which applies to a file that doesn't decode too: a
// byte order mark before `-- store/properties --` keeps it from loading.
func BOM(src []byte, source, label string) []store.Problem {
	if !bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
		return nil
	}
	return []store.Problem{{Name: "bom", Source: source, Store: label, Loc: store.Loc{Line: 1}, Msg: "the file starts with a byte order mark"}}
}

const PUnusedIgnore = "unused-ignore"

var LintNames = append(slices.Clone(store.LintNames), "blank-line", "scattered-memo", "bom")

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
	col  int  // 1-based byte column
	opt  bool // followed by ?, allowed to ignore none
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
		in := ignoreName{name: strings.TrimRight(trimmed, " \t"), col: col + len(n) - len(trimmed)}
		if base, ok := strings.CutSuffix(in.name, "?"); ok && strings.TrimRight(base, " \t") == base {
			in.name, in.opt = base, true
		}
		names = append(names, in)
		col += len(n) + 1
	}
	return scope, names, true
}

// Ignore applies the lint-ignore directives of the store found at
// source to the warnings ws: it drops those of the store that a
// directive covers, and adds an unused-ignore warning for each
// misplaced directive and each name that names no case, or that ignores
// none without a ?. It leaves out the entries of the memos skip reports,
// as Lint does.
func Ignore(src []byte, source, label string, ws []store.Problem, skip func(slug string) bool) []store.Problem {
	f := Split(src)
	used := usedEntries(f, source, skip)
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
				if n := &d.names[k]; n.name == w.Name {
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
	for _, d := range ds {
		for _, n := range d.names {
			if n.used || !d.misplaced && n.opt && (n.name == PUnusedIgnore || slices.Contains(LintNames, n.name)) {
				continue
			}
			end := n.col + len(n.name)
			if n.opt {
				end++
			}
			u := store.Problem{Name: PUnusedIgnore, Source: source, Store: label, Where: d.where,
				Loc: store.Loc{Line: d.line, Col: n.col, EndCol: end}, Msg: d.scope + " " + n.name + " ignores no warning"}
			switch {
			case d.misplaced:
				u.Loc, u.Msg = store.Loc{Line: d.line}, d.scope+" belongs in "+ignorePlace[d.scope]
			case n.name == "":
				u.Msg = d.scope + " names no warning"
			case n.name == PUnusedIgnore:
				u.Msg = "no lint directive ignores " + PUnusedIgnore
			case !slices.Contains(LintNames, n.name):
				u.Msg = n.name + " names no warning"
			}
			out = append(out, u)
			if d.misplaced {
				break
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
	if name == PUnusedIgnore {
		return nil, errors.New("No lint directive ignores " + PUnusedIgnore)
	}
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
		case len(names) == 1 && names[0].name == "" && !names[0].opt:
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
