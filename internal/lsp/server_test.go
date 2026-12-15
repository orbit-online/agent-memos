package lsp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/store"
	"github.com/orbit-online/agent-memos/internal/transport"
)

type testClient struct {
	protocol.UnimplementedClient
	mu    sync.Mutex
	diags map[uri.URI][]protocol.Diagnostic
	got   chan struct{}
}

func (c *testClient) PublishDiagnostics(_ context.Context, p *protocol.PublishDiagnosticsParams) error {
	c.mu.Lock()
	c.diags[p.URI] = p.Diagnostics
	c.mu.Unlock()
	select {
	case c.got <- struct{}{}:
	default:
	}
	return nil
}

const team = `-- store/properties --
version=1.0
name=team.memo
-- store/types --
topic=string
who=string
-- store/docs --
topic    # What the work is about
topic=go # Go, the language
-- style/pragmas --
filter=topic=go
-- style/instructions --
Use gofmt.
-- store/values/static --
who=me
-- store/bin/x --
echo ` + "`memo:get:topic=go`" + `
`

// The document under edit: a broken filter (line 8), a reference to the
// team store, a lookup, a value to document.
const doc = `-- store/properties --
version=1.0
name=doc.memo
-- store/imports --
import=team.memo
-- errors/pragmas --
filter=topic=go
filter=topic<>x
after=team/style
-- errors/instructions --
Wrap errors. See ` + "`memo:get:topic=go`" + `.
-- store/docs --
who=
`

func setup(t *testing.T) (protocol.Server, *testClient, uri.URI, string) {
	dir := t.TempDir()
	teamPath := filepath.Join(dir, "team.memo")
	docPath := filepath.Join(dir, "doc.memo")
	if err := os.WriteFile(teamPath, []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}
	a, b := net.Pipe()
	ctx := context.Background()
	go Serve(ctx, svc, stores(teamPath), a, a)
	c := &testClient{diags: map[uri.URI][]protocol.Diagnostic{}, got: make(chan struct{}, 1)}
	_, conn, server := protocol.NewClient(ctx, c, jsonrpc2.NewStream(b))
	t.Cleanup(func() { conn.Close() })
	if _, err := server.Initialize(ctx, &protocol.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	u := uri.File(docPath)
	if err := server.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: doc}}); err != nil {
		t.Fatal(err)
	}
	return server, c, u, teamPath
}

func stores(paths ...string) func() transport.Setup {
	return func() transport.Setup { return transport.Setup{Stores: paths} }
}

// An empty location at a character that takes several bytes covers the
// whole character in either position encoding.
func TestEmptyLocationCoversItsCharacter(t *testing.T) {
	for _, c := range []struct {
		utf8 bool
		end  uint32
	}{{false, 2}, {true, 4}} {
		s := &Server{}
		s.utf8.Store(c.utf8)
		got := s.positions("😀").rangeOf(store.Loc{Line: 1, Col: 1, EndCol: 1})
		if want := (protocol.Range{End: protocol.Position{Character: c.end}}); got != want {
			t.Errorf("utf8=%v: %+v, want %+v", c.utf8, got, want)
		}
	}
}

// serverInfo.version is the version the server is given.
func TestVersion(t *testing.T) {
	s := &Server{svc: transport.Service{Version: "v1.2.3"}}
	res, err := s.Initialize(context.Background(), &protocol.InitializeParams{})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := res.ServerInfo.Version.Get(); got != "v1.2.3" {
		t.Errorf("serverInfo.version %q, want v1.2.3", got)
	}
}

func TestDiagnostics(t *testing.T) {
	_, c, u, _ := setup(t)
	deadline := time.After(5 * time.Second)
	for {
		c.mu.Lock()
		ds, ok := c.diags[u]
		c.mu.Unlock()
		if ok {
			var got []string
			for _, d := range ds {
				got = append(got, string(d.Code.(protocol.String)))
				if d.Code == protocol.String("pragmas") {
					if d.Range.Start.Line != 7 || d.Range.Start.Character != 12 || d.Range.End.Character != 14 {
						t.Errorf("pragmas range %+v, want line 7, characters 12 to 14", d.Range)
					}
				}
			}
			if !strings.Contains(strings.Join(got, " "), "pragmas") {
				t.Errorf("diagnostics %v, want a pragmas problem", got)
			}
			return
		}
		select {
		case <-c.got:
		case <-deadline:
			t.Fatal("no diagnostics")
		}
	}
}

func TestFeatures(t *testing.T) {
	server, _, u, teamPath := setup(t)
	ctx := context.Background()
	tdp := func(line, char uint32) protocol.TextDocumentPositionParams {
		return protocol.TextDocumentPositionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Position: protocol.Position{Line: line, Character: char}}
	}
	labels := func(line, char uint32) []string {
		res, err := server.Completion(ctx, &protocol.CompletionParams{TextDocumentPositionParams: tdp(line, char)})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range res.(*protocol.CompletionList).Items {
			out = append(out, it.Label)
		}
		return out
	}
	// filter=topic=| completes topic's values.
	if got := labels(6, 13); !strings.Contains(strings.Join(got, " "), "go") {
		t.Errorf("values %v, want go", got)
	}
	// filter=| completes attribute names.
	if got := labels(6, 7); !strings.Contains(strings.Join(got, " "), "topic") {
		t.Errorf("names %v, want topic", got)
	}
	// A name only a static value has is completed too, and so is its value.
	if got := labels(6, 7); !strings.Contains(strings.Join(got, " "), "who") {
		t.Errorf("names %v, want who", got)
	}
	if got := labels(12, 4); !strings.Contains(strings.Join(got, " "), "me") {
		t.Errorf("values %v, want me", got)
	}
	// after=| completes references into the imported store.
	if got := labels(8, 6); !strings.Contains(strings.Join(got, " "), "team/style") {
		t.Errorf("refs %v, want team/style", got)
	}
	hover := func(line, char uint32) string {
		h, err := server.Hover(ctx, &protocol.HoverParams{TextDocumentPositionParams: tdp(line, char)})
		if err != nil || h == nil {
			t.Fatalf("hover %d:%d: %v %v", line, char, h, err)
		}
		return h.Contents.(*protocol.MarkupContent).Value
	}
	if got := hover(6, 8); !strings.Contains(got, "`topic`: string") || !strings.Contains(got, "What the work is about") {
		t.Errorf("hover on topic: %q", got)
	}
	if got := hover(6, 14); !strings.Contains(got, "Go, the language") {
		t.Errorf("hover on go: %q", got)
	}
	if got := hover(8, 8); !strings.Contains(got, "Use gofmt.") {
		t.Errorf("hover on team/style: %q", got)
	}
	if got := hover(10, 22); !strings.Contains(got, "SCOPE: topic=go") || !strings.Contains(got, "Use gofmt.") {
		t.Errorf("hover on the lookup: %q", got)
	}
	def, err := server.Definition(ctx, &protocol.DefinitionParams{TextDocumentPositionParams: tdp(8, 12)})
	if err != nil {
		t.Fatal(err)
	}
	if l := def.(protocol.LocationSlice); len(l) != 1 || l[0].URI != uri.File(teamPath) || l[0].Range.Start.Line != 9 {
		t.Errorf("definition %+v, want %s line 9", l, teamPath)
	}
	toks, err := server.SemanticTokensFull(ctx, &protocol.SemanticTokensParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}})
	if err != nil {
		t.Fatal(err)
	}
	if len(toks.Data) == 0 || len(toks.Data)%5 != 0 {
		t.Errorf("%d semantic token integers", len(toks.Data))
	}
}

// Covers spec/memo.md, Lookups.
func TestScriptHasNoLookups(t *testing.T) {
	for _, tk := range tokens("-- store/bin/x --\necho `memo:get:topic=go`\n") {
		if tk.line == 1 {
			t.Errorf("token %+v in a script", tk)
		}
	}
}

type logClient struct {
	protocol.UnimplementedClient
	logs []string
}

func (c *logClient) LogMessage(_ context.Context, p *protocol.LogMessageParams) error {
	c.logs = append(c.logs, p.Message)
	return nil
}

// A notification's error goes to window/logMessage, except an unknown
// `$/` notification, which a server may ignore.
func TestNotificationErrorsAreLogged(t *testing.T) {
	c := &logClient{}
	ctx := protocol.WithClient(context.Background(), c)
	logError(ctx, "textDocument/didOpen", jsonrpc2.ErrParse)
	logError(ctx, "$/unknown", jsonrpc2.NewError(jsonrpc2.MethodNotFound, "not implemented"))
	if len(c.logs) != 1 || !strings.HasPrefix(c.logs[0], "textDocument/didOpen: ") {
		t.Errorf("logged %q, want one textDocument/didOpen message", c.logs)
	}
}

// A second exit, which a client may send after Serve returned, doesn't
// panic.
func TestExitTwice(t *testing.T) {
	s := &Server{exited: make(chan struct{})}
	for range 2 {
		if err := s.Exit(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

// An exit sent right behind shutdown, without waiting for its response,
// follows the shutdown. The race this guards against was lost about twice
// in 10000 runs, so the test makes many.
func TestExitRightAfterShutdown(t *testing.T) {
	const runs = 80000
	frame := func(body string) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body) }
	start := frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`) +
		frame(`{"jsonrpc":"2.0","method":"initialized","params":{}}`)
	end := frame(`{"jsonrpc":"2.0","id":2,"method":"shutdown"}`) + frame(`{"jsonrpc":"2.0","method":"exit"}`)
	svc := transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}
	var fails atomic.Int64
	var wg sync.WaitGroup
	n := runtime.GOMAXPROCS(0)
	for range n {
		wg.Go(func() {
			for range runs / n {
				a, b := net.Pipe()
				done := make(chan error, 1)
				go func() { done <- Serve(context.Background(), svc, stores(), a, a) }()
				io.WriteString(b, start)
				// The response to initialize.
				b.Read(make([]byte, 1))
				go io.Copy(io.Discard, b)
				io.WriteString(b, end)
				if err := <-done; err != nil {
					fails.Add(1)
				}
				b.Close()
			}
		})
	}
	wg.Wait()
	if f := fails.Load(); f > 0 {
		t.Errorf("Serve failed after shutdown and exit in %d of %d runs", f, runs)
	}
}

// In instructions, which editors highlight as Markdown, the semantic
// tokens cover the lookups and nothing else.
func TestInstructionTokensAreLookups(t *testing.T) {
	text := "-- a/instructions --\n# Heading\n\n- **Bold** `code` and `memo:get:x=y`, [a](b)\n-- b/pragmas --\nfilter=x=y\n"
	var got []token
	for _, tk := range tokens(text) {
		if tk.line >= 1 && tk.line <= 3 {
			got = append(got, tk)
		}
	}
	if want := []token{{3, 22, 36, tMacro}}; !slices.Equal(got, want) {
		t.Errorf("tokens in instructions %+v, want %+v", got, want)
	}
}

// The problems of a call that arise without an injector are published:
// home from a filter and relative-path from a static value
// (spec/memo.md, path).
func TestCallProblems(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.memo")
	text := "-- store/properties --\nversion=1.0\nname=d\n-- store/types --\np=path\n" +
		"-- store/values/static --\np=" + strings.Repeat("../", 64) + "x\n" +
		"-- a/pragmas --\nfilter=p=~/x\n-- a/instructions --\nA.\n"
	u := uri.File(p)
	s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "rel")}, setup: stores(p), docs: map[uri.URI]string{}, exited: make(chan struct{})}
	s.set(u, &text)
	ds, _ := actions(t, s, u)
	var got []string
	for _, d := range ds {
		if d.Severity != protocol.DiagnosticSeverityError {
			continue
		}
		got = append(got, fmt.Sprintf("%s %d:%d-%d:%d", d.Code, d.Range.Start.Line, d.Range.Start.Character, d.Range.End.Line, d.Range.End.Character))
	}
	want := []string{"relative-path 6:2-6:195", "home 8:7-8:12"}
	if !slices.Equal(got, want) {
		t.Errorf("diagnostics %q, want %q", got, want)
	}
}

// The language server runs no injector, while check does.
func TestNoInjectorRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the injector is a unix one")
	}
	dir := t.TempDir()
	p, marker := filepath.Join(dir, "d.memo"), filepath.Join(dir, "ran")
	text := "-- store/properties --\nversion=1.0\nname=d\n-- store/types --\np=path\n" +
		"-- store/values/dynamic --\nunix=x\n-- store/bin/x --\n#!/bin/sh\ntouch '" + marker + "'\n" +
		"-- a/pragmas --\nfilter=p=~/x\n-- a/instructions --\nA.\n"
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := transport.Service{Setup: transport.Setup{Stores: []string{p}}, Env: ql.NewEnv(ql.DefaultTypes, "rel")}
	u := uri.File(p)
	s := &Server{svc: svc, setup: stores(p), docs: map[uri.URI]string{}, exited: make(chan struct{})}
	s.set(u, &text)
	ds, _ := actions(t, s, u)
	if !slices.ContainsFunc(ds, func(d protocol.Diagnostic) bool { return d.Code == protocol.String("home") }) {
		t.Errorf("diagnostics %+v, want home", ds)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the language server ran the injector")
	}
	if _, err := svc.Findings(t.Context(), false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("check didn't run the injector: %v", err)
	}
}

// A client writes a Windows drive letter in lower case, Go in upper
// case: an open store is still the store the config names.
func TestPathDriveLetter(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("drive letters are Windows'")
	}
	for _, u := range []uri.URI{"file:///c%3A/x/a.memo", "file:///C:/x/a.memo"} {
		if got := path(u); got != `C:\x\a.memo` {
			t.Errorf("%s: %s", u, got)
		}
	}
}

// codes waits until the diagnostics of u satisfy ok and returns their codes.
func (c *testClient) codes(t *testing.T, u uri.URI, ok func([]string) bool) []string {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		c.mu.Lock()
		var got []string
		for _, d := range c.diags[u] {
			got = append(got, string(d.Code.(protocol.String)))
		}
		c.mu.Unlock()
		if ok(got) {
			return got
		}
		select {
		case <-c.got:
		case <-deadline:
			t.Fatalf("diagnostics %v", got)
		}
	}
}

// A store changed on disk changes the diagnostics of an open importer
// once the client reports the change.
func TestWatchedFileChanged(t *testing.T) {
	server, c, u, teamPath := setup(t)
	before := c.codes(t, u, func(got []string) bool { return slices.Contains(got, "pragmas") })
	renamed := strings.Replace(team, "name=team.memo", "name=other.memo", 1)
	if err := os.WriteFile(teamPath, []byte(renamed), 0o644); err != nil {
		t.Fatal(err)
	}
	err := server.DidChangeWatchedFiles(context.Background(), &protocol.DidChangeWatchedFilesParams{Changes: []protocol.FileEvent{{URI: uri.File(teamPath), Type: protocol.FileChangeTypeChanged}}})
	if err != nil {
		t.Fatal(err)
	}
	c.codes(t, u, func(got []string) bool { return !slices.Equal(got, before) && slices.Contains(got, "pragmas") })
}

type watchClient struct {
	testClient
	regs   chan string
	refuse atomic.Bool
}

func (c *watchClient) LogMessage(context.Context, *protocol.LogMessageParams) error { return nil }

func (c *watchClient) RegisterCapability(_ context.Context, p *protocol.RegistrationParams) error {
	// Read before the test learns of the registration and may change it.
	refuse := c.refuse.Load()
	for _, r := range p.Registrations {
		var opts protocol.DidChangeWatchedFilesRegistrationOptions
		if err := protocol.Unmarshal(r.RegisterOptions, &opts); err != nil {
			return err
		}
		var ws []string
		for _, w := range opts.Watchers {
			rp := w.GlobPattern.(*protocol.RelativePattern)
			ws = append(ws, path(uri.URI(rp.BaseURI.(protocol.URI)))+" "+string(rp.Pattern))
		}
		c.regs <- "register " + r.ID + " " + r.Method + ": " + strings.Join(ws, ", ")
	}
	if refuse {
		return errors.New("refused")
	}
	return nil
}

func (c *watchClient) UnregisterCapability(_ context.Context, p *protocol.UnregistrationParams) error {
	for _, r := range p.Unregisterations {
		c.regs <- "unregister " + r.ID + " " + r.Method
	}
	return nil
}

func watchServer(t *testing.T, config string, current *atomic.Pointer[transport.Setup], caps protocol.ClientCapabilities, refuse bool) (protocol.Server, *watchClient) {
	svc := transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u"), Config: config}
	a, b := net.Pipe()
	ctx := context.Background()
	go Serve(ctx, svc, func() transport.Setup { return *current.Load() }, a, a)
	c := &watchClient{testClient: testClient{diags: map[uri.URI][]protocol.Diagnostic{}, got: make(chan struct{}, 1)}, regs: make(chan string, 8)}
	c.refuse.Store(refuse)
	_, conn, server := protocol.NewClient(ctx, c, jsonrpc2.NewStream(b))
	t.Cleanup(func() { conn.Close() })
	if _, err := server.Initialize(ctx, &protocol.InitializeParams{Capabilities: caps}); err != nil {
		t.Fatal(err)
	}
	if err := server.Initialized(ctx, &protocol.InitializedParams{}); err != nil {
		t.Fatal(err)
	}
	return server, c
}

func (c *watchClient) next(t *testing.T) string {
	t.Helper()
	select {
	case r := <-c.regs:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("no registration")
		return ""
	}
}

func watching(dynamic, relative bool) protocol.ClientCapabilities {
	return protocol.ClientCapabilities{Workspace: &protocol.WorkspaceClientCapabilities{DidChangeWatchedFiles: &protocol.DidChangeWatchedFilesClientCapabilities{DynamicRegistration: &dynamic, RelativePatternSupport: &relative}}}
}

// The server watches the config, the directories of the stores it loads
// for new stores, and a store not named *.memo by its name, with a ?
// for each glob character, anew when they change. A directory that
// doesn't exist is left out.
func TestWatchRegistration(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "config.yaml")
	for _, d := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var current atomic.Pointer[transport.Setup]
	current.Store(&transport.Setup{Stores: []string{filepath.Join(dir, "a", "x.memo"), filepath.Join(dir, "a", "y.memo"), filepath.Join(dir, "b", "z.txt"), filepath.Join(dir, "b", "{z}[1]*?.txt"), filepath.Join(dir, "missing", "v.memo"), transport.Embed + "base"}})
	server, c := watchServer(t, config, &current, watching(true, true), false)
	method := protocol.MethodWorkspaceDidChangeWatchedFiles
	want := "register watch " + method + ": " + dir + " *config.yaml, " + filepath.Join(dir, "a") + " *.memo, " + filepath.Join(dir, "b") + " *z.txt, " + filepath.Join(dir, "b") + " *?z??1???.txt"
	if got := c.next(t); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	current.Store(&transport.Setup{Stores: []string{filepath.Join(dir, "c", "w.memo")}})
	changed := &protocol.DidChangeWatchedFilesParams{Changes: []protocol.FileEvent{{URI: uri.File(config), Type: protocol.FileChangeTypeChanged}}}
	if err := server.DidChangeWatchedFiles(context.Background(), changed); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"unregister watch " + method, "register watch " + method + ": " + dir + " *config.yaml, " + filepath.Join(dir, "c") + " *.memo"} {
		if got := c.next(t); got != want {
			t.Errorf("got %q\nwant %q", got, want)
		}
	}
}

// The server registers again only when the watches changed, also after
// the client refused them: an event that changes none sends nothing, so
// the next message is that of the next change.
func TestWatchRegistrationOnlyWhenChanged(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var current atomic.Pointer[transport.Setup]
	use := func(d string) { current.Store(&transport.Setup{Stores: []string{filepath.Join(dir, d, "x.memo")}}) }
	use("a")
	ctx, method := context.Background(), protocol.MethodWorkspaceDidChangeWatchedFiles
	reg := func(d string) string { return "register watch " + method + ": " + filepath.Join(dir, d) + " *.memo" }
	changed := &protocol.DidChangeWatchedFilesParams{Changes: []protocol.FileEvent{{URI: uri.File(filepath.Join(dir, "a", "x.memo")), Type: protocol.FileChangeTypeChanged}}}
	event := func(server protocol.Server) {
		if err := server.DidChangeWatchedFiles(ctx, changed); err != nil {
			t.Fatal(err)
		}
	}
	var c *watchClient
	expect := func(want ...string) {
		t.Helper()
		for _, w := range want {
			if got := c.next(t); got != w {
				t.Errorf("got %q\nwant %q", got, w)
			}
		}
	}
	server, c := watchServer(t, "", &current, watching(true, true), true)
	expect(reg("a"))
	event(server)
	c.refuse.Store(false)
	use("b")
	event(server)
	expect(reg("b")) // without an unregistration: the client refused a
	event(server)
	use("c")
	event(server)
	expect("unregister watch "+method, reg("c"))
}

// The directory of a config created after the start is watched from the
// next open of a document.
func TestWatchCreatedConfigDir(t *testing.T) {
	dir := t.TempDir()
	conf, store := filepath.Join(dir, "conf"), filepath.Join(dir, "x.memo")
	var current atomic.Pointer[transport.Setup]
	current.Store(&transport.Setup{Stores: []string{store}})
	server, c := watchServer(t, filepath.Join(conf, "config.yaml"), &current, watching(true, true), false)
	method := protocol.MethodWorkspaceDidChangeWatchedFiles
	if got, want := c.next(t), "register watch "+method+": "+dir+" *.memo"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if err := os.Mkdir(conf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := server.DidOpen(context.Background(), &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: uri.File(store), Text: ""}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"unregister watch " + method, "register watch " + method + ": " + conf + " *config.yaml, " + dir + " *.memo"} {
		if got := c.next(t); got != want {
			t.Errorf("got %q\nwant %q", got, want)
		}
	}
}

// Without dynamic registration and relative patterns, the server asks
// the client to watch nothing.
func TestNoWatchRegistration(t *testing.T) {
	var current atomic.Pointer[transport.Setup]
	current.Store(&transport.Setup{Stores: []string{filepath.Join(t.TempDir(), "x.memo")}})
	for _, caps := range []protocol.ClientCapabilities{{}, watching(true, false), watching(false, true)} {
		server, c := watchServer(t, "", &current, caps, false)
		// Its response follows the handling of initialized.
		if err := server.Shutdown(context.Background()); err != nil {
			t.Fatal(err)
		}
		select {
		case r := <-c.regs:
			t.Errorf("%+v: %s", caps.Workspace, r)
		default:
		}
	}
}
