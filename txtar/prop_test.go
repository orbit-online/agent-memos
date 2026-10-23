package txtar

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	xtxtar "golang.org/x/tools/txtar"
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// Generators built rune by rune: often from a small alphabet, so lines
// collide with markers, keys and here-document words, and from the
// bytes txtar gives a meaning and any other rune too.
var (
	smallRune   = rapid.SampledFrom([]rune("ab"))
	specialRune = rapid.SampledFrom([]rune("-=#\\<@/ .\t{}*\u00a0\u2003"))
	anyRune     = rapid.Rune().Filter(func(r rune) bool { return r != '\n' && r != '\r' })
	textRune    = rapid.OneOf(smallRune, smallRune, specialRune, specialRune, anyRune)
	genWord     = rapid.StringOfN(rapid.OneOf(smallRune, anyRune.Filter(func(r rune) bool { return r != ' ' && r != '\t' })), 1, 3, -1)
)

var genMarker = rapid.Custom(func(r *rapid.T) string {
	return "-- " + rapid.StringOfN(textRune, 0, 6, -1).Draw(r, "name") + " --"
})

var genLine = rapid.OneOf(
	genMarker,
	rapid.Custom(func(r *rapid.T) string {
		return strings.Repeat(`\`, rapid.IntRange(1, 3).Draw(r, "n")) + genMarker.Draw(r, "marker")
	}),
	rapid.Custom(func(r *rapid.T) string {
		return rapid.StringOfN(textRune, 0, 4, -1).Draw(r, "key") + "=" + rapid.StringOfN(textRune, 0, 6, -1).Draw(r, "value")
	}),
	rapid.Custom(func(r *rapid.T) string { return "k=<<" + genWord.Draw(r, "word") }),
	genWord,
	rapid.StringOfN(textRune, 0, 10, -1),
)

// The txtar split agrees with golang.org/x/tools/txtar, which txtar.md
// restates.
func TestSplitMatchesXTools(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := strings.Join(rapid.SliceOfN(genLine, 0, 8).Draw(r, "lines"), "\n")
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
		l := genLine.Draw(r, "l")
		if got := unescapeMarker(escapeMarker(l)); got != l {
			r.Fatalf("%q → %q → %q", l, escapeMarker(l), got)
		}
		if _, ok := MarkerName(escapeMarker(l)); ok {
			r.Fatalf("escaped %q is a marker", l)
		}
	})
}

var genText = rapid.Custom(func(r *rapid.T) string {
	return strings.Join(rapid.SliceOfN(genLine, 0, 4).Draw(r, "lines"), "\n")
})

var genOneLine = rapid.StringOfN(textRune, 1, 6, -1)

// genSlug: a slug with a txtar form: no /, not . or .., no white space at
// either end, not starting with @, not a store section.
var genSlug = rapid.StringOfN(textRune, 1, 4, -1).Filter(func(s string) bool {
	return !strings.Contains(s, "/") && s != "." && s != ".." && strings.TrimSpace(s) == s && !strings.HasPrefix(s, "@") && !storeSections[s]
})

// genFilterText writes a filter of random constraints and values.
var genFilterText = rapid.Custom(func(r *rapid.T) string {
	var cs []string
	for range rapid.IntRange(1, 3).Draw(r, "constraints") {
		name := rapid.StringOfN(rapid.OneOf(smallRune, anyRune).Filter(func(c rune) bool {
			return c < 0x80 && ql.IsNameChar(byte(c)) || c >= 0x80
		}), 1, 3, -1).Draw(r, "name")
		op := rapid.SampledFrom([]string{"=", "!="}).Draw(r, "op")
		val := ql.Lit(rapid.StringOfN(textRune, 1, 4, -1).Draw(r, "value")).String()
		cs = append(cs, name+op+val)
	}
	return strings.Join(cs, " ")
}).Filter(func(f string) bool {
	fl, ds := ql.ParseFilter([]byte(f))
	return len(ds) == 0 && len(ql.Check(fl, ql.DefaultTypes)) == 0
})

var genStore = rapid.Custom(func(r *rapid.T) *store.Store {
	s := &store.Store{Source: "gen", Memo: store.MemoVersion, Output: store.OutputVersion}
	if rapid.Bool().Draw(r, "named") {
		s.Name = genOneLine.Draw(r, "name")
	}
	s.Description = genText.Draw(r, "description")
	for _, slug := range rapid.SliceOfNDistinct(genSlug, 0, 3, rapid.ID[string]).Draw(r, "slugs") {
		m := &store.Memo{Slug: slug, Disabled: rapid.Bool().Draw(r, "disabled")}
		for range rapid.IntRange(0, 2).Draw(r, "filters") {
			f, _ := ql.ParseFilter([]byte(genFilterText.Draw(r, "f")))
			m.Filters = append(m.Filters, f)
		}
		for range rapid.IntRange(0, 2).Draw(r, "before") {
			alias := ""
			if rapid.Bool().Draw(r, "qualified") {
				alias = genSlug.Draw(r, "alias")
			}
			m.Before = append(m.Before, store.Ref{Alias: alias, Slug: genSlug.Draw(r, "ref")})
		}
		for range rapid.IntRange(0, 2).Draw(r, "rationale") {
			m.Rationale = append(m.Rationale, genText.Draw(r, "r"))
		}
		// Instructions in their printed form: no leading or trailing blank line.
		lines := strings.Split(genText.Draw(r, "i"), "\n")
		for len(lines) > 0 && blank(lines[0]) {
			lines = lines[1:]
		}
		for len(lines) > 0 && blank(lines[len(lines)-1]) {
			lines = lines[:len(lines)-1]
		}
		m.Instructions = strings.Join(lines, "\n")
		if m.Instructions == "" {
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
		got, ps := Decode(src, "gen", ql.DefaultTypes)
		if len(ps) > 0 || got == nil {
			r.Fatalf("problems %v in\n%s", ps, src)
		}
		for _, m := range got.Memos {
			if len(m.Filters) == 0 {
				m.Filters = nil
			}
		}
		for _, m := range s.Memos {
			if len(m.Filters) == 0 {
				m.Filters = nil
			}
		}
		strip := func(s *store.Store) any {
			type memo struct {
				Slug, Filters, Instructions string
				Before                      []string
				Disabled                    bool
				Rationale                   []string
			}
			var ms []memo
			for _, m := range s.Memos {
				var fs []string
				for _, f := range m.Filters {
					fs = append(fs, f.String())
				}
				var before []string
				for _, r := range m.Before {
					before = append(before, r.String())
				}
				ms = append(ms, memo{m.Slug, strings.Join(fs, "|"), m.Instructions, before, m.Disabled, m.Rationale})
			}
			return []any{s.Name, s.Description, ms}
		}
		if !reflect.DeepEqual(strip(got), strip(s)) {
			r.Fatalf("round trip:\n%#v\n%#v\n%s", strip(got), strip(s), src)
		}
	})
}

// Decode reads anything without panicking.
func TestDecodeTotal(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		lines := []string{"-- store --", "format=1.0", "memo=1.0", "output=1.0"}
		lines = append(lines, rapid.SliceOfN(rapid.SampledFrom([]string{"-- a/pragmas --", "-- a/instructions --",
			"-- imports --", "-- terms --", "-- facets --", "-- @x/y --", "-- a --", "-- a/b/c --",
			"filter=topic=a", "filter=<<E", "E", "before=x/y", "import=a.memo", "topic=a b", "x", "=", "@k=v"}), 0, 12).Draw(r, "lines")...)
		Decode([]byte(strings.Join(lines, "\n")), "gen", ql.DefaultTypes)
	})
}

// genFile is a store file, usually with a valid store section, whose
// lines mix real sections and keys with random ones: broken more often
// than not.
var genFile = rapid.Custom(func(r *rapid.T) []byte {
	var lines []string
	if rapid.IntRange(0, 4).Draw(r, "header") > 0 {
		lines = append(lines, "-- store --", "format=1.0", "memo=1.0", "output=1.0")
	}
	gen := rapid.OneOf(
		genLine,
		rapid.Custom(func(r *rapid.T) string {
			sec := rapid.SampledFrom([]string{"pragmas", "annotations", "instructions"}).Draw(r, "section")
			return "-- " + genSlug.Draw(r, "slug") + "/" + sec + " --"
		}),
		rapid.Custom(func(r *rapid.T) string {
			return "-- " + rapid.SampledFrom([]string{"imports", "facets", "terms", "store"}).Draw(r, "section") + " --"
		}),
		rapid.Custom(func(r *rapid.T) string { return "filter=" + genFilterText.Draw(r, "f") }),
		// A whole pragmas section, so filters and references land in one.
		rapid.Custom(func(r *rapid.T) string {
			slug := genSlug.Draw(r, "slug")
			block := []string{"-- " + slug + "/pragmas --"}
			for range rapid.IntRange(1, 3).Draw(r, "pragmas") {
				switch rapid.IntRange(0, 3).Draw(r, "kind") {
				case 0, 1:
					block = append(block, "filter="+genFilterText.Draw(r, "f"))
				case 2:
					block = append(block, rapid.SampledFrom([]string{"before=", "after="}).Draw(r, "k")+genSlug.Draw(r, "ref"))
				default:
					block = append(block, genLine.Draw(r, "line"))
				}
			}
			return strings.Join(append(block, "-- "+slug+"/instructions --", genOneLine.Draw(r, "text")), "\n")
		}),
		rapid.Custom(func(r *rapid.T) string {
			k := rapid.SampledFrom([]string{"before", "after", "state", "rationale", "import", "name", "description", "topic", "@x"}).Draw(r, "key")
			return k + "=" + genOneLine.Draw(r, "v")
		}),
	)
	lines = append(lines, rapid.SliceOfN(gen, 0, 14).Draw(r, "lines")...)
	return []byte(strings.Join(lines, "\n") + "\n")
})

// canon writes everything the model holds about a store, locations aside.
func canon(s *store.Store) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%q %q %v %v %q\n", s.Name, s.Description, s.Memo, s.Output, s.Ext)
	for _, im := range s.Imports {
		fmt.Fprintf(&b, "import %q %q\n", im.Alias, im.Name)
	}
	for _, d := range s.Facets {
		fmt.Fprintf(&b, "facet %q %q\n", d.Name, d.Text)
	}
	for _, d := range s.Terms {
		fmt.Fprintf(&b, "term %q %q %q\n", d.Name, d.Value.String(), d.Text)
	}
	for _, m := range s.Memos {
		fmt.Fprintf(&b, "memo %q disabled=%v %q %q\n", m.Slug, m.Disabled, m.Rationale, m.Instructions)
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
		src := genFile.Draw(r, "file")
		s, _ := Decode(src, "gen", ql.DefaultTypes)
		if s == nil {
			return
		}
		again := Encode(s)
		s2, ps := Decode(again, "gen", ql.DefaultTypes)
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
		src := genFile.Draw(r, "file")
		lines := Lines(src)
		s, ps := Decode(src, "gen", ql.DefaultTypes)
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
