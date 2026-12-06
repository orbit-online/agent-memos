package lsp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/transport"
)

const navTeam = `-- store/properties --
version=1.0
name=team.memo
-- store/types --
topic=string
-- store/docs --
topic           # What the work is about
topic={go,rust} # Languages
-- style/pragmas --
filter=topic=go
-- style/instructions --
Use gofmt.
`

const navDoc = `-- store/properties --
version=1.0
name=doc.memo
-- store/imports --
import=team.memo
-- store/types --
topic=string
-- store/docs --
topic=go # Go
-- errors/pragmas --
filter=topic=go
after=team/style
before=more
-- errors/instructions --
See ` + "`memo:get:topic=go`" + `.
-- more/pragmas --
filter=topic=*
-- more/instructions --
More.
-- store/values/static --
topic=go
`

func navServer(t *testing.T) (s *Server, u uri.URI, where func([]protocol.Location) string) {
	dir := t.TempDir()
	teamPath := filepath.Join(dir, "team.memo")
	if err := os.WriteFile(teamPath, []byte(navTeam), 0o644); err != nil {
		t.Fatal(err)
	}
	s = &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, setup: stores(teamPath), docs: map[uri.URI]string{}, exited: make(chan struct{})}
	u = uri.File(filepath.Join(dir, "doc.memo"))
	text := navDoc
	s.set(u, &text)
	return s, u, func(ls []protocol.Location) string {
		var out []string
		for _, l := range ls {
			r := l.Range
			out = append(out, fmt.Sprintf("%s:%d:%d-%d:%d", filepath.Base(l.URI.FsPath()), r.Start.Line, r.Start.Character, r.End.Line, r.End.Character))
		}
		return strings.Join(out, " ")
	}
}

func tdp(u uri.URI, line, char uint32) protocol.TextDocumentPositionParams {
	return protocol.TextDocumentPositionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Position: protocol.Position{Line: line, Character: char}}
}

func TestDefinition(t *testing.T) {
	s, u, where := navServer(t)
	types := "doc.memo:6:0-6:12 team.memo:4:0-4:12"
	docs := "doc.memo:8:0-8:13 team.memo:7:0-7:27"
	for _, c := range []struct {
		what       string
		line, char uint32
		want       string
	}{
		{"a filter's attribute name", 10, 8, types},
		{"a filter's value", 10, 14, docs},
		{"a value past its end", 10, 15, docs},
		{"an import", 4, 10, "team.memo:0:0-0:22"},
		{"a reference's alias", 11, 7, "doc.memo:4:0-4:16"},
		{"a reference's slug", 11, 12, "team.memo:8:0-8:19"},
		{"an unqualified reference", 12, 8, "doc.memo:15:0-15:18"},
		{"a lookup", 14, 6, "team.memo:8:0-8:19 doc.memo:9:0-9:20 doc.memo:15:0-15:18"},
		{"a lookup's attribute name", 14, 16, types},
		{"a lookup's value", 14, 21, docs},
		{"a static value's name", 20, 2, types},
		{"a static value", 20, 7, docs},
		{"a documented name", 8, 1, types},
		{"a documented value", 8, 7, docs},
		{"a type", 6, 2, types},
		{"documentation prose", 8, 11, ""},
		{"a pragma's key", 10, 3, ""},
	} {
		res, err := s.Definition(context.Background(), &protocol.DefinitionParams{TextDocumentPositionParams: tdp(u, c.line, c.char)})
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if res != nil {
			got = where(res.(protocol.LocationSlice))
		}
		if got != c.want {
			t.Errorf("%s (%d:%d): %q, want %q", c.what, c.line, c.char, got, c.want)
		}
	}
}

func TestDefinitionOfPathOpenTwice(t *testing.T) {
	s, u, _ := navServer(t)
	dir := filepath.Dir(u.FsPath())
	// Sorts before u, so u holds the text that is analysed.
	other := uri.URI(string(uri.File(dir)) + "/../" + filepath.Base(dir) + "/doc.memo")
	text := "\n\n\n\n\n" + navDoc
	s.set(other, &text)
	res, err := s.Definition(context.Background(), &protocol.DefinitionParams{TextDocumentPositionParams: tdp(u, 10, 8)})
	if err != nil {
		t.Fatal(err)
	}
	l := res.(protocol.LocationSlice)[0]
	if l.URI != u || l.Range.Start.Line != 6 {
		t.Errorf("definition at %s:%d, want %s:6", l.URI, l.Range.Start.Line, u)
	}
}

// A request answers from one analysis: a document opened while it runs
// (here while its first analysis loads) would make a second lookup load
// another one.
func TestOneAnalysisPerRequest(t *testing.T) {
	s, u, _ := navServer(t)
	dir := filepath.Dir(u.FsPath())
	other := uri.URI(string(uri.File(dir)) + "/../" + filepath.Base(dir) + "/doc.memo")
	load, calls := s.setup, 0
	s.setup = func() transport.Setup {
		if calls++; calls == 1 {
			s.docs[other], s.order = "\n"+navDoc, append(s.order, other) // s.mu is held
		}
		return load()
	}
	ctx, pos := context.Background(), tdp(u, 10, 8)
	doc := protocol.TextDocumentIdentifier{URI: u}
	for name, req := range map[string]func() error{
		"completion": func() error {
			_, err := s.Completion(ctx, &protocol.CompletionParams{TextDocumentPositionParams: pos})
			return err
		},
		"hover": func() error {
			_, err := s.Hover(ctx, &protocol.HoverParams{TextDocumentPositionParams: pos})
			return err
		},
		"definition": func() error {
			_, err := s.Definition(ctx, &protocol.DefinitionParams{TextDocumentPositionParams: pos})
			return err
		},
		"references": func() error {
			_, err := s.References(ctx, &protocol.ReferenceParams{TextDocumentPositionParams: pos, Context: protocol.ReferenceContext{IncludeDeclaration: true}})
			return err
		},
		"code actions": func() error { _, err := s.CodeAction(ctx, &protocol.CodeActionParams{TextDocument: doc}); return err },
		"symbols": func() error {
			_, err := s.DocumentSymbol(ctx, &protocol.DocumentSymbolParams{TextDocument: doc})
			return err
		},
		"tokens": func() error {
			_, err := s.SemanticTokensFull(ctx, &protocol.SemanticTokensParams{TextDocument: doc})
			return err
		},
	} {
		s.set(other, nil)
		calls = 0
		if err := req(); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Errorf("%s: %d analyses, want 1", name, calls)
		}
	}
}

// Each URI of a path open twice is answered from its own text: other has
// four more lines before the store types, one more type (lang) and its
// own doc of topic=go.
func TestPathOpenTwiceWithOwnTexts(t *testing.T) {
	s, u, where := navServer(t)
	dir := filepath.Dir(u.FsPath())
	other := uri.URI(string(uri.File(dir)) + "/../" + filepath.Base(dir) + "/doc.memo")
	text := "\n\n\n\n" + strings.NewReplacer("-- store/types --\n", "-- store/types --\nlang=string\n", "# Go\n", "# Golang\n").Replace(navDoc)
	cl := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
	ctx := protocol.WithClient(context.Background(), cl)
	if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: other, Text: text}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		u             uri.URI
		docs, filter  uint32 // lines of topic=go's doc and of the filter on topic
		types, golang string
		lang          bool // completion offers the type only the text of other has
	}{
		{u, 8, 10, "doc.memo:6:0-6:12 team.memo:4:0-4:12", "`topic=go`: Go", false},
		{other, 13, 15, "doc.memo:11:0-11:12 team.memo:4:0-4:12", "`topic=go`: Golang", true},
	} {
		var redoc []uint32
		for _, d := range cl.diags[c.u] {
			if d.Code == protocol.String("redocumented") {
				redoc = append(redoc, d.Range.Start.Line)
			}
		}
		if fmt.Sprint(redoc) != fmt.Sprint([]uint32{c.docs}) {
			t.Errorf("%s: redocumented on lines %v, want %d", c.u, redoc, c.docs)
		}
		h, err := s.Hover(ctx, &protocol.HoverParams{TextDocumentPositionParams: tdp(c.u, c.filter, 14)})
		if err != nil || h == nil || h.Contents.(*protocol.MarkupContent).Value != c.golang {
			t.Errorf("%s: hover %+v %v, want %q", c.u, h, err, c.golang)
		}
		res, err := s.Completion(ctx, &protocol.CompletionParams{TextDocumentPositionParams: tdp(c.u, c.docs, 0)})
		if err != nil {
			t.Fatal(err)
		}
		lang := slices.ContainsFunc(res.(*protocol.CompletionList).Items, func(it protocol.CompletionItem) bool { return it.Label == "lang" })
		if lang != c.lang {
			t.Errorf("%s: completion offers lang %t, want %t", c.u, lang, c.lang)
		}
		def, err := s.Definition(ctx, &protocol.DefinitionParams{TextDocumentPositionParams: tdp(c.u, c.filter, 8)})
		if err != nil {
			t.Fatal(err)
		}
		ls := def.(protocol.LocationSlice)
		if got := where(ls); got != c.types || len(ls) == 0 || ls[0].URI != c.u {
			t.Errorf("%s: definition %q in %v, want %q in it", c.u, got, ls, c.types)
		}
	}
}

// A store that imports a path open under two URIs sees the text of the
// URI opened or changed last: other has no memo more and three more
// lines before its store.
func TestPathOpenTwiceSeenByImporter(t *testing.T) {
	s, u, where := navServer(t)
	dir := filepath.Dir(u.FsPath())
	other := uri.URI(string(uri.File(dir)) + "/../" + filepath.Base(dir) + "/doc.memo")
	user := uri.File(filepath.Join(dir, "user.memo"))
	cl := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
	ctx := protocol.WithClient(context.Background(), cl)
	open := func(u uri.URI, text string) {
		if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: text}}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string, wantDef string, wantURI uri.URI, wantRef bool) {
		t.Helper()
		ref := slices.ContainsFunc(cl.diags[user], func(d protocol.Diagnostic) bool { return d.Range.Start.Line == 7 })
		if ref != wantRef {
			t.Errorf("%s: problem with after=doc/more %t, want %t: %v", when, ref, wantRef, cl.diags[user])
		}
		def, err := s.Definition(ctx, &protocol.DefinitionParams{TextDocumentPositionParams: tdp(user, 4, 10)})
		if err != nil {
			t.Fatal(err)
		}
		ls, _ := def.(protocol.LocationSlice)
		if got := where(ls); got != wantDef || len(ls) == 0 || ls[0].URI != wantURI {
			t.Errorf("%s: definition of the import %q in %v, want %q in %s", when, got, ls, wantDef, wantURI)
		}
	}
	most := "\n\n\n" + strings.ReplaceAll(navDoc, "more", "most")
	change := func(u uri.URI, text string) {
		if err := s.DidChange(ctx, &protocol.DidChangeTextDocumentParams{TextDocument: protocol.VersionedTextDocumentIdentifier{TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: u}}, ContentChanges: []protocol.TextDocumentContentChangeEvent{&protocol.TextDocumentContentChangeWholeDocument{Text: text}}}); err != nil {
			t.Fatal(err)
		}
	}
	open(other, most)
	open(user, "-- store/properties --\nversion=1.0\nname=user.memo\n-- store/imports --\nimport=doc.memo\n-- a/pragmas --\nfilter=topic=go\nafter=doc/more\n-- a/instructions --\nA.\n")
	check("other opened last", "doc.memo:3:0-3:22", other, true)
	change(u, navDoc)
	check("u changed last", "doc.memo:0:0-0:22", u, false)
	third := uri.URI(string(uri.File(dir)) + "/./doc.memo")
	open(third, "\n"+navDoc)
	change(other, most)
	check("other changed last", "doc.memo:3:0-3:22", other, true)
	if err := s.DidClose(ctx, &protocol.DidCloseTextDocumentParams{TextDocument: protocol.TextDocumentIdentifier{URI: other}}); err != nil {
		t.Fatal(err)
	}
	check("other closed", "doc.memo:1:0-1:22", third, false)
}

func TestNoDefinitionInEmbeddedStores(t *testing.T) {
	u := uri.File("/doc.memo")
	s := newServer(u, "-- store/properties --\nversion=1.0\nname=doc\n-- a/pragmas --\nfilter=date>=2026-01-01\n")
	s.setup = stores(transport.Embed + "base")
	res, err := s.Definition(context.Background(), &protocol.DefinitionParams{TextDocumentPositionParams: tdp(u, 4, 8)})
	if err != nil || res != nil {
		t.Errorf("definition %v %v, want none", res, err)
	}
}

func TestReferences(t *testing.T) {
	s, u, where := navServer(t)
	refs := func(line, char uint32, decl bool) string {
		res, err := s.References(context.Background(), &protocol.ReferenceParams{TextDocumentPositionParams: tdp(u, line, char), Context: protocol.ReferenceContext{IncludeDeclaration: decl}})
		if err != nil {
			t.Fatal(err)
		}
		return where(res)
	}
	filters := "team.memo:9:7-9:12 doc.memo:10:7-10:12 doc.memo:16:7-16:12"
	for _, c := range []struct {
		what       string
		line, char uint32
		decl       bool
		want       string
	}{
		{"a filter's attribute name", 10, 8, false, filters},
		{"a type", 6, 2, false, filters},
		{"a lookup's attribute name", 14, 16, false, filters},
		{"with the declarations", 8, 1, true, "doc.memo:6:0-6:12 team.memo:4:0-4:12 " + filters},
		{"a value", 10, 14, false, ""},
	} {
		if got := refs(c.line, c.char, c.decl); got != c.want {
			t.Errorf("%s (%d:%d): %q, want %q", c.what, c.line, c.char, got, c.want)
		}
	}
}

// A pragma line without a key refers to nothing, and the filters after
// it are still found.
func TestReferencesPastLineWithoutKey(t *testing.T) {
	u := uri.File("/doc.memo")
	s := newServer(u, "-- store/properties --\nversion=1.0\nname=doc\n-- a/pragmas --\n=\nfilter=a=a\nfilter=a=a\n-- a/instructions --\na")
	res, err := s.References(context.Background(), &protocol.ReferenceParams{TextDocumentPositionParams: tdp(u, 5, 7)})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range res {
		got = append(got, fmt.Sprintf("%d:%d-%d:%d", l.Range.Start.Line, l.Range.Start.Character, l.Range.End.Line, l.Range.End.Character))
	}
	if want := "5:7-5:8 6:7-6:8"; strings.Join(got, " ") != want {
		t.Errorf("references %q, want %q", got, want)
	}
}

// Hover shows the merged documentation (spec/memo.md, Merging stores 5):
// doc.memo, the last claimant, documents topic=go but not topic itself,
// so topic keeps team.memo's documentation. Line 8 redocuments topic=go,
// so its hover ends with that problem's docs.
func TestHoverDocumentation(t *testing.T) {
	s, u, _ := navServer(t)
	redoc := "\n\n**`redocumented`**\n\n" + problemDocs["redocumented"]
	for _, c := range []struct {
		what       string
		line, char uint32
		want       string
	}{
		{"a filter's attribute name", 10, 8, "`topic`: string\n\nWhat the work is about"},
		{"a documented name", 8, 1, "`topic`: string\n\nWhat the work is about" + redoc},
		{"a type", 6, 2, "`topic`: string\n\nWhat the work is about"},
		{"a lookup's attribute name", 14, 16, "`topic`: string\n\nWhat the work is about"},
		{"a filter's value", 10, 14, "`topic=go`: Go"},
		{"a documented value", 8, 7, "`topic=go`: Go" + redoc},
		{"a static value", 20, 7, "`topic=go`: Go"},
		{"a lookup's value", 14, 21, "`topic=go`: Go"},
		{"an undocumented value", 16, 13, ""},
		{"documentation prose", 8, 11, redoc[2:]},
	} {
		h, err := s.Hover(context.Background(), &protocol.HoverParams{TextDocumentPositionParams: tdp(u, c.line, c.char)})
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if h != nil {
			got = h.Contents.(*protocol.MarkupContent).Value
		}
		if got != c.want {
			t.Errorf("%s (%d:%d): %q, want %q", c.what, c.line, c.char, got, c.want)
		}
	}
	h, err := s.Hover(context.Background(), &protocol.HoverParams{TextDocumentPositionParams: tdp(u, 14, 6)})
	if err != nil || h == nil || !strings.Contains(h.Contents.(*protocol.MarkupContent).Value, "Use gofmt.") {
		t.Errorf("hover on the lookup: %+v %v, want its answer", h, err)
	}
}

// Hover on a section marker, a key the encoding defines and a problem
// shows the first paragraph of its docs, generated from docs/ and spec/.
func TestHoverGeneratedDocs(t *testing.T) {
	s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, setup: stores(), docs: map[uri.URI]string{}, exited: make(chan struct{})}
	u := uri.File(filepath.Join(t.TempDir(), "doc.memo"))
	text := "-- store/properties --\nversion=1.0\nname=doc.memo\n-- store/imports --\nimport=nope.memo\n-- store/bin/x --\nexit 0\n-- a/pragmas --\nfilter=topic=go\n-- a/instructions --\nA.\n"
	s.set(u, &text)
	for _, c := range []struct {
		what       string
		line, char uint32
		want       string
	}{
		{"a store section", 0, 5, "**`store/properties`**\n\n" + sectionDocs["store/properties"]},
		{"a script", 5, 5, "**`store/bin/NAME`**\n\n" + sectionDocs["store/bin/NAME"]},
		{"a memo section", 7, 5, "**`pragmas`**\n\n" + sectionDocs["pragmas"]},
		{"a key", 1, 2, "**`version`** in `store/properties`\n\n" + keyDocs[[2]string{"store/properties", "version"}]},
		{"a pragma", 8, 3, "**`filter`** in `pragmas`\n\n" + keyDocs[[2]string{"pragmas", "filter"}]},
		{"a problem", 4, 9, "**`import`**\n\n" + problemDocs["import"]},
		{"a value", 1, 9, ""},
	} {
		h, err := s.Hover(context.Background(), &protocol.HoverParams{TextDocumentPositionParams: tdp(u, c.line, c.char)})
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if h != nil {
			got = h.Contents.(*protocol.MarkupContent).Value
		}
		if got != c.want {
			t.Errorf("%s (%d:%d): %q, want %q", c.what, c.line, c.char, got, c.want)
		}
	}
	bi, _ := debug.ReadBuildInfo()
	if d := sectionDocs["store/properties"]; !strings.HasPrefix(d, "[Key-value](https://"+bi.Main.Path+"/blob/main/spec/encodings/txtar.md#key-value): the version") {
		t.Errorf("store/properties: %q, want its first paragraph with absolute links", d)
	}
	if d := problemDocs["import"]; !strings.HasPrefix(d, "An import of a name no store has") {
		t.Errorf("import: %q, want the rule of the problem", d)
	}
	for section, keys := range sectionKeys {
		if _, ok := sectionDocs[section]; !ok {
			t.Errorf("no docs for section %s", section)
		}
		for _, k := range keys {
			if _, ok := keyDocs[[2]string{section, k}]; !ok {
				t.Errorf("no docs for key %s of %s", k, section)
			}
		}
	}
}
