package transport

import (
	"bufio"
	"context"
	"encoding/base64"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/internal/ql"
)

func TestMCP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.memo")
	store := "-- store/properties --\nversion=1.0\nname=a.memo\n-- go/pragmas --\nfilter=topic=go activity=coding\n-- go/instructions --\nWrap errors.\n"
	if err := os.WriteFile(path, []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	cs := mcpSession(t, New(Setup{Stores: []string{path}}))
	ctx := context.Background()
	if got := cs.InitializeResult().Instructions; got != mcpInstructions {
		t.Errorf("instructions %q, want %q", got, mcpInstructions)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"get", map[string]any{"notification": "topic=go activity=coding"}, "OK\n\nSCOPE: topic=go activity=coding\nWrap errors.\n"},
		{"get", map[string]any{"notification": "topic==go"}, "MALFORMED: syntax: topic==go\n"},
		{"list", map[string]any{}, "OK\n\ntopic\nactivity\n"},
		{"list", map[string]any{"name": "topic"}, "OK\n\ntopic\ntopic=go\n"},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Content[0].(*mcp.TextContent).Text; got != c.want {
			t.Errorf("%s %v: %q, want %q", c.tool, c.args, got, c.want)
		}
	}
}

func TestMCPTextsDependOnConfigFile(t *testing.T) {
	for _, c := range []struct {
		name         string
		setup        Setup
		instructions string
		getEnds      string
	}{
		{"config file", Setup{Stores: Builtin}, mcpInstructions, ""},
		{"no config file", Setup{Stores: Builtin, NoConfig: true}, mcpInstructionsNoConfig, " " + getNoConfig},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs := mcpSession(t, New(c.setup))
			if got := cs.InitializeResult().Instructions; got != c.instructions {
				t.Errorf("instructions %q, want %q", got, c.instructions)
			}
			tools, err := cs.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, tool := range tools.Tools {
				if tool.Name != "get" {
					if strings.Contains(tool.Description, "no config file") {
						t.Errorf("%s: description %q mentions the config file", tool.Name, tool.Description)
					}
					continue
				}
				if c.getEnds == "" && strings.Contains(tool.Description, "no config file") {
					t.Errorf("get: description %q mentions a missing config file", tool.Description)
				}
				if !strings.HasPrefix(tool.Description, "Carries out the lookup `memo:get:N`") || !strings.HasSuffix(tool.Description, "pass only what the lookup names."+c.getEnds) {
					t.Errorf("get: description %q, want today's text then %q", tool.Description, c.getEnds)
				}
			}
		})
	}
}

func TestStoresFlagsMissingConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	if s := Stores(nil, ""); !s.NoConfig {
		t.Errorf("Stores without a config file: %+v, want NoConfig", s)
	}
	path := filepath.Join(dir, "c.yaml")
	if err := os.WriteFile(path, []byte("stores: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := Stores(nil, path); s.NoConfig {
		t.Errorf("Stores with a config file: %+v, want no NoConfig", s)
	}
}

// MCP carries only valid UTF-8 (Transport): a memo whose scope has a byte
// that isn't is left out and reported, and so is a listing line. The command
// line answers with the byte.
func TestMCPLeavesOutInvalidUTF8(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d\xff")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Skip("the file system refuses the name:", err)
	}
	// Windows stores names as UTF-16, where the byte becomes U+FFFD.
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "d\ufffd")); err == nil {
		t.Skip("the file system changes the name")
	}
	path := filepath.Join(dir, "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a.memo\n-- store/types --\npath=path\n-- x/pragmas --\nfilter=topic=a path!=x\n-- x/instructions --\nIn x.\n-- y/pragmas --\nfilter=topic=b\n-- y/instructions --\nIn é.\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	x := filepath.ToSlash(dir) + "/x"
	svc := New(Setup{Stores: []string{path}})
	cs := mcpSession(t, svc)
	for _, c := range []struct {
		tool     string
		args     map[string]any
		mcp, cli string
	}{
		{"get", map[string]any{"notification": "topic=a path=/"},
			"BROKEN: transport: a.memo x: can't transmit the block\n",
			"OK\n\nSCOPE: topic=a path!=" + x + "\nIn x.\n"},
		{"get", map[string]any{"notification": "topic=b"},
			"OK\n\nSCOPE: topic=b\nIn é.\n",
			"OK\n\nSCOPE: topic=b\nIn é.\n"},
		{"list", map[string]any{"name": "path"},
			strings.ToValidUTF8("BROKEN: transport: can't transmit the listing line path="+x, "�") + "\n\npath # [type=path]\n",
			"OK\n\npath # [type=path]\npath=" + x + "\n"},
	} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Content[0].(*mcp.TextContent).Text; got != c.mcp || !utf8.ValidString(got) {
			t.Errorf("mcp %s %v: %q, want %q", c.tool, c.args, got, c.mcp)
		}
		var cli []byte
		if c.tool == "get" {
			cli = svc.Get(t.Context(), []byte(c.args["notification"].(string)))
		} else {
			cli = svc.List(t.Context(), c.args["name"].(string))
		}
		if string(cli) != c.cli {
			t.Errorf("cli %s %v: %q, want %q", c.tool, c.args, cli, c.cli)
		}
	}
}

// BROKEN: lines are in byte order as sent (Reports 4): over MCP a byte that
// isn't valid UTF-8 is sent as U+FFFD, which sorts before an emoji.
func TestMCPReportOrderAsSent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	path := filepath.Join(t.TempDir(), "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a.memo\n-- store/values/dynamic --\ndefault=x\n" +
		"-- store/bin/x --\n#!/bin/sh\nprintf 'mod=p \\360\\237\\230\\200\\nmod=p \\377\\n' >&2\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := New(Setup{Stores: []string{path}})
	res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get", Arguments: map[string]any{"notification": ""}})
	if err != nil {
		t.Fatal(err)
	}
	for transport, got := range map[string]string{
		"mcp": res.Content[0].(*mcp.TextContent).Text,
		"cli": string(svc.Get(t.Context(), nil)),
	} {
		lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
		if len(lines) != 2 || !slices.IsSorted(lines) {
			t.Errorf("%s: %q, want two BROKEN: lines in byte order", transport, got)
		}
		if raw := strings.Contains(got, "\xff"); raw != (transport == "cli") {
			t.Errorf("%s: %q, want the raw byte on the command line only", transport, got)
		}
	}
}

// serverInfo.version is the version the server is given.
func TestMCPVersion(t *testing.T) {
	svc := New(Setup{})
	svc.Version = "v1.2.3"
	if got := mcpSession(t, svc).InitializeResult().ServerInfo.Version; got != svc.Version {
		t.Errorf("serverInfo.version %q, want %q", got, svc.Version)
	}
}

func TestMCPIcon(t *testing.T) {
	icons := mcpSession(t, New(Setup{})).InitializeResult().ServerInfo.Icons
	if len(icons) != 1 || icons[0].MIMEType != "image/png" {
		t.Fatal("want one PNG in serverInfo.icons")
	}
	data, ok := strings.CutPrefix(icons[0].Source, "data:image/png;base64,")
	if !ok {
		t.Fatal("want an inline icon")
	}
	cfg, err := png.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(data)))
	if err != nil {
		t.Fatal(err)
	}
	size := strconv.Itoa(cfg.Width) + "x" + strconv.Itoa(cfg.Height)
	if !slices.Equal(icons[0].Sizes, []string{size}) {
		t.Errorf("icon sizes %v, want %s", icons[0].Sizes, size)
	}
}

// The list tool's name is an attribute name; any other is a tool error.
func TestMCPListName(t *testing.T) {
	cs := mcpSession(t, New(Setup{Stores: []string{filepath.Join(t.TempDir(), "a.memo")}}))
	ctx := context.Background()
	for _, name := range []string{"a=b", "n x", "a*", "`a`"} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list", Arguments: map[string]any{"name": name}})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			t.Errorf("list %q: %q, want a tool error", name, res.Content[0].(*mcp.TextContent).Text)
		}
	}
}

// An MCP call's injectors see the transport mcp and, from protocol
// version 2026-07-28 on, the call's _meta.
func TestMCPInjectorEnvironment(t *testing.T) {
	path := injectorStore(t)
	cs := mcpSession(t, New(Setup{Stores: []string{path}}))
	ctx := context.Background()
	for _, c := range []struct {
		meta mcp.Meta
		want []string
	}{
		{nil, []string{"MCP."}},
		{mcp.Meta{"k": "v"}, []string{"MCP.", "Meta."}},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Meta: c.meta, Name: "get", Arguments: map[string]any{"notification": ""}})
		if err != nil {
			t.Fatal(err)
		}
		got := res.Content[0].(*mcp.TextContent).Text
		for _, m := range []string{"CLI.", "MCP.", "Meta."} {
			if strings.Contains(got, m) != slices.Contains(c.want, m) {
				t.Errorf("meta %v: %q, want the memos %v", c.meta, got, c.want)
			}
		}
	}
}

// A cancelled get ends its injector and what that started well within the
// time limit, and removes the program directory.
func TestMCPCancelEndsInjector(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.Mkdir(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	t.Setenv("XDG_RUNTIME_DIR", tmp)
	pids := filepath.Join(dir, "pids")
	path := filepath.Join(dir, "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a.memo\n-- store/values/dynamic --\ndefault=x\n" +
		"-- store/bin/x --\n#!/bin/sh\nsleep 30 & echo $! >>" + pids + "\necho $$ >>" + pids + "\nwait\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cs := mcpSession(t, New(Setup{Stores: []string{path}}))
	ctx, cancel := context.WithCancel(context.Background())
	go cs.CallTool(ctx, &mcp.CallToolParams{Name: "get", Arguments: map[string]any{"notification": ""}})
	var started []string
	for range 100 {
		if b, _ := os.ReadFile(pids); strings.Count(string(b), "\n") == 2 {
			started = strings.Fields(string(b))
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if started == nil {
		cancel()
		t.Fatal("the injector didn't start")
	}
	cancel()
	runs := func() bool {
		for _, s := range started {
			pid, _ := strconv.Atoi(s)
			if p, err := os.FindProcess(pid); err == nil && p.Signal(syscall.Signal(0)) == nil {
				return true
			}
		}
		left, _ := os.ReadDir(tmp)
		return len(left) > 0
	}
	for deadline := time.Now().Add(time.Second); runs() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if runs() {
		for _, s := range started {
			pid, _ := strconv.Atoi(s)
			if p, err := os.FindProcess(pid); err == nil {
				p.Kill()
			}
		}
		t.Errorf("1 s after the cancel, the injector or its child runs or its directory is left")
	}
}

// Every tool that runs injectors runs them with the transport mcp and the
// _meta of its call; a tool without arguments here fails the test.
func TestMCPToolsInjectorEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	dir := t.TempDir()
	log, inj, plain := filepath.Join(dir, "log"), filepath.Join(dir, "inj.memo"), filepath.Join(dir, "plain.memo")
	for p, src := range map[string]string{
		inj: "-- store/properties --\nversion=1.0\nname=inj\n-- store/values/dynamic --\ndefault=x\n-- store/bin/x --\n#!/bin/sh\n" +
			"echo \"$MEMO_TRANSPORT $MEMO_MCP_META\" >> '" + log + "'\n",
		plain: "-- store/properties --\nversion=1.0\nname=plain\n-- a/instructions --\nA.\n",
	} {
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := map[string]map[string]any{
		"get":          {"notification": ""},
		"list":         {},
		"check":        {},
		"lint":         {},
		"injected":     {},
		"dump":         {"store": "embed:base"},
		"show":         {"store": "plain"},
		"write_memo":   {"store": "plain", "memo": "b", "instructions": "B."},
		"delete_memo":  {"store": "plain", "memo": "a"},
		"set_store":    {"store": "plain", "static": []any{}},
		"create_store": {"file": "new", "dir": dir, "name": "new"},
	}
	runs := map[string]bool{"get": true, "list": true, "check": true, "injected": true}
	svc := New(Setup{Stores: []string{inj, plain}})
	svc.Config = filepath.Join(dir, "config.yaml")
	cs := mcpSession(t, svc)
	ctx := context.Background()
	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		a, ok := args[tool.Name]
		if !ok {
			t.Errorf("tool %s: no arguments to call it with", tool.Name)
			continue
		}
		os.Remove(log)
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Meta: mcp.Meta{"k": "v"}, Name: tool.Name, Arguments: a})
		if err != nil {
			t.Fatalf("%s: %v", tool.Name, err)
		}
		if res.IsError {
			t.Fatalf("%s: %+v", tool.Name, res.Content[0])
		}
		b, _ := os.ReadFile(log)
		lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		if len(b) == 0 {
			lines = nil
		}
		if runs[tool.Name] != (len(lines) > 0) {
			t.Errorf("%s: injector runs %q, want runs %v", tool.Name, lines, runs[tool.Name])
		}
		for _, l := range lines {
			if !strings.HasPrefix(l, "mcp {") || !strings.Contains(l, `"k":"v"`) {
				t.Errorf("%s: injector saw %q, want the transport mcp and the call's _meta", tool.Name, l)
			}
		}
	}
}

// A _meta of up to maxMCPMeta bytes as JSON reaches the injectors whole.
// Above that they run without MEMO_MCP_META, the shipped ones still
// inject, and the call reports it once.
func TestMCPMetaLimit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	dir := t.TempDir()
	log, inj := filepath.Join(dir, "log"), filepath.Join(dir, "inj.memo")
	src := "-- store/properties --\nversion=1.0\nname=inj\n-- store/values/dynamic --\ndefault=x\n-- store/bin/x --\n#!/bin/sh\n" +
		"echo \"${MEMO_MCP_META+set} ${#MEMO_MCP_META}\" >> '" + log + "'\n"
	if err := os.WriteFile(inj, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cs := mcpSession(t, New(Setup{Stores: append(slices.Clone(Shipped), inj)}))
	ctx := context.Background()
	// The client adds keys of its own to _meta, so the injector measures
	// the JSON around an empty value first.
	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{Meta: mcp.Meta{"k": ""}, Name: "injected"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	around, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(string(b), "set")))
	if err != nil {
		t.Fatalf("injector saw %q", b)
	}
	meta := func(size int) mcp.Meta { return mcp.Meta{"k": strings.Repeat("x", size-around)} }
	for _, c := range []struct {
		size int
		saw  string
	}{{maxMCPMeta, "set " + strconv.Itoa(maxMCPMeta)}, {maxMCPMeta + 1, " 0"}, {140000, " 0"}} {
		over := c.size > maxMCPMeta
		for _, tool := range []string{"get", "injected"} {
			os.Remove(log)
			args := map[string]any{}
			if tool == "get" {
				args["notification"] = ""
			}
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Meta: meta(c.size), Name: tool, Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("%s %d: %v %+v", tool, c.size, err, res)
			}
			if b, _ := os.ReadFile(log); string(b) != c.saw+"\n" {
				t.Errorf("%s %d: injector saw %q, want %q", tool, c.size, b, c.saw)
			}
			var problems []string
			if tool == "get" {
				problems = strings.Split(res.Content[0].(*mcp.TextContent).Text, "\n")
			} else {
				out := res.StructuredContent.(map[string]any)
				for _, p := range out["problems"].([]any) {
					problems = append(problems, p.(string))
				}
				var attrs []string
				for _, a := range out["attributes"].([]any) {
					attrs = append(attrs, a.(string))
				}
				if !slices.Contains(attrs, "transport=mcp") || !slices.ContainsFunc(attrs, func(a string) bool { return strings.HasPrefix(a, "date=") }) {
					t.Errorf("injected %d: %v, want the attributes of the shipped stores", c.size, attrs)
				}
			}
			n := 0
			for _, p := range problems {
				if strings.Contains(p, ": injector: ") {
					t.Errorf("%s %d: %q", tool, c.size, p)
				}
				if strings.Contains(p, "mcp-meta: MEMO_MCP_META would be "+strconv.Itoa(c.size)+" bytes, above the limit of "+strconv.Itoa(maxMCPMeta)+" bytes") {
					n++
				}
			}
			if want := map[bool]int{false: 0, true: 1}[over]; n != want {
				t.Errorf("%s %d: %d mcp-meta problems in %q, want %d", tool, c.size, n, problems, want)
			}
		}
	}
}

// Before protocol version 2026-07-28 an MCP call's injectors see a _meta
// that holds only the client info of initialize, under the key the later
// versions use: the call's own _meta stays out.
func TestMCPInjectorClientInfo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	path := filepath.Join(t.TempDir(), "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a.memo\n-- store/types --\nclient=string\nown=string\n" +
		"-- store/values/dynamic --\ndefault=x\n-- store/bin/x --\n#!/bin/sh\n" +
		"case \"$MEMO_MCP_META\" in *'\"io.modelcontextprotocol/clientInfo\":{\"name\":\"probe\"'*) echo client=probe;; esac\n" +
		"case \"$MEMO_MCP_META\" in *'\"k\":\"v\"'*) echo own=yes;; esac\n" +
		"-- client/pragmas --\nfilter=client=probe\n-- client/instructions --\nClient.\n" +
		"-- own/pragmas --\nfilter=own=yes\n-- own/instructions --\nOwn.\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := NewMCP(New(Setup{}), func() Setup { return Setup{Stores: []string{path}} }).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "probe", Version: "1.0"}, nil).Connect(ctx, ct, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Meta: mcp.Meta{"k": "v"}, Name: "get", Arguments: map[string]any{"notification": ""}})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(got, "Client.") || strings.Contains(got, "Own.") {
		t.Errorf("get %q, want the client memo and not the one for the call's own _meta", got)
	}

	// The version a client requests in initialize doesn't count when the
	// server answers with an earlier one.
	send, recv, stop := stdioServerFor(t, New(Setup{Stores: []string{path}}))
	send(strings.NewReplacer(`"2025-06-18"`, `"2026-07-28"`, `"name":"t"`, `"name":"probe"`).Replace(mcpInit) + "\n")
	if got := recv(); !strings.Contains(got, `"protocolVersion":"2025-11-25"`) {
		t.Fatalf("initialize: %.200s", got)
	}
	send(mcpInitialized + "\n" + `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"_meta":{"k":"v"},"name":"get","arguments":{"notification":""}}}` + "\n")
	if got := recv(); !strings.Contains(got, "Client.") || strings.Contains(got, "Own.") {
		t.Errorf("call after initialize requesting 2026-07-28: %.200s, want the client memo and not the one for the call's own _meta", got)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
}

// dump gives an embedded store as memo ships it; any other name is a tool
// error.
func TestMCPDump(t *testing.T) {
	cs := mcpSession(t, New(Setup{}))
	ctx := context.Background()
	want, _ := agentmemos.Store("base")
	for _, c := range []struct {
		store string
		ok    bool
	}{{"embed:base", true}, {"base", false}, {"embed:nope", false}, {"/etc/passwd", false}} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "dump", Arguments: map[string]any{"store": c.store}})
		if err != nil {
			t.Fatal(err)
		}
		got := res.Content[0].(*mcp.TextContent).Text
		if res.IsError == c.ok || c.ok && got != string(want) {
			t.Errorf("dump %s: error %v, %.40q", c.store, res.IsError, got)
		}
	}
}

// check and lint report what the command line does, for every store or
// one, and an edit's result carries the store's lint findings.
func TestMCPCheckLint(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.memo"), filepath.Join(dir, "b.memo")
	for p, src := range map[string]string{
		a: "-- store/properties --\nversion=1.0\nname=a\n-- loose/instructions --\nNo filter.\n",
		b: "-- store/properties --\nversion=1.0\nname=b\n-- loose/instructions --\nNo filter either.\n",
	} {
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cs := mcpSession(t, New(Setup{Stores: []string{a, b}}))
	ctx := context.Background()
	call := func(tool string, args map[string]any) map[string]any {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s %v: %v %+v", tool, args, err, res)
		}
		return res.StructuredContent.(map[string]any)
	}
	count := func(v any, sub string) int {
		n := 0
		for _, l := range v.([]any) {
			if strings.Contains(l.(string), sub) {
				n++
			}
		}
		return n
	}
	if fs := call("check", nil)["findings"]; len(fs.([]any)) != 0 {
		t.Errorf("check: %v, want no findings", fs)
	}
	if n := count(call("lint", nil)["findings"], "warning: no-filter: "); n != 2 {
		t.Errorf("lint: %d no-filter findings, want 2", n)
	}
	if fs := call("lint", map[string]any{"store": "b"})["findings"]; count(fs, "no-filter") != 1 || count(fs, "a.memo") != 0 {
		t.Errorf("lint of b: %v, want only b's finding", fs)
	}
	w := call("write_memo", map[string]any{"store": "a", "memo": "go", "pragmas": []any{map[string]any{"key": "filter", "value": "topic=go"}}, "instructions": "Wrap errors."})
	// The edit adds an undocumented topic; a's no-filter was there before.
	if ws := w["warnings"]; len(ws.([]any)) != 1 || count(ws, "undocumented: a go:") != 1 {
		t.Errorf("write_memo: %v, want only the finding it added", w)
	}
	if fs := call("injected", nil); count(fs["attributes"], "transport=mcp") != 0 || len(fs["problems"].([]any)) != 0 {
		t.Errorf("injected: %v, want no attributes from these stores and no problems", fs)
	}
}

func TestMCPCheckLocatesHomeOfValues(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the injector is a shell script")
	}
	path := filepath.Join(t.TempDir(), "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a\n-- store/types --\npath=path\n" +
		"-- store/values/static --\npath=~/s\npath=~/s\n-- store/values/dynamic --\nunix=x\n" +
		"-- store/bin/x --\n#!/bin/sh\necho path=~/i\necho path=~/i\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := New(Setup{Stores: []string{path}})
	svc.Env = ql.NewEnv(nil, "")
	cs := mcpSession(t, svc)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "check", Arguments: map[string]any{"store": "a"}})
	if err != nil || res.IsError {
		t.Fatalf("check: %v %+v", err, res)
	}
	var got []string
	for _, f := range res.StructuredContent.(map[string]any)["findings"].([]any) {
		got = append(got, f.(string))
	}
	want := []string{
		"error: home: a store/values/static:7: static value path=~/s can't expand ~: no home directory",
		"error: home: a store/values/static:8: static value path=~/s can't expand ~: no home directory",
		"error: home: a store/values/dynamic:10 unix: injected value path=~/i can't expand ~: no home directory",
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings\n%q\nwant\n%q", got, want)
	}
}

func TestMCPCheckOfStoreKeepsInjected(t *testing.T) {
	path := writeStore(t, "-- store/properties --\nversion=1.0\nname=a\n-- store/types --\nn=number\n-- store/values/static --\nn=abc\n")
	res, err := mcpSession(t, New(Setup{Stores: []string{path}})).CallTool(context.Background(),
		&mcp.CallToolParams{Name: "check", Arguments: map[string]any{"store": "a"}})
	if err != nil || res.IsError {
		t.Fatalf("check: %v %+v", err, res)
	}
	got := res.StructuredContent.(map[string]any)["findings"]
	if want := []any{"error: injected: a store/values/static:7: n=abc doesn't fit the type number"}; !slices.Equal(got.([]any), want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

// stdioServer runs ServeMCP over pipes. send writes to its input, recv reads a
// line of its output, and stop closes the input and returns what ServeMCP did.
func stdioServer(t *testing.T) (send func(string), recv func() string, stop func() error) {
	t.Helper()
	return stdioServerFor(t, New(Setup{Stores: []string{filepath.Join(t.TempDir(), "a.memo")}}))
}

func stdioServerFor(t *testing.T, svc Service) (send func(string), recv func() string, stop func() error) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := ServeMCP(context.Background(), svc, func() Setup { return svc.Setup }, inR, outW)
		outW.CloseWithError(err)
		done <- err
	}()
	t.Cleanup(func() { inW.Close(); outR.Close() })
	lines := make(chan string)
	var readErr error
	go func() {
		sc := bufio.NewScanner(outR)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			select {
			case lines <- sc.Text():
			case <-t.Context().Done():
				return
			}
		}
		readErr = sc.Err()
		close(lines)
	}()
	send = func(s string) {
		if _, err := io.WriteString(inW, s); err != nil {
			t.Fatal(err)
		}
	}
	// A server that ends closes its output with its error; one that swallows a
	// line answers nothing.
	recv = func() string {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("no reply: %v", readErr)
			}
			return line
		case <-time.After(10 * time.Second):
			t.Fatal("no reply within 10 s")
			return ""
		}
	}
	stop = func() error {
		inW.Close()
		return <-done
	}
	return send, recv, stop
}

const (
	mcpInit        = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	mcpPing        = `{"jsonrpc":"2.0","id":4,"method":"ping"}`
	mcpPong        = `{"jsonrpc":"2.0","id":4,"result":{}}`
	mcpParseError  = `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"Parse error"}}`
	mcpInvalid     = `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Invalid Request"}}`
	mcpInitialized = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	mcpToolsList   = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
)

// handshake initializes a session and lists the tools, ending lines with eol.
func handshake(t *testing.T, send func(string), recv func() string, eol string) {
	t.Helper()
	handshakeVersion(t, send, recv, eol, "2025-06-18")
}

func handshakeVersion(t *testing.T, send func(string), recv func() string, eol, version string) {
	t.Helper()
	send(strings.Replace(mcpInit, "2025-06-18", version, 1) + eol)
	if got := recv(); !strings.HasPrefix(got, `{"jsonrpc":"2.0","id":1,"result":{`) {
		t.Fatalf("initialize: %.200s", got)
	}
	send(mcpInitialized + eol + mcpToolsList + eol)
	if got := recv(); !strings.HasPrefix(got, `{"jsonrpc":"2.0","id":2,"result":{`) || !strings.Contains(got, `"name":"get"`) {
		t.Fatalf("tools/list: %.200s", got)
	}
}

// A line the SDK can't decode gets an error reply, and the session goes on.
func TestMCPStdioMalformedLine(t *testing.T) {
	parse, invalid := mcpParseError, mcpInvalid
	for _, c := range []struct{ line, want string }{
		{"not json", parse},
		{`{"jsonrpc":"2.0","id":5,"method":`, parse},
		{`{"jsonrpc":"2.0","id":5,"method":"ping"} {}`, parse},
		{mcpPing + "\u00a0", parse},
		{"{}", invalid},
		{"[]", invalid},
		{"null", invalid},
		{`"ping"`, invalid},
		{`{"jsonrpc":"2.0"}`, invalid},
		{`{"jsonrpc":"1.0","id":7,"method":"ping"}`, `{"jsonrpc":"2.0","id":7,"error":{"code":-32600,"message":"Invalid Request"}}`},
		{`{"id":"a","method":"ping"}`, `{"jsonrpc":"2.0","id":"a","error":{"code":-32600,"message":"Invalid Request"}}`},
		{`{"jsonrpc":"2.0","id":true,"method":"ping"}`, invalid},
		{`[{"jsonrpc":"2.0","id":3,"method":"ping"},{}]`, invalid},
		{`[{"jsonrpc":"2.0","id":3,"method":"ping"},{"jsonrpc":"2.0","id":3,"method":"ping"}]`, invalid},
		{`[` + mcpPing + `]`, invalid},
		{strings.Repeat("[", 1001) + strings.Repeat("]", 1001), invalid},
		{`{"jsonrpc":"2.0","method":"x","params":` + strings.Repeat("[", 1000) + strings.Repeat("]", 1000) + `}`, invalid},
		{strings.Repeat("x", mcp.DefaultMaxLineLength+1), invalid},
		{`{"jsonrpc":"2.0","method":"x","params":"` + strings.Repeat("a", mcp.DefaultMaxLineLength) + `"}`, invalid},
		{"", ""},
		{" \t", ""},
	} {
		send, recv, stop := stdioServer(t)
		send(c.line + "\n")
		if c.want != "" {
			if got := recv(); got != c.want {
				t.Errorf("%.80q: %s, want %s", c.line, got, c.want)
			}
		}
		handshake(t, send, recv, "\n")
		if err := stop(); err != nil {
			t.Errorf("%.80q: serve: %v", c.line, err)
		}
	}
}

func TestMCPStdioCRLF(t *testing.T) {
	send, recv, stop := stdioServer(t)
	handshake(t, send, recv, "\r\n")
	if err := stop(); err != nil {
		t.Error(err)
	}
}

// A line cut off by the end of the input gets a parse error, and the server
// ends as at any end of input.
func TestMCPStdioEOFMidLine(t *testing.T) {
	send, recv, stop := stdioServer(t)
	handshake(t, send, recv, "\n")
	send(`{"jsonrpc":"2.0","id":3,"method":`)
	errc := make(chan error, 1)
	go func() { errc <- stop() }()
	if got := recv(); got != mcpParseError {
		t.Errorf("%s, want %s", got, mcpParseError)
	}
	if err := <-errc; err != nil {
		t.Error(err)
	}
}

// memo answers no batches, in any protocol version and before initialize.
func TestMCPStdioBatch(t *testing.T) {
	for _, version := range []string{"2025-03-26", "2025-06-18"} {
		send, recv, stop := stdioServer(t)
		batch := "[" + mcpPing + "," + strings.Replace(mcpPing, "4", "5", 1) + "]\n"
		send(batch)
		if got := recv(); got != mcpInvalid {
			t.Errorf("%s, before initialize: %s, want %s", version, got, mcpInvalid)
		}
		handshakeVersion(t, send, recv, "\n", version)
		send(batch + mcpPing + "\n")
		if got := recv(); got != mcpInvalid {
			t.Errorf("%s: %s, want %s", version, got, mcpInvalid)
		}
		if got := recv(); got != mcpPong {
			t.Errorf("%s: %s, want %s", version, got, mcpPong)
		}
		if err := stop(); err != nil {
			t.Errorf("%s: serve: %v", version, err)
		}
	}
}

// A cut-off line gets a parse error, and the line after it in the same write
// is served.
func TestMCPStdioCutOffLine(t *testing.T) {
	send, recv, stop := stdioServer(t)
	send(`{"jsonrpc":"2.0","id":5,"method":` + "\n" + mcpInit + "\n")
	if got := recv(); got != mcpParseError {
		t.Errorf("%s, want %s", got, mcpParseError)
	}
	if got := recv(); !strings.HasPrefix(got, `{"jsonrpc":"2.0","id":1,"result":{`) {
		t.Errorf("initialize: %.200s", got)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
}
