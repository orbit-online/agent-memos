package txtar

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/gen"
	"github.com/orbit-online/agent-memos/internal/parse"
)

// genKey is a key made to forge structure, or one with no form.
var genKey = rapid.OneOf(rapid.SampledFrom([]string{
	"k", "filter", "rationale", "provenance", "description", "@x", `\`, `\\@x`, "#", "#c", "-- a", "-- a/pragmas --", "<<EOF", "", "a=b", "a\rb", "a\nb", "k ",
}), rapid.StringOfN(gen.TextRune, 1, 4, -1))

// genSubject is a docs subject, or text with no form as one.
var genSubject = rapid.OneOf(rapid.SampledFrom([]string{
	"topic", "topic=a\\ b", `\`, `a\`, `a\\`, "#x", `\#x`, "--", "-- a --", "a b", "a\tb", "a\rb", "", "a=b # c",
}), rapid.StringOfN(gen.TextRune, 1, 4, -1))

// genDocText is documentation, or text with no form as it.
var genDocText = rapid.OneOf(rapid.SampledFrom([]string{"", "x", " x", "\tx", "x --", "# x", "a\nb", "a\rb", "x "}), gen.OneLine)

// genKVFile is a file of key-value and docs entries whose lines read,
// here-documents included, among comments, blank and broken lines.
var genKVFile = rapid.Custom(func(r *rapid.T) []byte {
	var b strings.Builder
	nl := rapid.SampledFrom([]string{"\n", "\r\n"})
	for _, name := range rapid.SliceOfN(rapid.SampledFrom([]string{"store/properties", "a/pragmas", "a/annotations", "store/docs", "a/instructions"}), 1, 3).Draw(r, "entries") {
		b.WriteString("-- " + name + " --" + nl.Draw(r, "nl"))
		pool := []string{"k=v", "k=w", "filter=a=b", "#c", "", "no equals", "=x", "rationale=<<E|x|E", "provenance=<<E|x|E", "@k=<<E|\\-- a --||E", "@k=v", "description=<<EOF|a|EOF"}
		if name == "store/docs" {
			pool = []string{"topic # x", "topic", "a=b\\ c # y", "bad #x", "#c", "", `\#h # z`}
		}
		for _, l := range rapid.SliceOfN(rapid.SampledFrom(pool), 0, 5).Draw(r, "lines") {
			for _, part := range strings.Split(l, "|") {
				b.WriteString(part + nl.Draw(r, "nl"))
			}
		}
		if rapid.Bool().Draw(r, "unterminated") {
			b.WriteString("rationale=<<U" + nl.Draw(r, "nl") + "u" + nl.Draw(r, "nl"))
		}
	}
	return []byte(strings.TrimSuffix(b.String(), rapid.SampledFrom([]string{"", "\n"}).Draw(r, "end")))
})

// mutate keeps, drops or changes the value of each of have, and inserts
// items gen draws.
func mutate[T any](r *rapid.T, have []T, gen *rapid.Generator[T], change func(T, string) T) []T {
	var out []T
	for _, it := range have {
		switch rapid.IntRange(0, 3).Draw(r, "mutate") {
		case 0:
		case 1:
			out = append(out, change(it, genHostile.Draw(r, "value")))
		default:
			out = append(out, it)
		}
		if rapid.IntRange(0, 3).Draw(r, "insert") == 0 {
			out = append(out, gen.Draw(r, "new"))
		}
	}
	return out
}

// contentKids are the line nodes of an entry's content.
func contentKids(e *parse.Node) []*parse.Node { return e.Kids[1:] }

// entryTexts are the names and line texts of a file's entries.
func entryTexts(f File) [][]string {
	var out [][]string
	for _, e := range f.Entries {
		out = append(out, append([]string{e.Name}, lineTexts(e)...))
	}
	return out
}

func kvKeys(kvs []KV) []KV {
	out := slices.Clone(kvs)
	for i := range out {
		out[i].Line, out[i].Col = 0, 0
	}
	return out
}

// Inserting or removing an entry or a line, whatever its text, changes
// no other entry or line; what is inserted reads back as itself. Only
// text with no form is refused.
func TestInsertRemoveKeepStructure(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genAnyFile.Draw(r, "src")
		root := Parse(src)
		before := SplitTree(root, string(src))
		var got *parse.Node
		var err error
		want := entryTexts(before)
		at := func(n int) int { return rapid.IntRange(0, n).Draw(r, "at") }
		switch op := rapid.IntRange(0, 4).Draw(r, "op"); {
		case op == 0 || len(before.Entries) == 0:
			name := rapid.OneOf(rapid.SampledFrom([]string{"a/pragmas", "store/docs", "x/instructions", " a", "a/", "a//b", "./a", "a\nb", "a\rb", "-- a --", ""}),
				rapid.StringOfN(gen.TextRune, 1, 6, -1)).Draw(r, "name")
			i := at(len(before.Entries))
			var b *parse.Node
			if i < len(before.Entries) {
				b = before.Entries[i].Node
			}
			got, err = InsertEntry(root, b, name)
			if (err != nil) != !EntryName(name) {
				r.Fatalf("InsertEntry %q: error %v", name, err)
			}
			want = slices.Insert(want, i, []string{name})
		case op == 1:
			i := at(len(before.Entries) - 1)
			got, err = RemoveEntry(root, before.Entries[i].Node)
			want = slices.Delete(want, i, i+1)
		case op == 2 || op == 3:
			i := at(len(before.Entries) - 1)
			e := before.Entries[i]
			kids := contentKids(e.Node)
			j := at(len(kids))
			var b *parse.Node
			if j < len(kids) {
				b = kids[j]
			}
			endsBroken := len(kids) > 0 && kids[len(kids)-1].Kind == KHere && kids[len(kids)-1].Diag != nil
			if op == 2 {
				key, value := genKey.Draw(r, "key"), genHostile.Draw(r, "value")
				got, err = InsertValue(root, e.Node, b, key, value)
				wantErr := SectionOf(e.Name) != KeyValueSection || key == "" || strings.ContainsAny(key, "=\r\n") ||
					strings.Contains(value, "\n") && !Here(e.Name, key) || b == nil && endsBroken
				if (err != nil) != wantErr {
					r.Fatalf("InsertValue %q=%q in %s: error %v", key, value, e.Name, err)
				}
				if err != nil {
					return
				}
				// The key-value lines are those before, with the new
				// one where it was inserted.
				pos := 0
				for _, k := range kids[:j] {
					if k.Kind == KKV || k.Kind == KHere || k.Kind == parse.Error {
						pos++
					}
				}
				after := SplitTree(got, got.String()).Entries[i]
				wantKV := slices.Insert(kvKeys(KeyValue(e)), pos, KV{Key: key, Value: value, Here: Here(e.Name, key) && (strings.Contains(value, "\n") || strings.HasPrefix(value, "<<"))})
				if g := kvKeys(KeyValue(after)); !slices.Equal(g, wantKV) {
					r.Fatalf("%q=%q inserted in %s of %q:\n%+v\nwant\n%+v\n%s", key, value, e.Name, src, g, wantKV, got.String())
				}
				want[i] = append([]string{e.Name}, lineTexts(after)...)
			} else {
				subject, doc := genSubject.Draw(r, "subject"), genDocText.Draw(r, "doc")
				got, err = InsertDoc(root, e.Node, b, subject, doc)
				wantErr := SectionOf(e.Name) != DocsSection || !docSubject(subject) || strings.ContainsAny(doc, "\r\n") || strings.TrimLeft(doc, " \t") != doc
				if (err != nil) != wantErr {
					r.Fatalf("InsertDoc %q %q in %s: error %v", subject, doc, e.Name, err)
				}
				if err != nil {
					return
				}
				after := SplitTree(got, got.String()).Entries[i]
				texts := lineTexts(after)
				if len(texts) != len(e.Content)+1 || !slices.Equal(slices.Delete(slices.Clone(texts), j, j+1), lineTexts(e)) {
					r.Fatalf("%q %q inserted at %d in %s:\n%q\nwas\n%q", subject, doc, j, e.Name, texts, lineTexts(e))
				}
				if d, ok := docOf(contentKids(after.Node)[j]); !ok || d != (Doc{subject, doc}) {
					r.Fatalf("%q %q inserted in %s reads as %+v %v: %q", subject, doc, e.Name, d, ok, texts[j])
				}
				want[i] = append([]string{e.Name}, texts...)
			}
		default:
			i := at(len(before.Entries) - 1)
			e := before.Entries[i]
			kids := contentKids(e.Node)
			if len(kids) == 0 {
				return
			}
			j := at(len(kids) - 1)
			got, err = RemoveLine(root, kids[j])
			// A here-document is several lines.
			var texts []string
			for k, n := range kids {
				if k != j {
					for _, l := range LineNodes(n) {
						texts = append(texts, LineText(l))
					}
				}
			}
			want[i] = append([]string{e.Name}, texts...)
		}
		if err != nil {
			return
		}
		out := got.String()
		if g := entryTexts(Split([]byte(out))); !slices.EqualFunc(g, want, slices.Equal) {
			r.Fatalf("%q edited:\n%q\nwant\n%q\n%s", src, g, want, out)
		}
	})
}

// SetPairs and SetDocs make an entry's items those given, keep every
// line that isn't an item in order, change no other entry, and change
// nothing when given the items the entry has.
func TestSetItemsKeepsStructure(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := rapid.OneOf(genAnyFile, genKVFile).Draw(r, "src")
		root := Parse(src)
		f := SplitTree(root, string(src))
		var idx []int // indexes in root.Kids of key-value and docs entries
		for k, n := range root.Kids {
			if n.Kind == KEntry && SectionOf(n.Kids[0].Kid(KName).Text) != FreeFormSection {
				idx = append(idx, k)
			}
		}
		if len(idx) == 0 {
			return
		}
		i := rapid.SampledFrom(idx).Draw(r, "entry")
		e := root.Kids[i]
		name := e.Kids[0].Kid(KName).Text
		docs := SectionOf(name) == DocsSection
		nonItems := func(e *parse.Node) []string {
			var out []string
			for _, n := range contentKids(e) {
				_, p := pairOf(n)
				_, d := docOf(n)
				if docs && !d || !docs && !p {
					// By line texts: an insertion at the end adds the
					// line feed that ends the file.
					for _, l := range LineNodes(n) {
						out = append(out, LineText(l))
					}
					out = append(out, "")
				}
			}
			return out
		}
		var got *parse.Node
		var err error
		if docs {
			have := Docs(e)
			if same, err := SetDocs(root, i, have); err != nil || same.String() != string(src) {
				r.Fatalf("SetDocs of its own docs: %v\n%q\nwas\n%q", err, same.String(), src)
			}
			gen := rapid.Custom(func(r *rapid.T) Doc { return Doc{genSubject.Draw(r, "subject"), genDocText.Draw(r, "doc")} })
			want := mutate(r, have, gen, func(d Doc, text string) Doc {
				return Doc{d.Subject, strings.TrimLeft(strings.Split(text, "\n")[0], " \t\r")}
			})
			got, err = SetDocs(root, i, want)
			bad := slices.ContainsFunc(want, func(d Doc) bool {
				return !docSubject(d.Subject) || strings.ContainsAny(d.Text, "\r\n") || strings.TrimLeft(d.Text, " \t") != d.Text
			})
			if err != nil {
				if !bad {
					r.Fatalf("SetDocs %q: %v", want, err)
				}
				return
			}
			if g := Docs(got.Kids[i]); !slices.Equal(g, want) && !(len(g) == 0 && len(want) == 0) {
				r.Fatalf("SetDocs %q in %q: %q\n%s", want, src, g, got.String())
			}
		} else {
			have := Pairs(e)
			if same, err := SetPairs(root, i, have); err != nil || same.String() != string(src) {
				r.Fatalf("SetPairs of its own pairs: %v\n%q\nwas\n%q", err, same.String(), src)
			}
			gen := rapid.Custom(func(r *rapid.T) Pair { return Pair{genKey.Draw(r, "key"), genHostile.Draw(r, "value")} })
			want := mutate(r, have, gen, func(p Pair, v string) Pair { return Pair{p.Key, v} })
			got, err = SetPairs(root, i, want)
			bad := slices.ContainsFunc(want, func(p Pair) bool {
				return p.Key == "" || strings.ContainsAny(p.Key, "=\r\n") || strings.Contains(p.Value, "\n") && !Here(name, p.Key)
			})
			if err != nil {
				if !bad {
					r.Fatalf("SetPairs %q: %v", want, err)
				}
				return
			}
			if g := Pairs(got.Kids[i]); !slices.Equal(g, want) && !(len(g) == 0 && len(want) == 0) {
				r.Fatalf("SetPairs %q in %q: %q\n%s", want, src, g, got.String())
			}
		}
		if a, b := nonItems(got.Kids[i]), nonItems(e); !slices.Equal(a, b) {
			r.Fatalf("lines other than items of %s: %q, were %q\n%s", name, a, b, got.String())
		}
		after := SplitTree(got, got.String())
		for k, b := range f.Entries {
			if a := after.Entries[k]; a.Name != b.Name || b.Node != e && !slices.Equal(lineTexts(a), lineTexts(b)) {
				r.Fatalf("entry %s changed from %q to %q", b.Name, lineTexts(b), lineTexts(a))
			}
		}
	})
}

// Moving entries keeps the line texts of every entry, moved or not, and
// the order of the others, and puts the moved ones, in their order,
// before the entry named or at the end.
func TestMoveEntriesKeepsStructure(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genAnyFile.Draw(r, "src")
		root := Parse(src)
		f := SplitTree(root, string(src))
		n := len(f.Entries)
		if n == 0 {
			return
		}
		move := rapid.SliceOfNDistinct(rapid.IntRange(0, n-1), 1, n, rapid.ID[int]).Draw(r, "move")
		slices.Sort(move)
		to := rapid.IntRange(0, n).Draw(r, "before")
		var nodes []*parse.Node
		var moved, want [][]string
		for _, k := range move {
			nodes = append(nodes, f.Entries[k].Node)
			moved = append(moved, entryTexts(f)[k])
		}
		var before *parse.Node
		if to < n {
			before = f.Entries[to].Node
		}
		got, err := MoveEntries(root, nodes, before)
		if (err != nil) != slices.Contains(move, to) {
			r.Fatalf("MoveEntries %v before %d: %v", move, to, err)
		}
		if err != nil {
			return
		}
		for k, e := range entryTexts(f) {
			if k == to {
				want = append(want, moved...)
			}
			if !slices.Contains(move, k) {
				want = append(want, e)
			}
		}
		if to == n {
			want = append(want, moved...)
		}
		if g := entryTexts(SplitTree(got, got.String())); !slices.EqualFunc(g, want, slices.Equal) {
			r.Fatalf("%q moved %v before %d:\n%q\nwant\n%q\n%s", src, move, to, g, want, got.String())
		}
	})
}
