package txtar

import (
	"reflect"
	"strings"
	"testing"

	xtxtar "golang.org/x/tools/txtar"
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

var genLine = rapid.Custom(func(r *rapid.T) string {
	return rapid.SampledFrom([]string{"", "x", " ", "# c", "-- a --", `\-- a --`, `\\-- b --`,
		"-- --", "--  --", "-- a/b --", "k=v", "EOF", "<<EOF"}).Draw(r, "line")
})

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

var genOneLine = rapid.StringOfN(rapid.SampledFrom([]rune("ab =#<\\-")), 1, 6, -1)

var genStore = rapid.Custom(func(r *rapid.T) *store.Store {
	s := &store.Store{Source: "gen", Memo: store.MemoVersion, Output: store.OutputVersion}
	if rapid.Bool().Draw(r, "named") {
		s.Name = genOneLine.Draw(r, "name")
	}
	s.Description = genText.Draw(r, "description")
	for i, slug := range rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"a", "b", "c d", "e.f"}), 0, 3, rapid.ID[string]).Draw(r, "slugs") {
		m := &store.Memo{Slug: slug, Disabled: rapid.Bool().Draw(r, "disabled")}
		for range rapid.IntRange(0, 2).Draw(r, "filters") {
			f, ds := ql.ParseFilter([]byte(rapid.SampledFrom([]string{"topic=a", "a=b c!={d,e*}", `x=\ y`, "date>=2026-10-01"}).Draw(r, "f")))
			if len(ds) > 0 {
				panic(ds)
			}
			m.Filters = append(m.Filters, f)
		}
		if rapid.Bool().Draw(r, "before") {
			m.Before = append(m.Before, store.Ref{Alias: rapid.SampledFrom([]string{"", "x", "x/y"}).Draw(r, "alias"), Slug: "z"})
		}
		for range rapid.IntRange(0, 2).Draw(r, "rationale") {
			m.Rationale = append(m.Rationale, genText.Draw(r, "r"))
		}
		// Instructions in their printed form: no leading or trailing blank line.
		m.Instructions = strings.Trim(genText.Draw(r, "i")+string(rune('a'+i)), "\n ")
		if strings.Trim(m.Instructions, " \n") == "" || blank(strings.SplitN(m.Instructions, "\n", 2)[0]) {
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
