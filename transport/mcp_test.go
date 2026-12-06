package transport

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/ql"
)

func TestMCP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.memo")
	store := "-- store/properties --\nversion=1.0\nname=a.memo\n-- go/pragmas --\nfilter=topic=go activity=coding\n-- go/instructions --\nWrap errors.\n"
	if err := os.WriteFile(path, []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	cs := mcpSession(t, New(Setup{Stores: []string{path}}))
	ctx := context.Background()
	if got := cs.InitializeResult().Instructions; !strings.Contains(got, "session.phase=start") {
		t.Errorf("instructions %q, want them to start on session.phase=start", got)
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

// serverInfo.version is the version the server is given.
func TestMCPVersion(t *testing.T) {
	svc := New(Setup{})
	svc.Version = "v1.2.3"
	if got := mcpSession(t, svc).InitializeResult().ServerInfo.Version; got != svc.Version {
		t.Errorf("serverInfo.version %q, want %q", got, svc.Version)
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
	if _, err := NewMCP(New(Setup{Stores: []string{path}})).Connect(ctx, st, nil); err != nil {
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
	}{{"embed:base", true}, {"base", true}, {"embed:nope", false}, {"/etc/passwd", false}} {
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
