package txtar

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/internal/store"
)

// Entry names 4: every entry SLUG/SECTION but a store entry holds
// properties of the memo SLUG, also when SECTION names no section.
func TestMemoOf(t *testing.T) {
	for name, want := range map[string]string{"go/pragmas": "go", "gone/note": "gone",
		"store/pragmas": "", "store/bin/x": "", "a/b/c": "", "@x/pragmas": "", "go": ""} {
		if slug, ok := MemoOf(name); ok != (want != "") || ok && slug != want {
			t.Errorf("MemoOf(%q) is %q, %v", name, slug, ok)
		}
	}
}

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

func ignored(src, source string, ws []store.Problem) []string {
	var got []string
	for _, p := range Ignore([]byte(src), "x", "x", ws) {
		s := fmt.Sprintf("%s %s:%d", p.Name, p.Source, p.Line)
		if p.Name == PUnusedIgnore {
			s += fmt.Sprintf(":%d-%d %s", p.Col, p.EndCol, p.Msg)
		}
		got = append(got, s)
	}
	return got
}

// Each scope covers its warnings, and each name that covers none, is
// misplaced or names no warning it can ignore is unused-ignore.
func TestIgnore(t *testing.T) {
	src := "# lint-ignore-file bom, nope\n" +
		"-- store/properties --\n" + // 2
		"version=1.0\n" +
		"name=x.memo\n" +
		"# lint-ignore blank-line\n" + // 5
		"# a comment between\n" +
		"\n" + // 7
		"-- store/docs --\n" +
		"#lint-ignore unused-documentation\n" + // 9
		"topic # x\n" +
		"# lint-ignore empty-documentation\n" + // 11
		"other\n" +
		"-- a/pragmas --\n" + // 13
		"# lint-ignore-memo no-filter,unused-ignore\n" +
		"-- a/instructions --\n" + // 15
		"Read `memo:get:x=y`.\n" +
		"-- b/instructions --\n" + // 17
		"x\n" +
		"-- store/types --\n" + // 19
		"# lint-ignore-memo empty\n" +
		"# lint-ignore\n" + // 21
		"t=string\n" +
		"-- c/annotations --\n" + // 23
		"rationale=<<E\n" +
		"# lint-ignore-memo empty\n" + // 25: here-document text
		"E\n"
	w := func(name string, line int) store.Problem {
		return store.Problem{Name: name, Source: "x", Loc: store.Loc{Line: line}}
	}
	ws := []store.Problem{
		w("bom", 1), w("blank-line", 7), w("unused-documentation", 10), w("unused-documentation", 12),
		w("no-filter", 13), w("unknown-lookup", 16), w("no-filter", 17), w("empty", 0), w("empty", 23),
		{Name: "bom", Source: "y", Loc: store.Loc{Line: 1}},
	}
	want := []string{
		"unused-documentation x:12", "unknown-lookup x:16", "no-filter x:17", "empty x:0", "empty x:23", "bom y:1",
		"unused-ignore x:1:25-29 nope names no warning",
		"unused-ignore x:11:15-34 lint-ignore empty-documentation ignores no warning",
		"unused-ignore x:14:30-43 no lint directive ignores unused-ignore",
		"unused-ignore x:20:0-0 lint-ignore-memo belongs in a memo's pragmas or annotations",
		"unused-ignore x:21:14-14 lint-ignore names no warning",
	}
	if got := ignored(src, "x", ws); !slices.Equal(got, want) {
		t.Errorf("ignored\n%q\nwant\n%q", got, want)
	}
	// No directive ignores unused-ignore.
	got := ignored("# lint-ignore-file unused-ignore,bom\n-- store/properties --\n# lint-ignore x\n", "x", ws[:1])
	want = []string{
		"unused-ignore x:1:20-33 no lint directive ignores unused-ignore",
		"unused-ignore x:3:15-16 x names no warning",
	}
	if !slices.Equal(got, want) {
		t.Errorf("ignored %q, want %q", got, want)
	}
	// A name with ? ignores like the plain name and may ignore none,
	// but must still name a case, right after it.
	got = ignored("# lint-ignore-file bom?, empty?,nope?, empty ?,unused-ignore?,?\n-- store/properties --\n", "x", ws[:1])
	want = []string{
		"unused-ignore x:1:33-38 nope? names no warning",
		"unused-ignore x:1:40-47 empty ? names no warning",
		"unused-ignore x:1:63-64 lint-ignore-file names no warning",
	}
	if !slices.Equal(got, want) {
		t.Errorf("ignored %q, want %q", got, want)
	}
	// Misplaced directives in the file's comment, with or without ?.
	got = ignored("# lint-ignore bom?\n# lint-ignore-memo bom\n-- store/properties --\n", "x", ws[:1])
	want = []string{"bom x:1",
		"unused-ignore x:1:0-0 lint-ignore belongs in a key-value section or store/docs",
		"unused-ignore x:2:0-0 lint-ignore-memo belongs in a memo's pragmas or annotations"}
	if !slices.Equal(got, want) {
		t.Errorf("ignored %q, want %q", got, want)
	}
}

func TestAddIgnore(t *testing.T) {
	const src = "-- store/properties --\n" + // 1
		"version=1.0\n" +
		"name=x\n" +
		"-- store/docs --\n" + // 4
		"# lint-ignore a\n" +
		"# note\n" +
		"topic # x\n" + // 7
		"-- m/annotations --\n" + // 8
		"rationale=<<E\n" +
		"text\n" + // 10
		"E\n" +
		"-- m/instructions --\n" + // 12
		"x\n" +
		"-- n/pragmas --\n" + // 14
		"filter=a=b\n" +
		"-- n/annotations --\n" + // 16
		"# lint-ignore-memo\n"
	for _, c := range []struct {
		src, scope, name string
		line             int
		want             string // "" for an error
	}{
		{src, IgnoreLine, "x", 2, strings.Replace(src, "version", "# lint-ignore x\nversion", 1)},
		{src, IgnoreLine, "x", 7, strings.Replace(src, "# lint-ignore a", "# lint-ignore a,x", 1)},
		{src, IgnoreLine, "a", 7, ""},
		{src, IgnoreLine, "x", 9, strings.Replace(src, "rationale", "# lint-ignore x\nrationale", 1)},
		{src, IgnoreLine, "x", 10, ""},
		{src, IgnoreLine, "x", 13, ""},
		{src, IgnoreLine, "x", 4, ""},
		{src, IgnoreMemo, "x", 10, strings.Replace(src, "-- m/annotations", "-- m/pragmas --\n# lint-ignore-memo x\n-- m/annotations", 1)},
		{src, IgnoreMemo, "x", 15, strings.Replace(src, "# lint-ignore-memo\n", "# lint-ignore-memo x\n", 1)},
		{src, IgnoreMemo, "x", 7, ""},
		{"-- a/instructions --\n-- a/pragmas --\nfilter=x=y", IgnoreMemo, "x", 1, "-- a/instructions --\n-- a/pragmas --\n# lint-ignore-memo x\nfilter=x=y"},
		{"-- a/pragmas --", IgnoreMemo, "x", 1, "-- a/pragmas --\n# lint-ignore-memo x\n"},
		{src, IgnoreFile, "x", 0, "# lint-ignore-file x\n" + src},
		{"note\n" + src, IgnoreFile, "x", 0, "note\n# lint-ignore-file x\n" + src},
		{"# lint-ignore-file a, \n" + src, IgnoreFile, "x", 0, "# lint-ignore-file a,x\n" + src},
		{"# lint-ignore-file a,\r\n" + src, IgnoreFile, "x", 0, "# lint-ignore-file a,x\r\n" + src},
		{"# lint-ignore-file a\n" + src, IgnoreFile, "a", 0, ""},
		{"# lint-ignore-file b\n# lint-ignore-file a\n" + src, IgnoreFile, "a", 0, ""},
		{"# lint-ignore-file a?\n" + src, IgnoreFile, "a", 0, ""},
		{"# lint-ignore-file ?\n" + src, IgnoreFile, "x", 0, "# lint-ignore-file ?,x\n" + src},
		{"# lint-ignore-file b\n" + src, IgnoreFile, PUnusedIgnore, 1, ""},
		{"note", IgnoreFile, "x", 0, "note\n# lint-ignore-file x\n"},
	} {
		got, err := AddIgnore([]byte(c.src), c.scope, c.name, c.line)
		if c.want == "" && err == nil || c.want != "" && string(got) != c.want {
			t.Errorf("AddIgnore(%q, %s %s, line %d) = %q, %v, want %q", c.src, c.scope, c.name, c.line, got, err, c.want)
		}
	}
}

// Inserting or setting a comment line, whatever the text, changes no
// other line, and the line reads back as a comment. Only text that
// isn't one line starting with # is refused, and an insertion after an
// unterminated here-document.
func TestCommentEditsKeepStructure(t *testing.T) {
	nonComments := func(f File) (out []string) {
		for _, e := range f.Entries {
			out = append(out, "-- "+e.Name)
			for _, l := range e.Content {
				if l.Node.Kind != KHash {
					out = append(out, string(l.Node.Kind)+" "+l.Text)
				}
			}
		}
		return out
	}
	rapid.Check(t, func(r *rapid.T) {
		src := genAnyFile.Draw(r, "src")
		root := Parse(src)
		before := SplitTree(root, string(src))
		set := rapid.OneOf(genHostile, rapid.Map(genHostile, func(s string) string { return "#" + s })).Draw(r, "text")
		i := rapid.IntRange(-1, len(before.Entries)-1).Draw(r, "entry") // -1: the file's comment
		var got *parse.Node
		var err error
		wantErr := !strings.HasPrefix(set, "#") || strings.ContainsAny(set, "\r\n")
		var lines []Line
		if i < 0 {
			lines = before.Comment
		} else {
			lines = before.Entries[i].Content
		}
		var setOn *parse.Node
		for _, l := range lines {
			if k := l.Node.Kind; k == KHash || i < 0 && k == KText {
				setOn = l.Node
			}
		}
		setting := setOn != nil && rapid.Bool().Draw(r, "set")
		if setting {
			got, err = SetComment(root, setOn, set)
		} else {
			var entry, at *parse.Node
			if i >= 0 {
				entry = before.Entries[i].Node
				kids := entry.Kids[1:]
				if j := rapid.IntRange(-1, len(kids)-1).Draw(r, "before"); j >= 0 {
					at = kids[j]
				} else if len(kids) > 0 && kids[len(kids)-1].Kind == KHere && kids[len(kids)-1].Diag != nil {
					wantErr = true
				}
				wantErr = wantErr || SectionOf(before.Entries[i].Name) == FreeFormSection
			}
			got, err = InsertComment(root, entry, at, set)
		}
		if (err != nil) != wantErr {
			r.Fatalf("%q in %q: error %v, want one %v", set, src, err, wantErr)
		}
		if err != nil {
			return
		}
		after := Split([]byte(got.String()))
		if a, b := nonComments(after), nonComments(before); !slices.Equal(a, b) {
			r.Fatalf("%q in %q: lines\n%q\nwere\n%q", set, src, a, b)
		}
		n := func(f File) (n int) {
			ls := f.Comment
			for _, e := range f.Entries {
				ls = append(ls, e.Content...)
			}
			for _, l := range ls {
				if l.Text == set {
					n++
				}
			}
			return n
		}
		if setting && n(after) == 0 || !setting && n(after) != n(before)+1 {
			r.Fatalf("%q in %q: no line reads as it:\n%s", set, src, got)
		}
	})
}
