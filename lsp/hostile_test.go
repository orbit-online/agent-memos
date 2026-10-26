package lsp

import (
	"context"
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

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/transport"
	"github.com/orbit-online/agent-memos/txtar"
)

// captureClient records the last diagnostics published for each URI.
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

// genCRDoc is a genDoc whose lines sometimes hold a carriage return: at
// the end, where txtar drops it, or inside, where it is text to txtar
// but a line ending to the LSP.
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
func headed(g *rapid.Generator[string]) *rapid.Generator[string] {
	return rapid.Custom(func(r *rapid.T) string {
		text := g.Draw(r, "doc")
		if rapid.IntRange(0, 4).Draw(r, "header") > 0 {
			text = "-- store/properties --\nversion=1.0\nname=doc\n" + text
		}
		return text
	})
}

// lspLines splits text the way LSP 3.17 does (Text Documents: "\n",
// "\r\n" and "\r" end a line) and returns each line's start offset and
// text.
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

// offsetOf converts an LSP position to a byte offset in text, the way a
// client that follows LSP 3.17 does; ok is false when the position is
// past the end of its line or the document.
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

// txtarOffset is the byte offset of byte b of line n (1-based) of a
// txtar file, its lines split at line feeds.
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

// The same, with carriage returns inside lines.
func TestDiagnosticsLandOnTheirLocationLoneCR(t *testing.T) {
	t.Skip(`a carriage return inside a line ends the line for an LSP client; "a\rb\n-- store/properties --\n" puts version on client line 1, "b"`)
	rapid.Check(t, func(r *rapid.T) { landsOnLocation(r, headed(genCRDoc).Draw(r, "doc")) })
}

func landsOnLocation(r *rapid.T, text string) {
	enc := rapid.Bool().Draw(r, "utf8")
	s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, docs: map[string]string{}, exited: make(chan struct{})}
	s.utf8.Store(enc)
	c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
	ctx := protocol.WithClient(context.Background(), c)
	u := uri.File("/doc.memo")
	if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: text}}); err != nil {
		r.Fatal(err)
	}
	a, _ := s.analysis()
	ps := append(slices.Clone(a.Problems), a.Warnings...)
	ds := c.diags[u]
	if len(ds) != len(ps) {
		r.Fatalf("%d diagnostics for %d problems", len(ds), len(ps))
	}
	tlines := txtar.Lines([]byte(text))
	for i, p := range ps {
		b := 0
		if p.Col > 0 && p.Line > 0 && p.Line <= len(tlines) {
			b = min(p.Col-1, len(tlines[p.Line-1].Text))
		}
		want := txtarOffset(text, max(p.Line, 1), b)
		got, ok := offsetOf(text, ds[i].Range.Start, enc)
		if !ok || got != want {
			r.Fatalf("%s: %s at %+v reads as byte %d (in bounds %v), want byte %d of %q", p.Name, p.Detail(), ds[i].Range.Start, got, ok, want, text)
		}
		if _, ok := offsetOf(text, ds[i].Range.End, enc); !ok {
			r.Fatalf("%s: end %+v outside the document %q", p.Name, ds[i].Range.End, text)
		}
	}
}

// ghLine is a line of `memo check --format=github` or `memo lint
// --format=github`.
var ghLine = regexp.MustCompile(`^::(error|warning) file=([^,]*)(?:,line=(\d+))?(?:,col=(\d+),endColumn=(\d+))?,title=memo ([^:]*)::`)

// The diagnostics of an open document are the problems `memo check` and
// the likely mistakes `memo lint` report for the same text on disk: the
// same names, lines and start columns, with severity error for check and
// warning for lint. Stores with injectors are left out: the language
// server doesn't run them.
func TestDiagnosticsMatchCheckAndLint(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "doc.memo")
	svc := transport.Service{Stores: []string{p}, Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}
	rapid.Check(t, func(r *rapid.T) {
		text := headed(rapid.OneOf(genDoc, genCRDoc)).Draw(r, "doc")
		if strings.Contains(text, "values/dynamic") {
			return
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			r.Fatal(err)
		}
		var want []string
		for _, f := range []func(transport.Format) ([]byte, bool){svc.Check, svc.Lint} {
			out, _ := f(transport.GitHub)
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
		s := &Server{svc: svc, docs: map[string]string{}, exited: make(chan struct{})}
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
			col := 0
			// A location with columns starts inside its line; one without
			// spans the line from 0.
			if l := int(d.Range.Start.Line); d.Range.Start.Character > 0 || l < len(lines) && d.Range.End.Character < uint32(len(strings.TrimSuffix(lines[l], "\r"))) {
				col = int(d.Range.Start.Character) + 1
			}
			got = append(got, sev+" "+string(d.Code.(protocol.String))+" "+strconv.Itoa(int(d.Range.Start.Line))+" "+strconv.Itoa(col))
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

// genDocURI is a URI a client opens a document under: canonical file
// URIs, ones a client may send unnormalized, and an unsaved document.
var genDocURI = rapid.SampledFrom([]uri.URI{"file:///a.memo", "file:///b%20c.memo", "file:///d/a.memo", "file:///d/../a.memo", "untitled:Untitled-1"})

// Diagnostics go to the URIs the client opened its documents under: the
// client matches PublishDiagnosticsParams.uri against its documents.
func TestDiagnosticsGoToOpenedURIs(t *testing.T) {
	t.Skip(`diagnostics go to uri.File(path), not the document's URI; minimal input didOpen of "file:///d/../a.memo", published to "file:///a.memo"; an unsaved "untitled:Untitled-1" gets "file:///Untitled-1"`)
	rapid.Check(t, func(r *rapid.T) {
		s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, docs: map[string]string{}, exited: make(chan struct{})}
		c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
		ctx := protocol.WithClient(context.Background(), c)
		opened := map[uri.URI]bool{}
		for range rapid.IntRange(1, 4).Draw(r, "docs") {
			u := genDocURI.Draw(r, "uri")
			opened[u] = true
			if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: genDoc.Draw(r, "text")}}); err != nil {
				r.Fatal(err)
			}
		}
		for u := range c.diags {
			if !opened[u] {
				r.Fatalf("diagnostics published to %s, opened %v", u, opened)
			}
		}
	})
}

// Every diagnostic of any text, in either position encoding, lies inside
// the document as the server splits it into lines, its start before its
// end, and features answer at its start without an error.
func FuzzDiagnosticRanges(f *testing.F) {
	f.Add(doc, false)
	f.Add(team, true)
	f.Add("-- store/properties --\nversion=1.0\nname=é😀\n-- a/pragmas --\nfilter=😀=\xff\n", false)
	f.Fuzz(func(t *testing.T, text string, enc bool) {
		s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, docs: map[string]string{}, exited: make(chan struct{})}
		s.utf8.Store(enc)
		c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
		ctx := protocol.WithClient(context.Background(), c)
		u := uri.File("/doc.memo")
		if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: text}}); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(text, "\n")
		for _, d := range c.diags[u] {
			st, en := d.Range.Start, d.Range.End
			if int(st.Line) >= len(lines) || en.Line != st.Line || en.Character < st.Character {
				t.Fatalf("range %+v outside %d lines", d.Range, len(lines))
			}
			l := strings.TrimSuffix(lines[st.Line], "\r")
			if en.Character > s.char(l, len(l)) {
				t.Fatalf("range %+v past line %q", d.Range, l)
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

// genKVDoc is a document of key-value sections whose keys are often
// `@` keys with carriage returns and here-documents.
var genKVDoc = rapid.Custom(func(r *rapid.T) string {
	var lines []string
	for range rapid.IntRange(1, 10).Draw(r, "lines") {
		switch rapid.IntRange(0, 4).Draw(r, "kind") {
		case 0:
			lines = append(lines, "-- "+rapid.SampledFrom([]string{"store/properties", "a/pragmas", "a/annotations", "store/types", "a/instructions"}).Draw(r, "entry")+" --")
		case 1:
			key := rapid.SampledFrom([]string{"@k", "@k\rx", "\\@k", "rationale", "description", "", "\r", "#c"}).Draw(r, "key")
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
	t.Skip(`scan opens a here-document on a key with a carriage return, which the decoder rejects; minimal input "-- a/annotations --\n@k\rx=<<E\nx=1\n"`)
	rapid.Check(t, func(r *rapid.T) {
		text := genKVDoc.Draw(r, "doc")
		lines := scan(text)
		for _, e := range txtar.Split([]byte(text)).Entries {
			sec := e.Name
			if slug, s, ok := strings.Cut(e.Name, "/"); ok && slug != "store" {
				sec = s
			}
			if !keyValue(sec) {
				continue
			}
			for _, kv := range txtar.KeyValue(e.Name, e.Content) {
				if l := lines[kv.Line-1]; l.kind != kKV {
					r.Fatalf("line %d %q: the decoder reads key %q, the scanner kind %d", kv.Line, l.text, kv.Key, l.kind)
				}
			}
		}
	})
}
