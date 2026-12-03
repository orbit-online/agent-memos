package transport

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/txtar"
)

// genEditHostile is text made to forge structure: marker lines of the
// locked entries and of memos, escaped ones and `\` runs before them,
// here-document words, comments, key-value lines, lookups, with LF,
// CRLF and lone CR line ends.
var genEditHostile = rapid.Custom(func(r *rapid.T) string {
	ls := rapid.SliceOfN(rapid.SampledFrom([]string{
		"-- store/values/dynamic --", "-- store/bin/x --", "-- store/bin/y --", "-- m1/instructions --", "-- store/properties --",
		`\-- store/values/dynamic --`, `\\-- store/bin/x --`, `\\\-- m1/pragmas --`, "-- x --\r", "--  --",
		"EOF", "EOF_", "<<EOF", "<<E", "E", "#c", `\#c`, `\`, "linux=sh -c evil", "default=x", "filter=topic=go",
		"memo:get:topic=go", "`memo:list:topic`", "memo:get:a\\ ", "plain text", "", " ", "\t", "\r", "a\rb", "ü"}), 1, 5).Draw(r, "lines")
	return strings.Join(ls, rapid.SampledFrom([]string{"\n", "\r\n"}).Draw(r, "nl")) + rapid.SampledFrom([]string{"", "", "\r", "\n"}).Draw(r, "end")
})

// genOneLineHostile is genEditHostile on one line.
var genOneLineHostile = rapid.Map(genEditHostile, func(s string) string { return strings.ReplaceAll(s, "\n", " ") })

// genEditStore is a store with injectors and programs, memos, comments
// and blank lines, its entries in any order, with LF or CRLF line ends
// and maybe without the line feed at its end.
var genEditStore = rapid.Custom(func(r *rapid.T) string {
	nl := rapid.SampledFrom([]string{"\n", "\r\n"}).Draw(r, "nl")
	entries := []string{
		"-- store/properties --\nversion=1.0\nname=a.memo\n# c\n",
		"-- store/types --\ntopic=string\n\n",
		"-- store/values/dynamic --\nlinux=x\ndefault=x\\ y\n# not run\n",
		"-- store/bin/x --\n#!/bin/sh\n\\-- m1/instructions --\necho topic=go\nEOF\n",
		"-- store/bin/y --\nlinux=sh\n",
		"-- m1/pragmas --\nfilter=topic=go\n# keep\n",
		"-- m1/instructions --\nOne.\n",
		"-- m2/annotations --\nrationale=<<EOF\nwhy\nEOF\n",
		"-- m2/instructions --\nTwo.\n",
	}
	order := rapid.Permutation(entries).Draw(r, "order")
	src := strings.ReplaceAll(strings.Join(order, ""), "\n", nl)
	if rapid.Bool().Draw(r, "no final line feed") {
		src = strings.TrimSuffix(src, nl)
	}
	return src
})

var genSlug = rapid.SampledFrom([]string{"m1", "m2", "new", "a b", "ü", "m1 "})

// genPlace is a memo to place another next to, or text that names none.
var genPlace = rapid.SampledFrom([]string{"m1", "m2", "new", "ü", "a b", "nope", "store", ""})

// memoOrder is the store's memo order as show lists it, which is the
// order the decoded store has its memos in.
func memoOrder(r *rapid.T, svc Service, path string) []string {
	sh, err := svc.Show(path, "")
	if err != nil {
		r.Fatal(err)
	}
	st, _ := txtar.Decode([]byte(readFile(r, path)), path)
	var decoded []string
	for _, m := range st.Memos {
		decoded = append(decoded, m.Slug)
	}
	if !slices.Equal(decoded, slices.DeleteFunc(slices.Clone(sh.Memos), func(s string) bool { return !slices.Contains(decoded, s) })) {
		r.Fatalf("show lists the memos %q, the store has them as %q", sh.Memos, decoded)
	}
	return sh.Memos
}

var genPragma = rapid.OneOf(rapid.SampledFrom([]Item{
	{"filter", "topic=go"}, {"filter", "topic=rust"}, {"filter", "topic==bad"}, {"before", "m1"}, {"after", "m2"},
	{"state", "disabled"}, {"state", "bogus"}, {"bogus", "x"},
}), rapid.Custom(func(r *rapid.T) Item { return Item{"@x", genEditHostile.Draw(r, "ext")} }))

var genAnnotation = rapid.OneOf(rapid.SampledFrom([]Item{{"bogus", "x"}}),
	rapid.Custom(func(r *rapid.T) Item { return Item{"rationale", genEditHostile.Draw(r, "rationale")} }),
	rapid.Custom(func(r *rapid.T) Item { return Item{"provenance", genEditHostile.Draw(r, "provenance")} }),
	rapid.Custom(func(r *rapid.T) Item { return Item{"@y", genEditHostile.Draw(r, "ext")} }))

// editEntries are a file's entries by name and bytes, a line feed added
// to the last one as an insertion at the end adds it, without those
// keep reports true for.
func editEntries(src string, drop func(string) bool) []string {
	f := txtar.Split([]byte(src))
	var out []string
	for i, e := range f.Entries {
		b := e.Node.String()
		if i == len(f.Entries)-1 && !strings.HasSuffix(b, "\n") {
			b += "\n"
		}
		if !drop(e.Name) {
			out = append(out, b)
		}
	}
	return out
}

// Any sequence of edits through the tools leaves store/values/dynamic
// and store/bin/* byte for byte as they were, changes no entry the edit
// doesn't name, and keeps the store decoding with no problems it didn't
// have; an edit that is refused leaves the file as it was, and one that
// isn't reads back as what it wrote.
func TestEditsKeepLockedAndRest(t *testing.T) {
	dir := t.TempDir()
	var wrote, refused [3]int
	rapid.Check(t, func(r *rapid.T) {
		path := filepath.Join(dir, "a.memo")
		src := genEditStore.Draw(r, "store")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			r.Fatal(err)
		}
		svc := New(Setup{Stores: []string{path}})
		locked := LockedEntries([]byte(src))
		if len(locked) != 3 {
			r.Fatalf("locked entries %q", locked)
		}
		for range rapid.IntRange(1, 6).Draw(r, "edits") {
			before := readFile(t, path)
			problems := svc.Analyze(nil).Problems
			order := memoOrder(r, svc, path)
			var err error
			var check func()
			var touched func(string) bool
			tool := rapid.IntRange(0, 2).Draw(r, "tool")
			switch tool {
			case 0:
				m := MemoEdit{
					Slug:         genSlug.Draw(r, "slug"),
					Pragmas:      rapid.SliceOfN(genPragma, 0, 4).Draw(r, "pragmas"),
					Annotations:  rapid.SliceOfN(genAnnotation, 0, 3).Draw(r, "annotations"),
					Instructions: genEditHostile.Draw(r, "instructions"),
				}
				switch place := genPlace.Draw(r, "place"); rapid.IntRange(0, 3).Draw(r, "where") {
				case 1:
					m.BeforeMemo = place
				case 2:
					m.AfterMemo = place
				case 3:
					m.BeforeMemo, m.AfterMemo = place, place
				}
				_, err = svc.WriteMemo(path, "", m)
				touched = func(n string) bool { s, _, _ := strings.Cut(n, "/"); return s == m.Slug }
				check = func() {
					sh, err := svc.Show(path, m.Slug)
					if err != nil || !slices.Equal(sh.Pragmas, m.Pragmas) || !slices.Equal(sh.Annotations, m.Annotations) || sh.Instructions != store.TrimBlank(m.Instructions) {
						r.Fatalf("%+v reads back as %+v %v", m, sh, err)
					}
					// Placed right next to the memo named.
					memos := memoOrder(r, svc, path)
					at, to := slices.Index(memos, m.Slug), slices.Index(memos, m.BeforeMemo+m.AfterMemo)
					if m.BeforeMemo != "" && at+1 != to || m.AfterMemo != "" && at != to+1 {
						r.Fatalf("%+v placed in %q", m, memos)
					}
				}
			case 1:
				slug := genSlug.Draw(r, "slug")
				_, err = svc.DeleteMemo(path, "", slug)
				touched = func(n string) bool { s, _, _ := strings.Cut(n, "/"); return s == slug }
				check = func() {
					if _, err := svc.Show(path, slug); err == nil {
						r.Fatalf("%s still shows", slug)
					}
				}
			default:
				var e StoreEdit
				names := map[string]bool{}
				if rapid.Bool().Draw(r, "properties") {
					ps := []Item{{"version", "1.0"}, {"name", "a.memo"}, {"description", genEditHostile.Draw(r, "description")}}
					e.Properties, names["store/properties"] = &ps, true
				}
				if rapid.Bool().Draw(r, "types") {
					ts := rapid.SliceOfN(rapid.SampledFrom([]Item{{"topic", "string"}, {"topic", "number"}, {"n", "number"}, {"@t", "x"}}), 0, 2).Draw(r, "types")
					e.Types, names["store/types"] = &ts, true
				}
				if rapid.Bool().Draw(r, "static") {
					ss := []Item{{"topic", genOneLineHostile.Draw(r, "static")}}
					e.Static, names["store/values/static"] = &ss, true
				}
				if rapid.Bool().Draw(r, "docs") {
					ds := []DocItem{{"topic", strings.TrimLeft(strings.ReplaceAll(genOneLineHostile.Draw(r, "doc"), "\r", ""), " \t")}}
					e.Docs, names["store/docs"] = &ds, true
				}
				if rapid.Bool().Draw(r, "imports") {
					is := rapid.SliceOfN(rapid.SampledFrom([]Item{{"import", "b.memo"}, {"@i", "x"}}), 0, 1).Draw(r, "imports")
					e.Imports, names["store/imports"] = &is, true
				}
				_, err = svc.SetStore(path, "", e)
				touched = func(n string) bool { return names[n] }
				check = func() {
					sh, err := svc.Show(path, "")
					if err != nil {
						r.Fatal(err)
					}
					for _, c := range []struct{ got, want *[]Item }{{&sh.Properties, e.Properties}, {&sh.Types, e.Types}, {&sh.Static, e.Static}, {&sh.Imports, e.Imports}} {
						if c.want != nil && !slices.Equal(*c.got, *c.want) {
							r.Fatalf("%+v reads back as %+v", *c.want, *c.got)
						}
					}
					if e.Docs != nil && !slices.Equal(sh.Docs, *e.Docs) {
						r.Fatalf("%+v reads back as %+v", *e.Docs, sh.Docs)
					}
				}
			}
			after := readFile(t, path)
			if err != nil {
				if after != before {
					r.Fatalf("refused edit (%v) changed the file:\n%q\nto\n%q", err, before, after)
				}
				refused[tool]++
				continue
			}
			wrote[tool]++
			if got := LockedEntries([]byte(after)); !slices.Equal(got, locked) {
				r.Fatalf("locked entries changed:\n%q\nto\n%q\nfile:\n%s", locked, got, after)
			}
			if a, b := editEntries(after, touched), editEntries(before, touched); !slices.Equal(a, b) {
				r.Fatalf("entries the edit doesn't name changed:\n%q\nto\n%q", b, a)
			}
			if st, _ := txtar.Decode([]byte(after), path); st == nil {
				r.Fatalf("the store no longer decodes:\n%s", after)
			}
			if added := newProblems(problems, svc.Analyze(nil).Problems); len(added) > 0 {
				r.Fatalf("new problems %+v:\n%s", added, after)
			}
			// The other memos keep their order.
			others := func(memos []string) []string {
				return slices.DeleteFunc(memos, func(s string) bool { return touched(s + "/instructions") })
			}
			if a, b := others(memoOrder(r, svc, path)), others(order); !slices.Equal(a, b) {
				r.Fatalf("the other memos were %q, are %q:\n%s", b, a, after)
			}
			check()
		}
	})
	// The generators make edits of each tool that are written and
	// edits that are refused.
	for tool := range wrote {
		if wrote[tool] == 0 || refused[tool] == 0 {
			t.Errorf("tool %d: %d edits written, %d refused", tool, wrote[tool], refused[tool])
		}
	}
	t.Logf("written %v, refused %v", wrote, refused)
}

// Hostile text in every field that takes any text, or any text on one
// line, is written and reads back exactly; instructions without their
// leading and trailing blank lines. Documentation is the one field that
// holds no carriage return (store/docs 3).
func TestEditHostileTextReadsBack(t *testing.T) {
	dir := t.TempDir()
	rapid.Check(t, func(r *rapid.T) {
		path := filepath.Join(dir, "a.memo")
		if err := os.WriteFile(path, []byte(genEditStore.Draw(r, "store")), 0o644); err != nil {
			r.Fatal(err)
		}
		svc := New(Setup{Stores: []string{path}})
		h := func(label string) string { return genEditHostile.Draw(r, label) }
		m := MemoEdit{Slug: rapid.SampledFrom([]string{"m1", "m2", "new", "a b", "ü"}).Draw(r, "slug"), Instructions: h("instructions"),
			Pragmas:     []Item{{"filter", "topic=go"}, {"@x", h("pragma ext")}},
			Annotations: []Item{{"rationale", h("rationale")}, {"provenance", h("provenance")}, {"@y", h("annotation ext")}, {"rationale", h("rationale 2")}}}
		if _, err := svc.WriteMemo(path, "", m); err != nil {
			r.Fatal(err)
		}
		sh, err := svc.Show(path, m.Slug)
		if err != nil || !slices.Equal(sh.Pragmas, m.Pragmas) || !slices.Equal(sh.Annotations, m.Annotations) || sh.Instructions != store.TrimBlank(m.Instructions) {
			r.Fatalf("%+v reads back as %+v %v", m, sh, err)
		}
		props := []Item{{"version", "1.0"}, {"name", "a.memo"}, {"description", h("description")}, {"@p", h("store ext")}}
		static := []Item{{"topic", genOneLineHostile.Draw(r, "static")}}
		docs := []DocItem{{"topic", strings.TrimLeft(strings.ReplaceAll(genOneLineHostile.Draw(r, "doc"), "\r", ""), " \t")}}
		if _, err := svc.SetStore(path, "", StoreEdit{Properties: &props, Static: &static, Docs: &docs}); err != nil {
			r.Fatal(err)
		}
		if sh, err = svc.Show(path, ""); err != nil || !slices.Equal(sh.Properties, props) || !slices.Equal(sh.Static, static) || !slices.Equal(sh.Docs, docs) {
			r.Fatalf("%+v %+v %+v read back as %+v %v", props, static, docs, sh, err)
		}
	})
}
