// Package lsp is a language server for txtar memo stores.
package lsp

import (
	"cmp"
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
	"github.com/orbit-online/agent-memos/internal/store"
	"github.com/orbit-online/agent-memos/internal/transport"
)

type Server struct {
	protocol.UnimplementedServer
	svc   transport.Service
	setup func() transport.Setup // read anew for each analysis

	exited   chan struct{}
	exit     sync.Once
	shutdown atomic.Bool

	mu    sync.Mutex
	docs  map[uri.URI]string    // open documents by the URI the client opened them with
	order []uri.URI             // the URIs of docs, the one opened or changed last at the end
	utf8  atomic.Bool           // client positions count bytes
	cache map[uri.URI]*analysed // by the URI whose text stands for its path, "" for none

	watchable    atomic.Bool // the client watches files the server registers, by relative patterns
	watchMu      sync.Mutex
	watchAgain   bool // watch was called since the registering goroutine last read the watches
	watchRunning bool
	watched      []watch // tried last, by the registering goroutine
	registered   bool    // the client accepted them
}

// watch is a pattern of files in dir, relative to it.
type watch struct{ dir, pattern string }

// analysed is an analysis with the URI whose text it loaded for each path.
type analysed struct {
	transport.Analysis
	uris map[string]uri.URI
}

var (
	ErrNoShutdown = errors.New("Exit without shutdown")
	ErrInputEnded = errors.New("Input ended without shutdown")
)

// Serve returns at exit also while a read of in blocks.
func Serve(ctx context.Context, svc transport.Service, setup func() transport.Setup, in io.Reader, out io.WriteCloser) error {
	s := &Server{svc: svc, setup: setup, docs: map[uri.URI]string{}, exited: make(chan struct{})}
	// protocol.NewServer, except that only requests run concurrently: a
	// notification, such as a document's change, is handled before the
	// next message is read, so the requests after it see it.
	conn := jsonrpc2.NewConn(jsonrpc2.NewStream(struct {
		io.Reader
		io.WriteCloser
	}{in, out}), jsonrpc2.WithCodec(codec{}))
	ctx = protocol.WithClient(ctx, protocol.ClientDispatcher(conn))
	h := protocol.ServerHandler(s, jsonrpc2.MethodNotFoundHandler)
	handle := protocol.CancelHandler(func(ctx context.Context, req *jsonrpc2.Request) (any, error) {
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
	})
	conn.Go(ctx, func(ctx context.Context, req *jsonrpc2.Request) (any, error) {
		// shutdown too is handled before the next message is read, as an
		// exit may follow it without waiting for its response. It skips
		// CancelHandler: the context that adds to a call outlives the
		// request, which jsonrpc2 reuses once a call returns unreleased.
		if req.Method() == protocol.MethodShutdown {
			return h(ctx, req)
		}
		return handle(ctx, req)
	})
	select {
	case <-conn.Done():
	case <-s.exited:
	}
	if s.shutdown.Load() {
		return nil
	}
	select {
	case <-s.exited:
		return ErrNoShutdown
	default:
		// conn.Err is nil at the end of the input.
		return cmp.Or(conn.Err(), ErrInputEnded)
	}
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

func logError(ctx context.Context, method string, err error) {
	if strings.HasPrefix(method, "$/") && errors.Is(err, jsonrpc2.ErrMethodNotFound) {
		return
	}
	msg := method + ": " + err.Error()
	if c := client(ctx); c == nil || c.LogMessage(ctx, &protocol.LogMessageParams{Type: protocol.MessageTypeError, Message: msg}) != nil {
		fmt.Fprintln(os.Stderr, "memo lsp: "+msg)
	}
}

func client(ctx context.Context) protocol.Client {
	c, _ := protocol.ClientFromContext(ctx)
	return c
}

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

// uriOf picks the document of source to point at from u. For its own path
// that is u: a loaded its text, or one equal to it.
func (a *analysed) uriOf(docs map[uri.URI]string, u uri.URI, source string) uri.URI {
	if _, ok := docs[u]; ok && source == path(u) {
		return u
	}
	return cmp.Or(a.uris[source], uri.File(source))
}

func (s *Server) Initialize(_ context.Context, p *protocol.InitializeParams) (*protocol.InitializeResult, error) {
	if g := p.Capabilities.General; g != nil && slices.Contains(g.PositionEncodings, protocol.PositionEncodingKindUTF8) {
		s.utf8.Store(true)
	}
	if w := p.Capabilities.Workspace; w != nil && w.DidChangeWatchedFiles != nil {
		d := w.DidChangeWatchedFiles
		s.watchable.Store(d.DynamicRegistration != nil && *d.DynamicRegistration && d.RelativePatternSupport != nil && *d.RelativePatternSupport)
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
		ServerInfo: protocol.ServerInfo{Name: "memo", Version: protocol.NewOptional(s.svc.Version)},
	}, nil
}

func (s *Server) Initialized(ctx context.Context, _ *protocol.InitializedParams) error {
	s.watch(ctx)
	return nil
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
	s.watch(ctx) // a directory that was missing may exist now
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
	s.watch(ctx)
	err := client(ctx).PublishDiagnostics(ctx, &protocol.PublishDiagnosticsParams{URI: p.TextDocument.URI, Diagnostics: []protocol.Diagnostic{}})
	if err != nil {
		return err
	}
	return s.publish(ctx)
}

// DidChangeWatchedFiles analyses anew, as a change of the files on disk
// can change the problems of an open document.
func (s *Server) DidChangeWatchedFiles(ctx context.Context, _ *protocol.DidChangeWatchedFilesParams) error {
	s.mu.Lock()
	s.cache = nil
	s.mu.Unlock()
	if err := s.publish(ctx); err != nil {
		return err
	}
	s.watch(ctx) // the config may load other stores now
	return nil
}

// watch registers the watches anew when they changed. It returns at once:
// the read loop has to go on to read the answers of the client. One
// goroutine registers at a time, and runs once more for the calls made
// while it ran.
func (s *Server) watch(ctx context.Context) {
	if !s.watchable.Load() {
		return
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	s.watchAgain = true
	if s.watchRunning {
		return
	}
	s.watchRunning = true
	// jsonrpc2 reuses the context of a notification once it is handled.
	ctx = protocol.WithClient(context.Background(), client(ctx))
	go func() {
		for {
			s.watchMu.Lock()
			again := s.watchAgain
			s.watchAgain, s.watchRunning = false, again
			s.watchMu.Unlock()
			if !again {
				return
			}
			if err := s.rewatch(ctx); err != nil {
				logError(ctx, protocol.MethodClientRegisterCapability, err)
			}
		}
	}()
}

// rewatch registers the watches when they differ from those it tried last,
// so a client that refuses them is asked again only for others.
func (s *Server) rewatch(ctx context.Context) error {
	ws := s.watches()
	if slices.Equal(ws, s.watched) {
		return nil
	}
	s.watched = ws
	// Unregistration precedes registration, so one ID serves all.
	c, reg := client(ctx), protocol.Unregistration{ID: "watch", Method: protocol.MethodWorkspaceDidChangeWatchedFiles}
	if s.registered {
		s.registered = false
		if err := c.UnregisterCapability(ctx, &protocol.UnregistrationParams{Unregisterations: []protocol.Unregistration{reg}}); err != nil {
			return err
		}
	}
	if len(ws) == 0 {
		return nil
	}
	watchers := make([]protocol.FileSystemWatcher, len(ws))
	for i, w := range ws {
		watchers[i].GlobPattern = &protocol.RelativePattern{BaseURI: protocol.URI(uri.File(w.dir)), Pattern: protocol.Pattern(w.pattern)}
	}
	opts, err := protocol.Marshal(protocol.DidChangeWatchedFilesRegistrationOptions{Watchers: watchers})
	if err != nil {
		return err
	}
	err = c.RegisterCapability(ctx, &protocol.RegistrationParams{Registrations: []protocol.Registration{{ID: reg.ID, Method: reg.Method, RegisterOptions: opts}}})
	s.registered = err == nil
	return err
}

// globLiteral matches the characters that some glob of a client gives a
// meaning by any character: LSP globs have no escape, Neovim rejects a
// `]` outside a range, and Neovim and Zed read `\` as one.
var globLiteral = strings.NewReplacer("*", "?", "[", "?", "]", "?", "{", "?", "}", "?", `\`, "?")

// watches cover the files whose change can change an analysis: the
// config file and the stores it loads. Open documents outside them don't
// need one, as their text comes from the client. A directory that doesn't
// exist gets none, as Neovim reports it to its user as an error, until
// the watches are read again: at an open or close of a document or a
// reported change.
func (s *Server) watches() []watch {
	var ws []watch
	add := func(p, pattern string) {
		p, err := filepath.Abs(p)
		if fi, serr := os.Stat(filepath.Dir(p)); err == nil && serr == nil && fi.IsDir() {
			// Zed turns a pattern without a wildcard into one that never matches.
			if w := (watch{filepath.Dir(p), cmp.Or(pattern, "*"+globLiteral.Replace(filepath.Base(p)))}); !slices.Contains(ws, w) {
				ws = append(ws, w)
			}
		}
	}
	if s.svc.Config != "" {
		add(s.svc.Config, "")
	}
	for _, st := range s.setup().Stores {
		switch {
		case strings.HasPrefix(st, transport.Embed):
		case filepath.Ext(st) == ".memo":
			add(st, "*.memo") // also a new store that a glob of the config matches
		default:
			add(st, "")
		}
	}
	return ws
}

func (s *Server) set(u uri.URI, text *string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.order = slices.DeleteFunc(s.order, func(d uri.URI) bool { return d == u })
	if text == nil {
		delete(s.docs, u)
	} else {
		s.docs[u] = *text
		s.order = append(s.order, u)
	}
	s.cache = nil
}

// analysis is the analysis in which the text of u stands for its path.
// For every other path, and for that of u when u is closed, the URI
// opened or changed last is loaded. URIs whose texts agree share one.
func (s *Server) analysis(u uri.URI) (*analysed, map[uri.URI]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	uris := map[string]uri.URI{}
	for _, d := range s.order {
		uris[path(d)] = d
	}
	key := uri.URI("")
	if text, ok := s.docs[u]; ok && s.docs[uris[path(u)]] != text {
		key = u
		uris[path(u)] = u
	}
	if s.cache[key] == nil {
		overlay := map[string][]byte{}
		for p, d := range uris {
			overlay[p] = []byte(s.docs[d])
		}
		svc := s.svc
		svc.Setup = s.setup()
		if s.cache == nil {
			s.cache = map[uri.URI]*analysed{}
		}
		s.cache[key] = &analysed{svc.Analyze(overlay), uris}
	}
	return s.cache[key], maps.Clone(s.docs)
}

// publish covers every open document, since a change to one store can
// change the problems of another (imports, duplicate names, cycles).
func (s *Server) publish(ctx context.Context) error {
	_, docs := s.analysis("")
	for u := range docs {
		a, docs := s.analysis(u)
		p, m := path(u), s.positions(docs[u])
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

func (m positions) rangeOf(l store.Loc) protocol.Range {
	line := max(l.Line-1, 0)
	ls, le := m.line(line)
	start, end := 0, le-ls
	if l.Col > 0 {
		start, end = l.Col-1, max(l.EndCol-1, l.Col)
		// An empty location covers a byte; a client position is never
		// inside a character.
		for ls+end < le && !utf8.RuneStart(m.text[ls+end]) {
			end++
		}
	}
	return protocol.Range{Start: m.pos(line, start), End: m.pos(line, end)}
}
