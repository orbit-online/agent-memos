package txtar

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	xtxtar "golang.org/x/tools/txtar"
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/gen"
	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// The txtar split agrees with golang.org/x/tools/txtar, which txtar.md
// restates.
func TestSplitMatchesXTools(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := strings.Join(rapid.SliceOfN(gen.Line, 0, 8).Draw(r, "lines"), "\n")
		if rapid.Bool().Draw(r, "nl") {
			src += "\n"
		}
		want := xtxtar.Parse([]byte(src))
		got := Split([]byte(src))
		if len(got.Entries) != len(want.Files) {
			r.Fatalf("%d entries, x/tools %d", len(got.Entries), len(want.Files))
		}
		for i, f := range want.Files {
			e := got.Entries[i]
			var data string
			for _, l := range e.Content {
				data += l.Text + "\n"
			}
			if e.Name != f.Name || data != string(f.Data) {
				r.Fatalf("entry %d: %q %q, x/tools %q %q", i, e.Name, data, f.Name, f.Data)
			}
		}
	})
}

// models/txtar.als escapeRoundTrips.
func TestMarkerEscapeRoundTrips(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		l := gen.Line.Draw(r, "l")
		if got := unescapeMarker(escapeMarker(l)); got != l {
			r.Fatalf("%q → %q → %q", l, escapeMarker(l), got)
		}
		if _, ok := MarkerName(escapeMarker(l)); ok {
			r.Fatalf("escaped %q is a marker", l)
		}
	})
}

// genCR is "" or a carriage return, for the end of a line of text.
var genCR = rapid.SampledFrom([]string{"", "", "\r"})

// genText is lines of text, some ending in a carriage return.
var genText = rapid.Custom(func(r *rapid.T) string {
	lines := rapid.SliceOfN(gen.Line, 0, 4).Draw(r, "lines")
	for i := range lines {
		lines[i] += genCR.Draw(r, "cr")
	}
	return strings.Join(lines, "\n")
})

// genValue is a value on one line, which may end in a carriage return.
var genValue = rapid.Custom(func(r *rapid.T) string {
	return rapid.StringOfN(gen.TextRune, 0, 6, -1).Draw(r, "value") + genCR.Draw(r, "cr")
})

// genDoc is documentation with a txtar form.
var genDoc = rapid.StringOfN(gen.TextRune, 0, 6, -1).Filter(func(s string) bool { return strings.TrimLeft(s, " \t") == s })

// genInjWord is an injector word.
var genInjWord = rapid.Custom(func(r *rapid.T) string {
	return rapid.StringOfN(rapid.OneOf(gen.TextRune, rapid.Just('\\')), 1, 5, -1).Draw(r, "word") + genCR.Draw(r, "cr")
})

var genStore = rapid.Custom(func(r *rapid.T) *store.Store {
	s := &store.Store{Source: "gen", Version: store.Versions[0], Name: gen.OneLine.Draw(r, "name")}
	s.Description = genText.Draw(r, "description")
	for range rapid.IntRange(0, 2).Draw(r, "ext") {
		s.Ext = append(s.Ext, store.Property{Key: "@" + gen.Key.Draw(r, "key"), Value: genText.Draw(r, "v")})
	}
	for _, alias := range rapid.SliceOfNDistinct(gen.Key, 0, 2, rapid.ID[string]).Draw(r, "aliases") {
		if alias != "import" {
			s.Imports = append(s.Imports, store.Import{Alias: alias, Name: gen.OneLine.Draw(r, "import")})
		}
	}
	names := rapid.SliceOfNDistinct(gen.Key, 0, 3, rapid.ID[string]).Draw(r, "types")
	for _, n := range names {
		typ := rapid.SampledFrom([]string{"string", "number", "path", "nubmer", "<<EOF"}).Draw(r, "type") + genCR.Draw(r, "cr")
		s.Types = append(s.Types, store.Typing{Name: n, Type: typ})
	}
	for _, n := range rapid.SliceOfNDistinct(rapid.SampledFrom(append(names, "#a")), 0, 2, rapid.ID[string]).Draw(r, "named docs") {
		s.NameDocs = append(s.NameDocs, store.Documentation{Name: n, Text: genDoc.Draw(r, "doc")})
	}
	for i, v := range rapid.SliceOfNDistinct(genValue.Filter(func(v string) bool { return v != "" }), 0, 2, rapid.ID[string]).Draw(r, "values") {
		val := ql.Value{Items: []ql.Item{ql.Lit(v)}}
		s.ValueDocs = append(s.ValueDocs, store.Documentation{Name: fmt.Sprint("v", i), Value: &val, Text: genDoc.Draw(r, "doc")})
	}
	for range rapid.IntRange(0, 2).Draw(r, "static") {
		s.Static = append(s.Static, store.Static{Attr: ql.Attr{Name: gen.Key.Draw(r, "name"), Value: genValue.Draw(r, "value")}})
	}
	for _, n := range rapid.SliceOfNDistinct(rapid.SampledFrom(store.InjectorNames), 0, 2, rapid.ID[string]).Draw(r, "injectors") {
		if s.Injectors == nil {
			s.Injectors = map[string]store.Injector{}
		}
		s.Injectors[n] = store.Injector{Argv: rapid.SliceOfN(genInjWord, 1, 3).Draw(r, "argv")}
	}
	for range rapid.IntRange(0, 1).Draw(r, "scripts") {
		s.Programs = map[string]string{gen.Slug.Draw(r, "script"): store.TrimBlank(genText.Draw(r, "text")) + "\n"}
	}
	for _, slug := range rapid.SliceOfNDistinct(gen.Slug, 0, 3, rapid.ID[string]).Draw(r, "slugs") {
		m := &store.Memo{Slug: slug, Disabled: rapid.Bool().Draw(r, "disabled")}
		for range rapid.IntRange(0, 2).Draw(r, "filters") {
			f, _ := ql.ParseFilter([]byte(gen.FilterText.Draw(r, "f")))
			m.Filters = append(m.Filters, f)
		}
		for range rapid.IntRange(0, 2).Draw(r, "before") {
			alias := ""
			if rapid.Bool().Draw(r, "qualified") {
				alias = gen.Slug.Draw(r, "alias")
			}
			m.Before = append(m.Before, store.Ref{Alias: alias, Slug: gen.Slug.Draw(r, "ref")})
		}
		for range rapid.IntRange(0, 2).Draw(r, "rationale") {
			m.Rationale = append(m.Rationale, genText.Draw(r, "r"))
		}
		for range rapid.IntRange(0, 2).Draw(r, "provenance") {
			m.Provenance = append(m.Provenance, genText.Draw(r, "p"))
		}
		// A carriage return before a line feed would differ from the block.
		m.Instructions = store.TrimBlank(strings.ReplaceAll(genText.Draw(r, "i"), "\r", ""))
		if m.Instructions != "" {
			m.Instructions += genCR.Draw(r, "cr")
		} else {
			m.Instructions = "x"
		}
		s.Memos = append(s.Memos, m)
	}
	return s
})

func TestEncodeDecodeRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		s := genStore.Draw(r, "store")
		src := Encode(s)
		got, ps := Decode(src, "gen")
		if len(ps) > 0 || got == nil {
			r.Fatalf("problems %v in\n%s", ps, src)
		}
		if why := Writable(s); why != "" {
			r.Fatalf("no txtar form: %s", why)
		}
		if canon(got) != canon(s) {
			r.Fatalf("round trip:\n%s\n%s\n%s", canon(got), canon(s), src)
		}
	})
}

// Decode reads anything without panicking.
func TestDecodeTotal(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		lines := []string{"-- store/properties --", "version=1.0", "name=gen"}
		lines = append(lines, rapid.SliceOfN(rapid.SampledFrom([]string{"-- a/pragmas --", "-- a/instructions --",
			"-- store/imports --", "-- store/docs --", "-- store/types --", "-- store/values/static --",
			"-- store/values/dynamic --", "-- store/bin/x --", "-- @x/y --", "-- a --", "-- a/b/c --",
			"filter=topic=a", "@k=<<E", "E", "before=x/y", "import=a.memo", "topic=a b", "topic # x", "linux=a\\ b",
			"x", "=", "@k=v"}), 0, 12).Draw(r, "lines")...)
		Decode([]byte(strings.Join(lines, "\n")), "gen")
	})
}

// canon writes everything the model holds about a store, locations aside.
func canon(s *store.Store) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%q %q %v %q\n", s.Name, s.Description, s.Version, s.Ext)
	for _, im := range s.Imports {
		fmt.Fprintf(&b, "import %q %q\n", im.Alias, im.Name)
	}
	for _, t := range s.Types {
		fmt.Fprintf(&b, "type %q %q\n", t.Name, t.Type)
	}
	for _, d := range s.NameDocs {
		fmt.Fprintf(&b, "name doc %q %q\n", d.Name, d.Text)
	}
	for _, d := range s.ValueDocs {
		fmt.Fprintf(&b, "value doc %q %q %q\n", d.Name, d.Value.String(), d.Text)
	}
	for _, a := range s.Static {
		fmt.Fprintf(&b, "static %q\n", a.Raw())
	}
	for _, n := range store.InjectorNames {
		if inj, ok := s.Injectors[n]; ok {
			fmt.Fprintf(&b, "injector %s %q\n", n, inj.Argv)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(s.Programs)) {
		fmt.Fprintf(&b, "program %q %q\n", n, s.Programs[n])
	}
	for _, m := range s.Memos {
		fmt.Fprintf(&b, "memo %q disabled=%v %q %q %q\n", m.Slug, m.Disabled, m.Rationale, m.Provenance, m.Instructions)
		for _, f := range m.Filters {
			fmt.Fprintf(&b, "  filter %q\n", f.String())
		}
		for _, r := range m.Before {
			fmt.Fprintf(&b, "  before %q\n", r.String())
		}
		for _, r := range m.After {
			fmt.Fprintf(&b, "  after %q\n", r.String())
		}
		ext := append([]store.Property(nil), m.Ext...)
		slices.SortStableFunc(ext, func(a, b store.Property) int { return strings.Compare(a.Key, b.Key) })
		fmt.Fprintf(&b, "  ext %q\n", ext)
	}
	return b.String()
}

// Whatever a file decodes to, broken or not, encodes to a file that
// decodes to the same store without problems.
func TestDecodeIsAFixpoint(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := gen.File.Draw(r, "file")
		s, _ := Decode(src, "gen")
		if s == nil {
			return
		}
		again := Encode(s)
		s2, ps := Decode(again, "gen")
		if s2 == nil || len(ps) > 0 {
			r.Fatalf("problems %v re-reading\n%s\nfrom\n%s", ps, again, src)
		}
		if canon(s) != canon(s2) {
			r.Fatalf("decoded\n%s\nre-decoded\n%s\nencoded as\n%s", canon(s), canon(s2), again)
		}
	})
}

// Every location the decoder and the linters report is inside the file.
func TestLocationsInBounds(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := gen.File.Draw(r, "file")
		lines := Lines(src)
		s, ps := Decode(src, "gen")
		if s != nil {
			set := store.Load([]*store.Store{s}, nil)
			ps = append(ps, set.Problems...)
			ps = append(ps, set.Lint(ql.NewEnv(ql.DefaultTypes, "/home/u"))...)
		}
		ps = append(ps, Lint(src, "gen", "gen")...)
		for _, p := range ps {
			l := p.Loc
			if l.Line < 0 || l.Line > len(lines) {
				r.Fatalf("%s: line %d of %d", p.Detail(), l.Line, len(lines))
			}
			if l.Col == 0 {
				continue
			}
			if l.Line == 0 {
				r.Fatalf("%s: columns without a line", p.Detail())
			}
			text := lines[l.Line-1].Text
			if l.Col < 1 || l.EndCol < l.Col || l.EndCol > len(text)+1 {
				r.Fatalf("%s: columns %d to %d of %q", p.Detail(), l.Col, l.EndCol, text)
			}
		}
	})
}

// models/problems.als promise, Store problems with Key-value 4: a
// store that states `name`, or a memo that states `state`, more than
// once prints only memos it prints with every earlier occurrence
// deleted, with the same instructions, whatever the earlier values,
// across duplicate-store and the store a missing name omits.
func TestDuplicatePropertyOnlyRemoves(t *testing.T) {
	value := func(r *rapid.T, label string, vs ...string) *string {
		if !rapid.Bool().Draw(r, label) {
			return nil
		}
		v := rapid.SampledFrom(vs).Draw(r, label+" value")
		return &v
	}
	rapid.Check(t, func(r *rapid.T) {
		var given, last []string
		for i := range 3 {
			var g, l []string
			add := func(earlier bool, line string) {
				g = append(g, line)
				if !earlier {
					l = append(l, line)
				}
			}
			add(false, "-- store/properties --")
			add(false, "version=1.0")
			if name := value(r, "name", "s1", "s2"); name != nil {
				if earlier := value(r, "earlier name", "s1", "s2"); earlier != nil {
					add(true, "name="+*earlier)
				}
				add(false, "name="+*name)
			}
			for j := range rapid.IntRange(1, 2).Draw(r, "memos") {
				add(false, fmt.Sprintf("-- m%d/pragmas --", j))
				if state := value(r, "state", "enabled", "disabled"); state != nil {
					if earlier := value(r, "earlier state", "enabled", "disabled"); earlier != nil {
						add(true, "state="+*earlier)
					}
					add(false, "state="+*state)
				}
				add(false, fmt.Sprintf("-- m%d/instructions --", j))
				add(false, fmt.Sprintf("I%d.%d", i, j))
			}
			given = append(given, strings.Join(g, "\n")+"\n")
			last = append(last, strings.Join(l, "\n")+"\n")
		}
		printed := func(files []string) []string {
			var stores []*store.Store
			for i, f := range files {
				if s, _ := Decode([]byte(f), fmt.Sprint("f", i)); s != nil {
					stores = append(stores, s)
				}
			}
			var out []string
			for _, e := range store.Load(stores, nil).Memos {
				out = append(out, e.Memo.Instructions)
			}
			return out
		}
		g, l := printed(given), printed(last)
		for _, text := range g {
			if !slices.Contains(l, text) {
				r.Fatalf("%s is printed only with the earlier occurrences:\n%s", text, strings.Join(given, ""))
			}
		}
	})
}

// models/versions.als versionProblemReadingsAgree, Versions 1 against
// the `version` row of Store problems: a store is omitted, with the
// problem `version`, exactly when its version isn't one this
// implementation supports (1.0), whether it is missing, malformed or
// unsupported.
func TestVersionProblemReadingsAgree(t *testing.T) {
	versions := []string{"1.0", "1.0", "1.1", "0.9", "2.0", "01.0", "1.00", "1", "1.0.0", "a.b", "", " 1.0"}
	rapid.Check(t, func(r *rapid.T) {
		lines := []string{"-- store/properties --", "name=s"}
		supported := false
		if rapid.IntRange(0, 4).Draw(r, "missing") > 0 {
			if rapid.Bool().Draw(r, "twice") {
				lines = append(lines, "version="+rapid.SampledFrom(versions).Draw(r, "earlier"))
			}
			v := rapid.SampledFrom(versions).Draw(r, "version")
			lines = append(lines, "version="+v)
			supported = v == "1.0"
		}
		src := strings.Join(append(lines, "-- m/instructions --", "x"), "\n") + "\n"
		s, ps := Decode([]byte(src), "f")
		reported := slices.ContainsFunc(ps, func(p store.Problem) bool { return p.Name == store.PVersion })
		if (s == nil) == supported || reported == supported {
			r.Fatalf("supported %v, but omitted %v and reported %v:\n%s", supported, s == nil, reported, src)
		}
	})
}

// genAnyFile is a file of generated lines with any line ends, or any
// bytes txtar gives a meaning.
var genAnyFile = rapid.OneOf(
	rapid.Custom(func(r *rapid.T) []byte {
		ls := rapid.SliceOfN(rapid.OneOf(gen.Line, rapid.SampledFrom([]string{
			"-- store/properties --", "-- a/pragmas --", "-- a/annotations --", "-- store/docs --", "-- store/bin/x --",
			"@k=<<E", "@k\rx=<<E", "rationale=<<E", "provenance=<<E", "E", "", " ", "#c", `\@k=<<E`, "=<<E", "no equals"})), 0, 12).Draw(r, "lines")
		var b strings.Builder
		for _, l := range ls {
			b.WriteString(l + rapid.SampledFrom([]string{"\n", "\r\n", "\r\n", "\r", ""}).Draw(r, "end"))
		}
		return []byte(b.String())
	}),
	rapid.SliceOfN(rapid.SampledFrom([]byte("-- a/pragmas\\\r\n=<#E \t\xff")), 0, 40),
)

// The syntax tree of any file prints back as the file, and its lines
// are the file's lines.
func TestTreeRoundTrips(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genAnyFile.Draw(r, "src")
		if n := Parse(src); n.String() != string(src) || len(n.Diags()) > 0 && n.Diags()[len(n.Diags())-1].Msg == parse.Unread {
			r.Fatalf("%q prints as %q, diagnostics %v", src, n.String(), n.Diags())
		}
		want := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
		got := Lines(src)
		if len(src) > 0 && len(got) != len(want) {
			r.Fatalf("%q: %d lines, want %d", src, len(got), len(want))
		}
		for i, l := range got {
			if l.Num != i+1 || l.Text != strings.TrimSuffix(want[i], "\r") {
				r.Fatalf("%q: line %d is %+v, want %q", src, i+1, l, want[i])
			}
		}
	})
}

// genHostile is text made to forge structure: marker lines, escaped
// ones, here-document words, comments, key-value lines, with LF, CRLF
// and lone CR line ends.
var genHostile = rapid.Custom(func(r *rapid.T) string {
	ls := rapid.SliceOfN(rapid.OneOf(gen.Line, rapid.SampledFrom([]string{
		"-- a/pragmas --", "-- store/docs --", "-- a/instructions --", `\-- x --`, `\\-- y --`, "EOF", "EOF_", "E",
		"#c", `\#c`, "k=v", "filter=a=b", "<<EOF", "<<E", "", " ", "\r", "a\rb"})), 1, 5).Draw(r, "lines")
	return strings.Join(ls, rapid.SampledFrom([]string{"\n", "\r\n"}).Draw(r, "nl")) + genCR.Draw(r, "cr")
})

// lineTexts are the texts of an entry's lines.
func lineTexts(e Entry) []string {
	var out []string
	for _, l := range e.Content {
		out = append(out, l.Text)
	}
	return out
}

// Setting the text of a free-form entry or the value of a key-value
// line, whatever the text, changes no other entry or line, and the
// entry or value reads back as the text set. Only text with no form is
// refused: a free-form text starting or ending with a blank line, a
// value spanning lines where its key opens no here-document.
func TestSetKeepsStructure(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genAnyFile.Draw(r, "src")
		root := Parse(src)
		before := SplitTree(root, string(src))
		if len(before.Entries) == 0 {
			return
		}
		i := rapid.IntRange(0, len(before.Entries)-1).Draw(r, "entry")
		e := before.Entries[i]
		set := genHostile.Draw(r, "text")
		var got *parse.Node
		var err error
		kvAt := -1
		if SectionOf(e.Name) == KeyValueSection {
			var targets []*parse.Node
			for _, n := range e.Node.Kids[1:] {
				if n.Kind == KKV || n.Kind == KHere {
					targets = append(targets, n)
				}
			}
			if len(targets) == 0 {
				return
			}
			n := targets[rapid.IntRange(0, len(targets)-1).Draw(r, "kv")]
			for j, x := range e.Node.Kids[1:] {
				if x == n {
					kvAt = j
				}
			}
			got, err = SetValue(root, n, set)
			kv := n
			if n.Kind == KHere {
				kv = n.Kids[0]
			}
			wantErr := kv.Diag != nil || strings.Contains(set, "\n") && !Here(e.Name, text(kv.Kid(KKey)))
			if (err != nil) != wantErr {
				r.Fatalf("SetValue %q: error %v, want one %v", set, err, wantErr)
			}
		} else {
			got, err = SetContent(root, e.Node, set)
			wantErr := SectionOf(e.Name) != FreeFormSection || !freeForm(set)
			if (err != nil) != wantErr {
				r.Fatalf("SetContent %q: error %v, want one %v", set, err, wantErr)
			}
		}
		if err != nil {
			return
		}
		out := got.String()
		after := Split([]byte(out))
		if len(after.Entries) != len(before.Entries) {
			r.Fatalf("%q set in %s of %q: %d entries, were %d:\n%s", set, e.Name, src, len(after.Entries), len(before.Entries), out)
		}
		for j, b := range before.Entries {
			a := after.Entries[j]
			if a.Name != b.Name || j != i && !slices.Equal(lineTexts(a), lineTexts(b)) {
				r.Fatalf("%q set in %s: entry %d changed from %s %q to %s %q:\n%s", set, e.Name, j, b.Name, lineTexts(b), a.Name, lineTexts(a), out)
			}
		}
		a := after.Entries[i]
		if kvAt < 0 {
			if got := FreeForm(a.Content); got != set {
				r.Fatalf("%q set in %s reads back as %q:\n%s", set, e.Name, got, out)
			}
			return
		}
		// The key-value lines around it read as before.
		bk, ak := KeyValue(e), KeyValue(a)
		if len(bk) != len(ak) {
			r.Fatalf("%q set in %s: %d key-value lines, were %d:\n%s", set, e.Name, len(ak), len(bk), out)
		}
		at := 0
		for _, x := range e.Node.Kids[1 : kvAt+2] {
			if x.Kind == KKV || x.Kind == KHere || x.Kind == parse.Error {
				at++
			}
		}
		at-- // the edited node is one of them
		for j := range bk {
			b, g := bk[j], ak[j]
			if j == at && (g.Key != b.Key || g.Value != set || g.Err != "") || j != at && (g.Key != b.Key || g.Value != b.Value || g.Err != b.Err) {
				r.Fatalf("%q set in %s: key-value %d is %+v, was %+v:\n%s", set, e.Name, j, g, b, out)
			}
		}
	})
}
