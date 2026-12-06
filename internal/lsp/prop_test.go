package lsp

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/gen"
	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/store"
	"github.com/orbit-online/agent-memos/internal/transport"
	"github.com/orbit-online/agent-memos/internal/txtar"
)

var (
	smallRune   = rapid.SampledFrom([]rune("ab"))
	specialRune = rapid.SampledFrom([]rune("-=#\\<@/ .\t{}*?,`:!~  é😀"))
	anyRune     = rapid.Rune().Filter(func(r rune) bool { return r != '\n' && r != '\r' })
	textRune    = rapid.OneOf(smallRune, smallRune, specialRune, specialRune, anyRune)
	genText     = rapid.StringOfN(textRune, 0, 8, -1)
)

var genDocLine = rapid.OneOf(
	gen.FileLine,
	gen.FileLine,
	gen.FileLine,
	gen.FileLine,
	rapid.Custom(func(r *rapid.T) string {
		key := rapid.OneOf(rapid.SampledFrom([]string{"filter", "before", "after", "state", "name", "import", "rationale", "provenance", "topic", "#c", `\#k`}), genText).Draw(r, "key")
		return key + rapid.SampledFrom([]string{"=", "=", ""}).Draw(r, "eq") + genText.Draw(r, "value")
	}),
	rapid.Custom(func(r *rapid.T) string { return "k=<<" + rapid.SampledFrom([]string{"E", "EOF"}).Draw(r, "w") }),
	rapid.SampledFrom([]string{"E", "EOF", ""}),
	rapid.Custom(func(r *rapid.T) string {
		return genText.Draw(r, "a") + "`memo:" + rapid.SampledFrom([]string{"get:", "list", "list:", ""}).Draw(r, "k") + genText.Draw(r, "b") + "`" + genText.Draw(r, "c")
	}),
	genText,
)

var genDoc = rapid.Custom(func(r *rapid.T) string {
	return strings.Join(rapid.SliceOfN(genDocLine, 0, 12).Draw(r, "lines"), "\n")
})

// genStores is the documents of one to three stores, which often import
// each other.
var genStores = rapid.Custom(func(r *rapid.T) []string {
	docs := make([]string, rapid.IntRange(1, 3).Draw(r, "stores"))
	for i := range docs {
		// Mostly a name of its own, so the stores import each other more
		// often than they collide.
		own := rapid.Just("s" + strconv.Itoa(i) + ".memo")
		docs[i] = headedAs(rapid.OneOf(own, own, own, gen.StoreName), rapid.OneOf(genDoc, genDoc, genCRDoc)).Draw(r, "doc")
	}
	// Often a memo of one store orders itself against a memo of another
	// through an import, so a qualified reference resolves, and looks up a
	// notification both memos often cover.
	if len(docs) > 1 && rapid.IntRange(0, 3).Draw(r, "link") > 0 {
		from := rapid.IntRange(0, len(docs)-1).Draw(r, "from")
		to := (from + rapid.IntRange(1, len(docs)-1).Draw(r, "to")) % len(docs)
		name := "s" + strconv.Itoa(to)
		key, alias := "import", name
		if rapid.Bool().Draw(r, "keyed") {
			key, alias = "x", "x"
		}
		slug := rapid.SampledFrom([]string{"m", "n"}).Draw(r, "slug")
		attr := rapid.SampledFrom([]string{"a", "b"}).Draw(r, "attr")
		simple := rapid.SampledFrom([]string{attr + "=a", attr + "={a,b}", attr + "={a,b}", attr + "!=b"})
		filter := rapid.OneOf(simple, simple, simple, gen.FilterText)
		docs[from] += "\n-- store/imports --\n" + key + "=" + name + ".memo\n-- k/pragmas --\nfilter=" + filter.Draw(r, "filter") + "\n" +
			rapid.SampledFrom([]string{"before", "after"}).Draw(r, "order") + "=" + alias + "/" + slug + "\n-- k/instructions --\nSee `memo:get:" + attr + "=a`."
		docs[to] += "\n-- " + slug + "/pragmas --\nfilter=" + filter.Draw(r, "filter") + "\n-- " + slug + "/instructions --\n" + slug
		if rapid.IntRange(0, 3).Draw(r, "documented") > 0 {
			docs[to] += "\n-- store/docs --\n" + attr + "=a # one\n" + attr + "=b # other"
		}
	}
	return docs
})

// open opens docs at /0.memo, /1.memo and so on.
func open(r *rapid.T, docs []string) (*Server, []uri.URI) {
	s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, setup: stores(), docs: map[uri.URI]string{}, exited: make(chan struct{})}
	s.utf8.Store(rapid.Bool().Draw(r, "utf8"))
	var us []uri.URI
	for i, d := range docs {
		us = append(us, uri.File("/"+strconv.Itoa(i)+".memo"))
		s.set(us[i], &d)
	}
	return s, us
}

func TestTokensOnRandomDocuments(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		doc := headed(genDoc).Draw(r, "doc")
		lines := strings.Split(doc, "\n")
		prev := token{line: -1}
		for _, tk := range tokens(doc) {
			if tk.line >= len(lines) || tk.start < 0 || tk.start >= tk.end || tk.end > len(lines[tk.line]) {
				r.Fatalf("token %+v outside its line %q", tk, lines[min(tk.line, len(lines)-1)])
			}
			if tk.line < prev.line || tk.line == prev.line && tk.start < prev.end {
				r.Fatalf("token %+v overlaps or precedes %+v", tk, prev)
			}
			prev = tk
		}
	})
}

func TestPositionsRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		line := genText.Draw(r, "line")
		for _, enc := range []bool{false, true} {
			s := &Server{}
			s.utf8.Store(enc)
			for b := 0; b <= len(line); b++ {
				if b < len(line) && !utf8.RuneStart(line[b]) {
					continue
				}
				if got := s.byteOf(line, s.char(line, b)); got != b {
					r.Fatalf("utf8=%v: byte %d of %q goes to %d and back to %d", enc, b, line, s.char(line, b), got)
				}
			}
		}
	})
}

// Every feature answers at every position of any document, opened with
// the stores it imports, without an error. Every range it returns lies in
// the document it names, starts no later than it ends and falls on
// character boundaries in the negotiated encoding. A reference covers the
// whole attribute name under the cursor, a declaration and a definition
// of that name the store/types line that types it, and a symbol selection
// the entry name. The definition of an import is the store it names, of a
// memo reference the first entry of the memo, of a value its
// documentation and of a lookup the memos that cover it.
func TestFeaturesAnywhere(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		docs := genStores.Draw(r, "docs")
		s, us := open(r, docs)
		texts := map[uri.URI]string{}
		for i, u := range us {
			texts[u] = docs[i]
		}
		i := rapid.IntRange(0, len(docs)-1).Draw(r, "doc")
		doc, u := docs[i], us[i]
		// in returns the text l covers and the text before it.
		in := func(what string, l protocol.Location) (string, string) {
			text, ok := texts[l.URI]
			if !ok {
				r.Fatalf("%s in %s, which isn't open", what, l.URI)
			}
			start, end := span(r, s, what, text, l.Range)
			return text[start:end], text[:start]
		}
		c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
		ctx := protocol.WithClient(context.Background(), c)
		if err := s.publish(ctx); err != nil {
			r.Fatal(err)
		}
		for v, ds := range c.diags {
			for _, d := range ds {
				in(fmt.Sprint("diagnostic ", d.Code), protocol.Location{URI: v, Range: d.Range})
			}
		}
		acts, err := s.CodeAction(ctx, &protocol.CodeActionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Context: protocol.CodeActionContext{Diagnostics: c.diags[u]}})
		if err != nil {
			r.Fatal(err)
		}
		for _, a := range acts {
			a := a.(*protocol.CodeAction)
			for v, es := range a.Edit.Changes {
				for _, e := range es {
					in(a.Title, protocol.Location{URI: v, Range: e.Range})
				}
			}
		}
		toks, err := s.SemanticTokensFull(ctx, &protocol.SemanticTokensParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}})
		if err != nil {
			r.Fatal(err)
		}
		var p protocol.Position
		for i := 0; i+4 < len(toks.Data); i += 5 {
			if toks.Data[i] > 0 {
				p.Character = 0
			}
			p = protocol.Position{Line: p.Line + toks.Data[i], Character: p.Character + toks.Data[i+1]}
			in("token", protocol.Location{URI: u, Range: protocol.Range{Start: p, End: protocol.Position{Line: p.Line, Character: p.Character + toks.Data[i+2]}}})
		}

		starts, lines := lspLines(doc) // client lines
		a, _ := s.analysis(u)          // the analysis requests on u answer from
		// Cursors are often where names, values, lookups and memo slugs are
		// written: on a or b, which most names and values are, right after
		// an = or a /, or in a lookup.
		var spots [4][][2]int
		for n, l := range lines {
			lookup := -1
			for j := range len(l) {
				switch {
				case strings.HasPrefix(l[j:], "`memo:"):
					lookup = j
				case l[j] == '`':
					lookup = -1
				}
				if l[j] == 'a' || l[j] == 'b' {
					spots[0] = append(spots[0], [2]int{n, j})
				}
				if j > 0 && l[j-1] == '=' {
					spots[1] = append(spots[1], [2]int{n, j})
				}
				if lookup >= 0 {
					spots[2] = append(spots[2], [2]int{n, j})
				}
				if j > 0 && l[j-1] == '/' {
					spots[3] = append(spots[3], [2]int{n, j})
				}
			}
		}
		for range rapid.IntRange(1, 12).Draw(r, "cursors") {
			n := rapid.IntRange(0, len(lines)).Draw(r, "line")
			l, b := "", 0 // the line of the cursor and its byte there
			if n < len(lines) {
				l = lines[n]
				b = rapid.IntRange(0, len(l)).Draw(r, "byte")
			}
			if k := rapid.IntRange(-1, 3).Draw(r, "spot"); k >= 0 && len(spots[k]) > 0 {
				spot := rapid.SampledFrom(spots[k]).Draw(r, "at")
				n, l, b = spot[0], lines[spot[0]], spot[1]
			}
			for b < len(l) && !utf8.RuneStart(l[b]) {
				b++ // a client's cursor is never inside a character
			}
			off := -1
			if n < len(lines) {
				off = starts[n] + b
			}
			cursor(r, s, a, in, texts, u, n, l, b, off)
		}

		syms, err := s.DocumentSymbol(ctx, &protocol.DocumentSymbolParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}})
		if err != nil {
			r.Fatal(err)
		}
		checkSymbols(r, syms.(protocol.DocumentSymbolSlice), protocol.Range{End: protocol.Position{Line: uint32(len(lines))}})
		var names func(syms []protocol.DocumentSymbol, parent string)
		names = func(syms []protocol.DocumentSymbol, parent string) {
			for _, sym := range syms {
				in("symbol "+sym.Name, protocol.Location{URI: u, Range: sym.Range})
				want := sym.Name
				if parent != "" {
					want = parent + "/" + sym.Name
				}
				if got, _ := in("symbol "+sym.Name, protocol.Location{URI: u, Range: sym.SelectionRange}); got != want {
					r.Fatalf("selection of symbol %q covers %q", want, got)
				}
				names(sym.Children, sym.Name)
			}
		}
		names(syms.(protocol.DocumentSymbolSlice), "")
	})
}

// cursor asks for completion, hover, references and definition at byte b
// of line l, line n of the document u and byte off of its text (-1 on a
// line past the last), and checks the ranges they return against a, the
// analysis they answer from.
func cursor(r *rapid.T, s *Server, a *analysed, in func(string, protocol.Location) (string, string), texts map[uri.URI]string, u uri.URI, n int, l string, b, off int) {
	ctx := context.Background()
	tdp := protocol.TextDocumentPositionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Position: protocol.Position{Line: uint32(n), Character: s.char(l, b)}}
	res, err := s.Completion(ctx, &protocol.CompletionParams{TextDocumentPositionParams: tdp})
	if err != nil {
		r.Fatal(err)
	}
	for _, it := range res.(*protocol.CompletionList).Items {
		e := it.TextEdit.(*protocol.TextEdit).Range
		in("completion "+it.Label, protocol.Location{URI: u, Range: e})
		if int(e.Start.Line) != n || e.End.Line != e.Start.Line {
			r.Fatalf("edit %+v of %q off line %d %q", e, it.Label, n, l)
		}
	}
	h, err := s.Hover(ctx, &protocol.HoverParams{TextDocumentPositionParams: tdp})
	if err != nil {
		r.Fatal(err)
	}
	if h != nil && h.Range != nil {
		in("hover", protocol.Location{URI: u, Range: *h.Range})
	}

	refs, err := s.References(ctx, &protocol.ReferenceParams{TextDocumentPositionParams: tdp, Context: protocol.ReferenceContext{IncludeDeclaration: true}})
	if err != nil {
		r.Fatal(err)
	}
	var name string // the name the references cover
	named := func(what, got string) {
		if name == "" {
			name = got
		}
		if got != name || strings.IndexFunc(got, func(c rune) bool { return c < 0x80 && !ql.IsNameChar(byte(c)) }) >= 0 || got == "" {
			r.Fatalf("%s covers %q, other references %q", what, got, name)
		}
	}
	// target returns the store decoded from the document of l and the
	// txtar line l starts on, which must be the whole line.
	target := func(what string, l protocol.Location) (*store.Store, int) {
		in(what, l)
		text := texts[l.URI]
		if !wholeLine(text, l.Range, s) {
			r.Fatalf("%s %+v isn't a whole line", what, l)
		}
		start, _ := offsetOf(text, l.Range.Start, s.utf8.Load())
		for _, st := range a.Set.Stores {
			if st.Source == path(l.URI) {
				return st, strings.Count(text[:start], "\n") + 1
			}
		}
		r.Fatalf("%s %+v in a document that doesn't decode", what, l)
		return nil, 0
	}
	var decls []string
	for _, loc := range refs {
		text, before := in("reference", loc)
		if !wholeLine(texts[loc.URI], loc.Range, s) {
			// A reference is the name of a constraint, which starts the
			// filter or follows white space.
			named("reference", text)
			if !strings.HasSuffix(before, "filter=") && !strings.HasSuffix(before, " ") && !strings.HasSuffix(before, "\t") {
				r.Fatalf("reference %+v to %q doesn't start a constraint: %q", loc, text, before)
			}
			continue
		}
		// A declaration covers the whole line that types the name in
		// store/types.
		st, n := target("declaration", loc)
		key, _, _ := strings.Cut(text, "=")
		named("declaration", strings.TrimPrefix(key, `\`))
		if e, _ := entryAt(texts[loc.URI], n); e != "store/types" || !slices.ContainsFunc(st.Types, func(ty store.Typing) bool { return ty.Loc.Line == n && ty.Name == name }) {
			r.Fatalf("declaration %+v of %q is no typing of it in store/types but in %q", loc, name, e)
		}
		decls = append(decls, fmt.Sprint(loc))
	}
	if name != "" && (off < 0 || !nameAt(texts[u], off, name)) {
		r.Fatalf("references of %q from byte %d of %q", name, off, texts[u])
	}
	// Every constraint of a filter that decoded is among the references.
	want := 0
	for _, st := range a.Set.Stores {
		for _, m := range st.Memos {
			for _, f := range m.Filters {
				for _, c := range f.Constraints {
					if c.Name == name {
						want++
					}
				}
			}
		}
	}
	if name != "" && len(refs)-len(decls) < want {
		r.Fatalf("%d references of %q, %d constraints in decoded filters", len(refs)-len(decls), name, want)
	}

	def, err := s.Definition(ctx, &protocol.DefinitionParams{TextDocumentPositionParams: tdp})
	if err != nil {
		r.Fatal(err)
	}
	var defs []protocol.Location
	if def != nil {
		defs = def.(protocol.LocationSlice)
	}
	if len(decls) > 0 {
		var got []string
		for _, l := range defs {
			got = append(got, fmt.Sprint(l))
		}
		if !slices.Equal(got, decls) {
			r.Fatalf("definitions %v of %q, declarations %v", got, name, decls)
		}
		return
	}
	// Each definition is a whole line of a store, of the kind the cursor
	// asks for; a memo reference that resolves goes to its memo, its alias
	// to its import, and a lookup to every memo that covers it.
	// Unchecked: that no definition is missing for an import or a value;
	// outside a set, which written value touching the cursor a value
	// documentation documents; whether a memo covers a lookup, since the
	// oracle reads and compiles with the Env.Read, Compile and Covers the
	// server uses (it checks the choice of memos); which store an alias
	// names, read with the Set.Target and Set.Resolve of the server; a
	// typing missing from definitions and declarations alike, which both
	// come from the typings of the server; and documents open at one path
	// twice, which aren't generated.
	if off < 0 {
		if len(defs) > 0 {
			r.Fatalf("definitions %v past the last line", defs)
		}
		return
	}
	// What the cursor is on, read from the text: the txtar line, the
	// entry it is in and the store of the document.
	doc := texts[u]
	n, line, cb := lineAt(doc, off)
	entry, marker := entryAt(doc, n)
	var self *store.Store
	for _, st := range a.Set.Stores {
		if st.Source == path(u) {
			self = st
		}
	}
	key, v, kv := strings.Cut(line, "=")
	_, pragmas := txtar.MemoOf(entry)
	pragmas = pragmas && strings.HasSuffix(entry, "/pragmas") && !marker && kv
	isRef := pragmas && (key == "before" || key == "after") && cb > len(key)
	i := strings.LastIndex(v, "/")
	alias, ref := "", v[i+1:]
	if i >= 0 {
		alias = v[:i]
	}
	onAlias := alias != "" && cb <= len(key)+1+len(alias)
	imports := entry == "store/imports" && !marker && kv
	got, valueDocs := map[string]bool{}, false // the store sources and lines definitions go to
	for _, l := range defs {
		st, tl := target("definition", l)
		got[fmt.Sprint(st.Source, tl)] = true
		switch {
		case isRef:
			// A memo reference goes to the import of its alias, from the
			// alias, and else to the first entry of its memo.
			if self == nil {
				r.Fatalf("definition %+v of %q in a document that doesn't decode", l, line)
			}
			if onAlias {
				im := slices.IndexFunc(self.Imports, func(im store.Import) bool { return im.Alias == alias })
				if st != self || im < 0 || self.Imports[im].Loc.Line != tl {
					r.Fatalf("definition %+v of alias %q in %q is no import of it", l, alias, line)
				}
				continue
			}
			want := a.Set.Target(self, store.Ref{Alias: alias, Slug: ref})
			if st != want || firstMarker(texts[l.URI], ref) != tl {
				r.Fatalf("definition %+v of %q in %q isn't the first entry of memo %s in %v", l, v, line, ref, want)
			}
		case imports:
			// An import goes to the properties of the store it names.
			if e, m := entryAt(texts[l.URI], tl); st.Name != v || e != "store/properties" || !m {
				r.Fatalf("definition %+v of import %q goes to %q of %q", l, v, e, st.Name)
			}
		default:
			if d := slices.IndexFunc(st.ValueDocs, func(d store.Documentation) bool { return d.Loc.Line == tl }); d >= 0 {
				// A value goes to the documentation of the name and value
				// under the cursor.
				doc := st.ValueDocs[d]
				if e, _ := entryAt(texts[l.URI], tl); e != "store/docs" || !nameBefore(line, cb, doc.Name) ||
					!slices.ContainsFunc(doc.Value.Items, func(it ql.Item) bool { return itemAt(line, cb, it) }) {
					r.Fatalf("definition %+v from byte %d of %q documents %s=%v", l, cb, line, doc.Name, doc.Value)
				}
				valueDocs = true
				continue
			}
			// A lookup goes to the first entries of the memos that cover
			// its notification.
			lk := slices.IndexFunc(ql.FindLookups([]byte(line)), func(lk ql.Lookup) bool { return lk.Kind == ql.Get && cb >= lk.Span.Start && cb < lk.Span.End })
			m := slices.IndexFunc(st.Memos, func(m *store.Memo) bool { return m.Loc.Line == tl })
			if lk < 0 || m < 0 || firstMarker(texts[l.URI], st.Memos[m].Slug) != tl {
				r.Fatalf("definition %+v from byte %d of %q is no typing, value documentation or memo of a lookup", l, cb, line)
			}
			env := a.Set.Env(s.svc.Env)
			note := env.Read([]byte(ql.FindLookups([]byte(line))[lk].Arg), a.Set.Static(), nil).Notification
			if !slices.ContainsFunc(st.Memos[m].Filters, func(f ql.Filter) bool { return env.Compile(f).Covers(note) }) {
				r.Fatalf("definition %+v of the lookup in %q goes to memo %s, which doesn't cover it", l, line, st.Memos[m].Slug)
			}
		}
	}
	// A memo reference that resolves, or the alias of an import, has its
	// definition.
	if isRef && self != nil {
		want := ""
		if e := a.Set.Resolve(self, store.Ref{Alias: alias, Slug: ref}); onAlias {
			for _, im := range self.Imports {
				if im.Alias == alias {
					want = fmt.Sprint(self.Source, im.Loc.Line)
				}
			}
		} else if e != nil {
			want = fmt.Sprint(e.Store.Source, e.Memo.Loc.Line)
		}
		if want != "" && !got[want] {
			r.Fatalf("%q resolves to %s, definitions %v", line, want, defs)
		}
	}
	lks := slices.DeleteFunc(ql.FindLookups([]byte(line)), func(lk ql.Lookup) bool { return lk.Kind != ql.Get || cb < lk.Span.Start || cb >= lk.Span.End })
	if isRef || imports || valueDocs || len(lks) == 0 {
		return
	}
	env := a.Set.Env(s.svc.Env)
	note := env.Read([]byte(lks[0].Arg), a.Set.Static(), nil).Notification
	for _, e := range a.Set.Memos {
		if slices.ContainsFunc(e.Memo.Filters, func(f ql.Filter) bool { return env.Compile(f).Covers(note) }) && !got[fmt.Sprint(e.Store.Source, e.Memo.Loc.Line)] {
			r.Fatalf("memo %s of %s covers the lookup in %q, definitions %v", e.Memo.Slug, e.Store.Source, line, defs)
		}
	}
}

// lineAt returns the 1-based txtar line that byte off of text is on, its
// text without a carriage return before the line feed, which a file
// without a final one is read with, and off in it.
func lineAt(text string, off int) (n int, line string, b int) {
	start := strings.LastIndexByte(text[:off], '\n') + 1
	if line = text[start:]; strings.IndexByte(line, '\n') >= 0 {
		line = line[:strings.IndexByte(line, '\n')]
	}
	return strings.Count(text[:off], "\n") + 1, strings.TrimSuffix(line, "\r"), off - start
}

// entryAt returns the name of the entry that txtar line n of text is in,
// and whether n is its marker line.
func entryAt(text string, n int) (name string, marker bool) {
	for _, e := range txtar.Split([]byte(text)).Entries {
		if e.Line <= n {
			name, marker = e.Name, e.Line == n
		}
	}
	return name, marker
}

// firstMarker returns the marker line of the first section of memo slug,
// of the entries a later one with the same name doesn't replace.
func firstMarker(text, slug string) int {
	es := txtar.Split([]byte(text)).Entries
	for i, e := range es {
		replaced := slices.ContainsFunc(es[i+1:], func(l txtar.Entry) bool { return l.Name == e.Name })
		if slices.Contains([]string{slug + "/pragmas", slug + "/annotations", slug + "/instructions"}, e.Name) && !replaced {
			return e.Line
		}
	}
	return 0
}

// nameBefore tells whether name is in line as a name, before byte b.
func nameBefore(line string, b int, name string) bool {
	for i := range min(b, len(line)-len(name)+1) {
		if line[i:i+len(name)] == name && bounded(line, i, i+len(name)) {
			return true
		}
	}
	return false
}

// itemAt tells whether the bytes of it are written in line at byte b,
// raw or escaped. In a set, from its { to right after its }, the first
// member b touches decides; on none of them, any member does.
func itemAt(line string, b int, it ql.Item) bool {
	is := func(w string) bool {
		var out []byte
		for i := 0; i < len(w); i++ {
			if w[i] == '\\' && i+1 < len(w) {
				i++
			}
			out = append(out, w[i])
		}
		return w == it.Bytes || string(out) == it.Bytes
	}
	open, shut := -1, -1 // the last { up to b and the } that closes it, past escaped ones
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\':
			i++
		case line[i] == '{' && i <= b:
			open, shut = i, -1
		case line[i] == '}' && open >= 0 && shut < 0:
			shut = i
		}
	}
	if open >= 0 && shut >= 0 && b <= shut+1 {
		var members [][2]int
		start := open + 1
		for i := start; i <= shut; i++ {
			switch {
			case line[i] == '\\' && i < shut:
				i++
			case line[i] == ',' || i == shut:
				members = append(members, [2]int{start, i})
				start = i + 1
			}
		}
		for _, m := range members {
			if m[0] <= b && b <= m[1] {
				return is(line[m[0]:m[1]])
			}
		}
		return slices.ContainsFunc(members, func(m [2]int) bool { return is(line[m[0]:m[1]]) })
	}
	for i := range min(b, len(line)) + 1 {
		for j := max(i, b); j <= len(line); j++ {
			if is(line[i:j]) {
				return true
			}
		}
	}
	return false
}

// bounded tells whether text[i:end] is a whole name: no name byte
// before or after it, but the colon that ends `memo:get:` or `memo:list:`
// and a line ending.
func bounded(text string, i, end int) bool {
	nameByte := func(c byte) bool { return c >= 0x80 || ql.IsNameChar(c) }
	before := i == 0 || !nameByte(text[i-1]) || strings.HasSuffix(text[:i], "`memo:get:") || strings.HasSuffix(text[:i], "`memo:list:")
	after := end == len(text) || !nameByte(text[end]) || strings.HasPrefix(text[end:], "\r\n") || text[end:] == "\r"
	return before && after
}

// span reads rg as a client of s reads it in text, and returns the bytes
// it covers. It fails when rg ends before it starts, or a position of it
// is past its line or inside a character.
func span(r *rapid.T, s *Server, what, text string, rg protocol.Range) (start, end int) {
	enc := s.utf8.Load()
	for _, p := range []protocol.Position{rg.Start, rg.End} {
		off, ok := offsetOf(text, p, enc)
		if !ok || off < len(text) && !utf8.RuneStart(text[off]) {
			r.Fatalf("%s: %+v of %+v isn't at a character of %q (utf8 %v)", what, p, rg, text, enc)
		}
		start, end = end, off
	}
	if start > end {
		r.Fatalf("%s: %+v ends before it starts", what, rg)
	}
	return start, end
}

// wholeLine tells whether rg covers one txtar line of text from its
// start to the end of its text.
func wholeLine(text string, rg protocol.Range, s *Server) bool {
	start, _ := offsetOf(text, rg.Start, s.utf8.Load())
	end, _ := offsetOf(text, rg.End, s.utf8.Load())
	lineEnd := strings.IndexByte(text[start:], '\n')
	if lineEnd < 0 {
		lineEnd = len(text) - start
	}
	return (start == 0 || text[start-1] == '\n') && end == start+len(strings.TrimSuffix(text[start:start+lineEnd], "\r"))
}

// nameAt tells whether name is in text as a whole name next to byte b:
// from the byte before it, which a key escapes, to its end or the last
// byte of the operator after it.
func nameAt(text string, b int, name string) bool {
	for i := range len(text) - len(name) + 1 {
		end := i + len(name)
		op := end
		for op < len(text) && ql.IsOpChar(text[op]) {
			op++
		}
		if text[i:end] == name && bounded(text, i, end) && i <= b+1 && b <= max(end, op-1) {
			return true
		}
	}
	return false
}

var reachFeatures = []string{"static value", "import of a drawn store", "typed name", "documented name or value", "lookup", "filter on a typed name"}

// reach tells which of reachFeatures the stores decoded from docs have.
func reach(r *rapid.T, docs []string) []bool {
	s, _ := open(r, docs)
	a, _ := s.analysis("")
	got := make([]bool, len(reachFeatures))
	typed := map[string]bool{}
	for _, st := range a.Set.Stores {
		for _, ty := range st.Types {
			typed[ty.Name] = true
		}
	}
	for _, st := range a.Set.Stores {
		got[0] = got[0] || len(st.Static) > 0
		for _, im := range st.Imports {
			got[1] = got[1] || slices.ContainsFunc(a.Set.Stores, func(o *store.Store) bool { return o != st && o.Name == im.Name })
		}
		got[2] = got[2] || len(st.Types) > 0
		got[3] = got[3] || len(st.NameDocs)+len(st.ValueDocs) > 0
		for _, l := range scan(string(a.Texts[st])) {
			got[4] = got[4] || l.kind == kFree && len(ql.FindLookups([]byte(l.text))) > 0
		}
		for _, m := range st.Memos {
			for _, f := range m.Filters {
				got[5] = got[5] || slices.ContainsFunc(f.Constraints, func(c ql.Constraint) bool { return typed[c.Name] })
			}
		}
	}
	return got
}

// How many drawn inputs reach each feature, and how many reach several or
// none, logged with -v and skipped without it. To measure:
// go test ./internal/lsp -run GeneratorReach -v -rapid.checks=20000
func TestGeneratorReach(t *testing.T) {
	if !testing.Verbose() {
		t.Skip("only logs; run with -v")
	}
	rows := append(slices.Clone(reachFeatures), "three or more", "all of them", "none")
	counts, n := make([]int, len(rows)), 0
	rapid.Check(t, func(r *rapid.T) {
		n++
		k := 0
		for i, ok := range reach(r, genStores.Draw(r, "docs")) {
			if ok {
				counts[i]++
				k++
			}
		}
		for i, ok := range []bool{k >= 3, k == len(reachFeatures), k == 0} {
			if ok {
				counts[len(reachFeatures)+i]++
			}
		}
	})
	for i, f := range rows {
		t.Logf("%-26s %5.1f%%", f, 100*float64(counts[i])/float64(n))
	}
}

func checkSymbols(r *rapid.T, syms []protocol.DocumentSymbol, parent protocol.Range) {
	in := func(p protocol.Position, rg protocol.Range) bool {
		return (p.Line > rg.Start.Line || p.Line == rg.Start.Line && p.Character >= rg.Start.Character) &&
			(p.Line < rg.End.Line || p.Line == rg.End.Line && p.Character <= rg.End.Character)
	}
	for _, s := range syms {
		if strings.TrimSpace(s.Name) == "" || !in(s.Range.Start, parent) || !in(s.Range.End, parent) ||
			!in(s.SelectionRange.Start, s.Range) || !in(s.SelectionRange.End, s.Range) {
			r.Fatalf("symbol %+v outside %+v", s, parent)
		}
		checkSymbols(r, s.Children, s.Range)
	}
}
