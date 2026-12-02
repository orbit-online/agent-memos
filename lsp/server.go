// Package lsp is a language server for txtar memo stores: diagnostics
// from the problems and likely mistakes, semantic tokens, completion,
// hover, go-to-definition, references, code actions and an outline.
package lsp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unicode/utf8"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/transport"
)

// Server serves one client.
type Server struct {
	protocol.UnimplementedServer
	svc transport.Service

	exited   chan struct{}
	exit     sync.Once
	shutdown atomic.Bool

	mu    sync.Mutex
	docs  map[uri.URI]string // open documents by the URI the client opened them with
	utf8  atomic.Bool        // positions count bytes, not UTF-16 units
	cache *transport.Analysis
}

// ErrNoShutdown is Serve's error when the client exits without asking
// the server to shut down first.
var ErrNoShutdown = errors.New("Exit without shutdown")

// Serve runs a language server over rwc until the client exits or the
// connection ends. A blocked read of rwc doesn't hold it up.
func Serve(ctx context.Context, svc transport.Service, rwc io.ReadWriteCloser) error {
	s := &Server{svc: svc, docs: map[uri.URI]string{}, exited: make(chan struct{})}
	// protocol.NewServer, except that only requests run concurrently: a
	// notification, such as a document's change, is handled before the
	// next message is read, so the requests after it see it.
	conn := jsonrpc2.NewConn(jsonrpc2.NewStream(rwc), jsonrpc2.WithCodec(codec{}))
	ctx = protocol.WithClient(ctx, protocol.ClientDispatcher(conn))
	h := protocol.ServerHandler(s, jsonrpc2.MethodNotFoundHandler)
	conn.Go(ctx, protocol.CancelHandler(func(ctx context.Context, req *jsonrpc2.Request) (any, error) {
		if req.IsCall() {
			jsonrpc2.Async(ctx)
			return h(ctx, req)
		}
		// jsonrpc2 ends the connection on a notification's error; a bad
		// notification is only logged (LSP 3.17 lets a server ignore a
		// `$/` one, and JSON-RPC answers none).
		if _, err := h(ctx, req); err != nil {
			logError(ctx, req.Method(), err)
		}
		return nil, nil
	}))
	select {
	case <-conn.Done():
	case <-s.exited:
	}
	if !s.shutdown.Load() {
		return ErrNoShutdown
	}
	return nil
}

// codec is protocol's codec, which NewServer doesn't export: LSP's
// union types need protocol.Marshal and protocol.Unmarshal.
type codec struct{}

func (codec) Marshal(v any) ([]byte, error) {
	switch m := v.(type) {
	case jsonrpc2.RawMessage:
		if m == nil {
			return []byte("null"), nil
		}
		return m, nil
	case *jsonrpc2.RawMessage:
		if m == nil || *m == nil {
			return []byte("null"), nil
		}
		return *m, nil
	}
	return protocol.Marshal(v)
}

func (codec) Unmarshal(data []byte, v any) error {
	if p, ok := v.(*jsonrpc2.RawMessage); ok {
		*p = append(jsonrpc2.RawMessage(nil), data...)
		return nil
	}
	return protocol.Unmarshal(data, v)
}

// logError reports a notification's error to the client with
// window/logMessage, or to stderr when that fails. An unknown `$/`
// notification is ignored.
func logError(ctx context.Context, method string, err error) {
	if strings.HasPrefix(method, "$/") && errors.Is(err, jsonrpc2.ErrMethodNotFound) {
		return
	}
	msg := method + ": " + err.Error()
	if c := client(ctx); c == nil || c.LogMessage(ctx, &protocol.LogMessageParams{Type: protocol.MessageTypeError, Message: msg}) != nil {
		fmt.Fprintln(os.Stderr, "memo lsp: "+msg)
	}
}

// client is the client of the connection a handler's ctx belongs to.
func client(ctx context.Context) protocol.Client {
	c, _ := protocol.ClientFromContext(ctx)
	return c
}

// path is the store path of a document: its file's path, or the URI
// itself when it names no file, such as an unsaved `untitled:` one.
func path(u uri.URI) string {
	if len(u) < 5 || !strings.EqualFold(string(u[:5]), "file:") {
		return string(u)
	}
	p := filepath.Clean(u.FsPath())
	// Clients write a Windows drive letter in lower case, Go and
	// configs mostly in upper case.
	if v := filepath.VolumeName(p); len(v) == 2 && v[1] == ':' {
		p = strings.ToUpper(v) + p[2:]
	}
	return p
}

// uriOf is the URI a store's source is open under, or its file's URI.
func uriOf(docs map[uri.URI]string, source string) uri.URI {
	for _, u := range slices.Sorted(maps.Keys(docs)) {
		if path(u) == source {
			return u
		}
	}
	return uri.File(source)
}

func (s *Server) Initialize(_ context.Context, p *protocol.InitializeParams) (*protocol.InitializeResult, error) {
	if g := p.Capabilities.General; g != nil && slices.Contains(g.PositionEncodings, protocol.PositionEncodingKindUTF8) {
		s.utf8.Store(true)
	}
	enc := protocol.PositionEncodingKindUTF16
	if s.utf8.Load() {
		enc = protocol.PositionEncodingKindUTF8
	}
	return &protocol.InitializeResult{
		Capabilities: protocol.ServerCapabilities{
			PositionEncoding: enc,
			TextDocumentSync: protocol.TextDocumentSyncKindFull,
			CompletionProvider: &protocol.CompletionOptions{
				TriggerCharacters: []string{"=", " ", "-", "{", ","},
			},
			HoverProvider:          protocol.Boolean(true),
			DefinitionProvider:     protocol.Boolean(true),
			DocumentSymbolProvider: protocol.Boolean(true),
			ReferencesProvider:     protocol.Boolean(true),
			CodeActionProvider:     &protocol.CodeActionOptions{CodeActionKinds: []protocol.CodeActionKind{protocol.CodeActionKindQuickFix}},
			SemanticTokensProvider: &protocol.SemanticTokensOptions{
				Legend: protocol.SemanticTokensLegend{TokenTypes: tokenTypes, TokenModifiers: []string{}},
				Full:   protocol.Boolean(true),
			},
		},
		ServerInfo: protocol.ServerInfo{Name: "memo"},
	}, nil
}

func (s *Server) Shutdown(context.Context) error {
	s.shutdown.Store(true)
	return nil
}

func (s *Server) Exit(context.Context) error {
	s.exit.Do(func() { close(s.exited) })
	return nil
}

func (s *Server) DidOpen(ctx context.Context, p *protocol.DidOpenTextDocumentParams) error {
	s.set(p.TextDocument.URI, &p.TextDocument.Text)
	return s.publish(ctx)
}

func (s *Server) DidChange(ctx context.Context, p *protocol.DidChangeTextDocumentParams) error {
	for _, c := range p.ContentChanges {
		if w, ok := c.(*protocol.TextDocumentContentChangeWholeDocument); ok {
			s.set(p.TextDocument.URI, &w.Text)
		}
	}
	return s.publish(ctx)
}

func (s *Server) DidClose(ctx context.Context, p *protocol.DidCloseTextDocumentParams) error {
	s.set(p.TextDocument.URI, nil)
	err := client(ctx).PublishDiagnostics(ctx, &protocol.PublishDiagnosticsParams{URI: p.TextDocument.URI, Diagnostics: []protocol.Diagnostic{}})
	if err != nil {
		return err
	}
	return s.publish(ctx)
}

func (s *Server) set(u uri.URI, text *string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if text == nil {
		delete(s.docs, u)
	} else {
		s.docs[u] = *text
	}
	s.cache = nil
}

// analysis loads the stores with the open documents in place of their
// files, and caches the result until a document changes. Of two
// documents with one path, the later URI in byte order is loaded.
func (s *Server) analysis() (*transport.Analysis, map[uri.URI]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		overlay := map[string][]byte{}
		for _, u := range slices.Sorted(maps.Keys(s.docs)) {
			overlay[path(u)] = []byte(s.docs[u])
		}
		a := s.svc.Analyze(overlay)
		s.cache = &a
	}
	return s.cache, maps.Clone(s.docs)
}

// publish sends every open document its diagnostics, to the URI it was
// opened with: a change to one store can change another's (imports,
// duplicate names, cycles).
func (s *Server) publish(ctx context.Context) error {
	a, docs := s.analysis()
	for u, text := range docs {
		p, m := path(u), s.positions(text)
		ds := []protocol.Diagnostic{}
		add := func(ps []store.Problem, sev protocol.DiagnosticSeverity) {
			for _, pr := range ps {
				if pr.Source != p {
					continue
				}
				ds = append(ds, protocol.Diagnostic{
					Range:    m.rangeOf(pr.Loc),
					Severity: sev,
					Code:     protocol.String(pr.Name),
					Source:   protocol.NewOptional("memo"),
					Message:  protocol.String(pr.Msg),
				})
			}
		}
		add(a.Problems, protocol.DiagnosticSeverityError)
		add(a.Warnings, protocol.DiagnosticSeverityWarning)
		if err := client(ctx).PublishDiagnostics(ctx, &protocol.PublishDiagnosticsParams{URI: u, Diagnostics: ds}); err != nil {
			return err
		}
	}
	return nil
}

// positions maps between the txtar lines of a document, which end at a
// line feed with one carriage return before it dropped (txtar.md,
// Layout), and the client's lines, which a lone carriage return ends too
// (LSP 3.17, Text Documents). The scanner reads txtar lines; only
// positions sent to or taken from the client go through it.
type positions struct {
	s             *Server
	text          string
	lines, client parse.Lines
}

func (s *Server) positions(text string) positions {
	return positions{s, text, parse.NewLines(text, false), parse.NewLines(text, true)}
}

// line returns where txtar line n (0-based) starts and its text ends;
// an n past the document is its last line.
func (m positions) line(n int) (start, end int) { return m.lines.Line(min(n, m.lines.Len()-1) + 1) }

// segment returns the client line that byte b of txtar line n is on, and
// where in the txtar line that client line starts and ends. A b past the
// line is at its end, an n past the document at the end of its last line.
func (m positions) segment(n, b int) (line, start, end, at int) {
	ls, le := m.line(n)
	if n >= m.lines.Len() {
		b = le - ls
	}
	at = min(max(b, 0), le-ls)
	line, _ = m.client.Pos(ls + at)
	cs, ce := m.client.Line(line)
	return line - 1, cs - ls, ce - ls, at
}

// pos is the client position of byte b of txtar line n (0-based).
func (m positions) pos(n, b int) protocol.Position {
	line, start, end, at := m.segment(n, b)
	ls, _ := m.line(n)
	return protocol.Position{Line: uint32(line), Character: m.s.char(m.text[ls+start:ls+end], at-start)}
}

// byteAt is the txtar line and byte of a client position; ok is false
// past the document's last line.
func (m positions) byteAt(p protocol.Position) (n, b int, ok bool) {
	if int(p.Line) >= m.client.Len() {
		return 0, 0, false
	}
	cs, ce := m.client.Line(int(p.Line) + 1)
	n, _ = m.lines.Pos(cs)
	ls, le := m.line(n - 1)
	if cs > le {
		return 0, 0, false // after a carriage return that ends the document
	}
	return n - 1, cs - ls + m.s.byteOf(m.text[cs:ce], p.Character), true
}

// char converts a byte offset in a line to the client's position unit.
func (s *Server) char(line string, b int) uint32 {
	b = min(max(b, 0), len(line))
	if s.utf8.Load() {
		return uint32(b)
	}
	n := 0
	for _, r := range line[:b] {
		n += utf16.RuneLen(r)
	}
	return uint32(n)
}

// byteOf converts a position in the client's unit back to a byte offset.
func (s *Server) byteOf(line string, c uint32) int {
	if s.utf8.Load() {
		return min(int(c), len(line))
	}
	n := 0
	for i, r := range line {
		if uint32(n) >= c {
			return i
		}
		if r == utf8.RuneError {
			n++
		} else {
			n += utf16.RuneLen(r)
		}
	}
	return len(line)
}

// rangeOf converts a store location: Col 0 is the whole line.
func (m positions) rangeOf(l store.Loc) protocol.Range {
	line := max(l.Line-1, 0)
	ls, le := m.line(line)
	start, end := 0, le-ls
	if l.Col > 0 {
		start, end = l.Col-1, max(l.EndCol-1, l.Col)
	}
	return protocol.Range{Start: m.pos(line, start), End: m.pos(line, end)}
}
