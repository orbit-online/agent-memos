package lsp

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/gen"
	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/transport"
	"github.com/orbit-online/agent-memos/internal/txtar"
)

type captureClient struct {
	protocol.UnimplementedClient
	mu    sync.Mutex
	diags map[uri.URI][]protocol.Diagnostic
}

func (c *captureClient) PublishDiagnostics(_ context.Context, p *protocol.PublishDiagnosticsParams) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.diags[p.URI] = p.Diagnostics
	return nil
}

var genCRDoc = rapid.Custom(func(r *rapid.T) string {
	lines := rapid.SliceOfN(genDocLine, 0, 12).Draw(r, "lines")
	for i := range lines {
		switch rapid.IntRange(0, 5).Draw(r, "cr") {
		case 0:
			lines[i] += "\r"
		case 1:
			b := rapid.IntRange(0, len(lines[i])).Draw(r, "at")
			for b < len(lines[i]) && !utf8.RuneStart(lines[i][b]) {
				b++
			}
			lines[i] = lines[i][:b] + "\r" + lines[i][b:]
		}
	}
	return strings.Join(lines, "\n")
})

// headed puts a valid store/properties section before most documents,
// so problems come from the rest of them.
func headed(g *rapid.Generator[string]) *rapid.Generator[string] { return headedAs(gen.StoreName, g) }

// headedAs is headed with a store name drawn from name.
func headedAs(name, g *rapid.Generator[string]) *rapid.Generator[string] {
	return rapid.Custom(func(r *rapid.T) string {
		text := g.Draw(r, "doc")
		if rapid.IntRange(0, 4).Draw(r, "header") > 0 {
			text = "-- store/properties --\nversion=1.0\nname=" + name.Draw(r, "name") + "\n" + text
		}
		return text
	})
}

// lspLines splits lines as LSP 3.17 does (Text Documents).
func lspLines(text string) (starts []int, lines []string) {
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			starts, lines = append(starts, start), append(lines, text[start:i])
			start = i + 1
		case '\r':
			starts, lines = append(starts, start), append(lines, text[start:i])
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	return append(starts, start), append(lines, text[start:])
}

func offsetOf(text string, pos protocol.Position, utf8Units bool) (int, bool) {
	starts, lines := lspLines(text)
	if int(pos.Line) >= len(lines) {
		return 0, false
	}
	l := lines[pos.Line]
	if utf8Units {
		return starts[pos.Line] + int(pos.Character), int(pos.Character) <= len(l)
	}
	n := 0
	for i, r := range l {
		if uint32(n) == pos.Character {
			return starts[pos.Line] + i, true
		}
		n += utf16.RuneLen(r)
	}
	return starts[pos.Line] + len(l), uint32(n) == pos.Character
}

// n counts from 1.
func txtarOffset(text string, n, b int) int {
	off := 0
	for range n - 1 {
		i := strings.IndexByte(text[off:], '\n')
		if i < 0 {
			return len(text)
		}
		off += i + 1
	}
	return off + b
}

// Every diagnostic, read the way an LSP client reads positions (line
// endings \n, \r\n and \r, UTF-8 or UTF-16 units as negotiated), starts
// at the byte its problem's location names.
func TestDiagnosticsLandOnTheirLocation(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		// Carriage returns only in line endings, and at the very end.
		landsOnLocation(r, headed(rapid.OneOf(genDoc, genCRDoc.Filter(func(d string) bool {
			return !strings.Contains(strings.TrimSuffix(strings.ReplaceAll(d, "\r\n", ""), "\r"), "\r")
		}))).Draw(r, "doc"))
	})
}

func TestDiagnosticsLandOnTheirLocationLoneCR(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) { landsOnLocation(r, headed(genCRDoc).Draw(r, "doc")) })
}

func landsOnLocation(r *rapid.T, text string) {
	enc := rapid.Bool().Draw(r, "utf8")
	s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, setup: stores(), docs: map[uri.URI]string{}, exited: make(chan struct{})}
	s.utf8.Store(enc)
	c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
	ctx := protocol.WithClient(context.Background(), c)
	u := uri.File("/doc.memo")
	if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: text}}); err != nil {
		r.Fatal(err)
	}
	a, _ := s.analysis(u)
	ps := append(slices.Clone(a.Problems), a.Warnings...)
	ds := c.diags[u]
	if len(ds) != len(ps) {
		r.Fatalf("%d diagnostics for %d problems", len(ds), len(ps))
	}
	tlines := txtar.Lines([]byte(text))
	for i, p := range ps {
		// A location without columns covers its line, one past the
		// document the last line.
		b, e := 0, 0
		if n := min(max(p.Line, 1), len(tlines)); n > 0 {
			e = len(tlines[n-1].Text)
		}
		end := e
		if p.Col > 0 && p.Line > 0 && p.Line <= len(tlines) {
			b = min(p.Col-1, e)
			e = min(max(p.EndCol-1, b), e)
		}
		want := txtarOffset(text, max(p.Line, 1), b)
		got, ok := offsetOf(text, ds[i].Range.Start, enc)
		if !ok || got != want {
			r.Fatalf("%s: %s at %+v reads as byte %d (in bounds %v), want byte %d of %q", p.Name, p.Detail(), ds[i].Range.Start, got, ok, want, text)
		}
		// An empty location covers the character at its start, if any, and
		// a location that ends inside a character covers all of it: a
		// client position is never inside one.
		wantEnd := txtarOffset(text, max(p.Line, 1), e)
		if e == b && b < end {
			_, n := utf8.DecodeRuneInString(text[want:])
			wantEnd += n
		}
		for wantEnd < len(text) && !utf8.RuneStart(text[wantEnd]) {
			wantEnd++
		}
		gotEnd, ok := offsetOf(text, ds[i].Range.End, enc)
		if !ok || gotEnd != wantEnd || gotEnd < len(text) && !utf8.RuneStart(text[gotEnd]) {
			r.Fatalf("%s: %s ends at %+v, which reads as byte %d (in bounds %v), want byte %d of %q", p.Name, p.Detail(), ds[i].Range.End, gotEnd, ok, wantEnd, text)
		}
	}
}

var ghLine = regexp.MustCompile(`^::(error|warning) file=([^,]*)(?:,line=(\d+))?(?:,col=(\d+),endColumn=(\d+))?,title=memo ([^:]*)::`)

// The diagnostics of an open document are the problems `memo check` and
// the likely mistakes `memo lint` report for the same text on disk: the
// same names, lines and start columns, with severity error for check and
// warning for lint. Stores with injectors are left out: the language
// server doesn't run them.
func TestDiagnosticsMatchCheckAndLint(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "doc.memo")
	svc := transport.Service{Setup: transport.Setup{Stores: []string{p}}, Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}
	rapid.Check(t, func(r *rapid.T) {
		text := headed(rapid.OneOf(genDoc, genCRDoc)).Draw(r, "doc")
		if strings.Contains(text, "values/dynamic") {
			return
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			r.Fatal(err)
		}
		var want []string
		for _, level := range []string{"error", "warning"} {
			ps, _ := svc.Findings(t.Context(), level == "warning", "")
			out := transport.GitHub.Lines(level, ps)
			for _, l := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
				m := ghLine.FindStringSubmatch(l)
				if l == "" || m == nil && strings.HasPrefix(l, "::") {
					continue
				}
				if m == nil {
					r.Fatalf("unparsed report line %q", l)
				}
				if m[2] != ghProp(p) {
					continue
				}
				line, _ := strconv.Atoi(m[3])
				col, _ := strconv.Atoi(m[4])
				want = append(want, m[1]+" "+m[6]+" "+strconv.Itoa(max(line-1, 0))+" "+strconv.Itoa(col))
			}
		}
		s := &Server{svc: svc, setup: stores(p), docs: map[uri.URI]string{}, exited: make(chan struct{})}
		s.utf8.Store(true)
		c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
		ctx := protocol.WithClient(context.Background(), c)
		u := uri.File(p)
		// The file on disk is replaced by the open document: open a
		// different text first, then change it to this one.
		if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: "x"}}); err != nil {
			r.Fatal(err)
		}
		if err := s.DidChange(ctx, &protocol.DidChangeTextDocumentParams{
			TextDocument:   protocol.VersionedTextDocumentIdentifier{TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: u}},
			ContentChanges: []protocol.TextDocumentContentChangeEvent{&protocol.TextDocumentContentChangeWholeDocument{Text: text}},
		}); err != nil {
			r.Fatal(err)
		}
		lines := strings.Split(text, "\n")
		var got []string
		for _, d := range c.diags[u] {
			sev := "error"
			if d.Severity == protocol.DiagnosticSeverityWarning {
				sev = "warning"
			}
			// The report's lines are txtar lines: read the range as the
			// client does and find its bytes there.
			start, _ := offsetOf(text, d.Range.Start, true)
			end, _ := offsetOf(text, d.Range.End, true)
			line := strings.Count(text[:start], "\n")
			ls := strings.LastIndexByte(text[:start], '\n') + 1
			col := 0
			// A location with columns starts inside its line; one without
			// spans the line from 0.
			if start > ls || end < ls+len(strings.TrimSuffix(lines[line], "\r")) {
				col = start - ls + 1
			}
			got = append(got, sev+" "+string(d.Code.(protocol.String))+" "+strconv.Itoa(line)+" "+strconv.Itoa(col))
		}
		// Column 1 and the whole line read alike from a range.
		norm := func(xs []string) []string {
			out := slices.Clone(xs)
			for i, x := range out {
				out[i] = strings.TrimSuffix(x, " 1")
				out[i] = strings.TrimSuffix(out[i], " 0")
			}
			slices.Sort(out)
			return out
		}
		if !slices.Equal(norm(got), norm(want)) {
			r.Fatalf("diagnostics\n%q\ncheck and lint\n%q\nfor %q", norm(got), norm(want), text)
		}
	})
}

func ghProp(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}

var genDocURI = rapid.SampledFrom([]uri.URI{"file:///a.memo", "file:///b%20c.memo", "file:///d/a.memo", "file:///d/../a.memo", "untitled:Untitled-1"})

func TestDiagnosticsGoToOpenedURIs(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, setup: stores(), docs: map[uri.URI]string{}, exited: make(chan struct{})}
		c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
		ctx := protocol.WithClient(context.Background(), c)
		opened := map[uri.URI]bool{}
		for range rapid.IntRange(1, 4).Draw(r, "docs") {
			u := genDocURI.Draw(r, "uri")
			opened[u] = true
			if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: headed(genDoc).Draw(r, "text")}}); err != nil {
				r.Fatal(err)
			}
		}
		for u := range c.diags {
			if !opened[u] {
				r.Fatalf("diagnostics published to %s, opened %v", u, opened)
			}
		}
		for u := range opened {
			if _, ok := c.diags[u]; !ok {
				r.Fatalf("no diagnostics published to %s", u)
			}
		}
	})
}

// Every diagnostic of any text, in either position encoding, lies inside
// the document as a client splits it into lines (a lone carriage return
// ends one), its start before its end, and features answer at its start
// without an error.
func FuzzDiagnosticRanges(f *testing.F) {
	f.Add(doc, false)
	f.Add(team, true)
	f.Add("-- store/properties --\nversion=1.0\nname=é😀\n-- a/pragmas --\nfilter=😀=\xff\n", false)
	f.Add("a\rb\n-- store/properties --\nversion=9\rname=x\n-- a/pragmas --\nfilter=a\r=b\n", false)
	f.Fuzz(func(t *testing.T, text string, enc bool) {
		s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, setup: stores(), docs: map[uri.URI]string{}, exited: make(chan struct{})}
		s.utf8.Store(enc)
		c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
		ctx := protocol.WithClient(context.Background(), c)
		u := uri.File("/doc.memo")
		if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: text}}); err != nil {
			t.Fatal(err)
		}
		_, lines := lspLines(text)
		for _, d := range c.diags[u] {
			st, en := d.Range.Start, d.Range.End
			if int(en.Line) >= len(lines) || en.Line < st.Line || en.Line == st.Line && en.Character < st.Character {
				t.Fatalf("range %+v outside %d lines", d.Range, len(lines))
			}
			for _, p := range []protocol.Position{st, en} {
				if l := lines[p.Line]; p.Character > s.char(l, len(l)) {
					t.Fatalf("range %+v past line %q", d.Range, l)
				}
			}
			tdp := protocol.TextDocumentPositionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Position: st}
			if _, err := s.Hover(ctx, &protocol.HoverParams{TextDocumentPositionParams: tdp}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Completion(ctx, &protocol.CompletionParams{TextDocumentPositionParams: tdp}); err != nil {
				t.Fatal(err)
			}
		}
	})
}

var genKVDoc = rapid.Custom(func(r *rapid.T) string {
	var lines []string
	for range rapid.IntRange(1, 10).Draw(r, "lines") {
		switch rapid.IntRange(0, 4).Draw(r, "kind") {
		case 0:
			lines = append(lines, "-- "+rapid.SampledFrom([]string{"store/properties", "a/pragmas", "a/annotations", "store/types", "a/instructions"}).Draw(r, "entry")+" --")
		case 1:
			key := rapid.SampledFrom([]string{"@k", "@k\rx", "\\@k", "rationale", "provenance", "description", "", "\r", "#c"}).Draw(r, "key")
			lines = append(lines, key+"=<<"+rapid.SampledFrom([]string{"E", "E\r", "E F"}).Draw(r, "word"))
		case 2:
			lines = append(lines, rapid.SampledFrom([]string{"E", "x=1", "filter=a=b", ""}).Draw(r, "line"))
		default:
			lines = append(lines, genDocLine.Draw(r, "line"))
		}
	}
	return strings.Join(lines, "\n")
})

// scan classifies lines the way the decoder reads them: every line the
// decoder reads as a key-value line, here-document openers included, is
// a key-value line to the scanner, not part of a here-document.
func TestScanAgreesWithDecoder(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		text := genKVDoc.Draw(r, "doc")
		lines := scan(text)
		for _, e := range txtar.Split([]byte(text)).Entries {
			if txtar.SectionOf(e.Name) != txtar.KeyValueSection {
				continue
			}
			for _, kv := range txtar.KeyValue(e) {
				if l := lines[kv.Line-1]; l.kind != kKV {
					r.Fatalf("line %d %q: the decoder reads key %q, the scanner kind %d", kv.Line, l.text, kv.Key, l.kind)
				}
			}
		}
	})
}

// Semantic tokens, read the way a client reads positions in either
// encoding, cover the bytes the scanner's tokens cover but the carriage
// returns that end a client line inside them, each token on one client
// line and between characters.
func TestSemanticTokensLoneCR(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		text := headed(genCRDoc).Draw(r, "doc")
		s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, setup: stores(), docs: map[uri.URI]string{}, exited: make(chan struct{})}
		enc := rapid.Bool().Draw(r, "utf8")
		s.utf8.Store(enc)
		u := uri.File("/doc.memo")
		s.set(u, &text)
		res, err := s.SemanticTokensFull(context.Background(), &protocol.SemanticTokensParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}})
		if err != nil {
			r.Fatal(err)
		}
		want := map[int]bool{}
		for _, tk := range tokens(text) {
			for b := tk.start; b < tk.end; b++ {
				if off := txtarOffset(text, tk.line+1, b); text[off] != '\r' {
					want[off] = true
				}
			}
		}
		_, lines := lspLines(text)
		got := map[int]bool{}
		line, char := uint32(0), uint32(0)
		for i := 0; i+4 < len(res.Data)+1; i += 5 {
			if res.Data[i] > 0 {
				char = 0
			}
			line, char = line+res.Data[i], char+res.Data[i+1]
			start, ok := offsetOf(text, protocol.Position{Line: line, Character: char}, enc)
			end, ok2 := offsetOf(text, protocol.Position{Line: line, Character: char + res.Data[i+2]}, enc)
			if !ok || !ok2 || start < len(text) && !utf8.RuneStart(text[start]) || end < len(text) && !utf8.RuneStart(text[end]) {
				r.Fatalf("token %v at %d:%d past or inside a character of client line %q", res.Data[i:i+5], line, char, lines[min(int(line), len(lines)-1)])
			}
			for b := start; b < end; b++ {
				got[b] = true
			}
		}
		if !maps.Equal(got, want) {
			r.Fatalf("tokens cover %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
		}
	})
}

// Completion edits stay on the client line of the cursor, also after a
// carriage return that ends one inside a txtar line.
func TestCompletionLoneCR(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		text := headed(genCRDoc).Draw(r, "doc")
		s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, setup: stores(), docs: map[uri.URI]string{}, exited: make(chan struct{})}
		s.utf8.Store(rapid.Bool().Draw(r, "utf8"))
		u := uri.File("/doc.memo")
		s.set(u, &text)
		_, lines := lspLines(text)
		n := rapid.IntRange(0, len(lines)-1).Draw(r, "line")
		l := lines[n]
		b := rapid.IntRange(0, len(l)).Draw(r, "byte")
		for b > 0 && b < len(l) && !utf8.RuneStart(l[b]) {
			b-- // a client's cursor is never inside a character
		}
		pos := protocol.Position{Line: uint32(n), Character: s.char(l, b)}
		res, err := s.Completion(context.Background(), &protocol.CompletionParams{TextDocumentPositionParams: protocol.TextDocumentPositionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Position: pos}})
		if err != nil {
			r.Fatal(err)
		}
		for _, it := range res.(*protocol.CompletionList).Items {
			e := it.TextEdit.(*protocol.TextEdit).Range
			if e.Start.Line != pos.Line || e.End.Line != pos.Line || e.Start.Character > pos.Character || e.End.Character < pos.Character || e.End.Character > s.char(l, len(l)) {
				r.Fatalf("edit %+v for %q at %+v, client line %q", e, it.Label, pos, l)
			}
		}
	})
}
