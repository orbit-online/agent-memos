package store_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/store"
	"github.com/orbit-online/agent-memos/internal/txtar"
)

func script(t *testing.T, sh string, types ...string) *store.Store {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	s := typed("s", types...)
	s.Injectors = map[string]store.Injector{"default": {Argv: []string{"x", "arg 1"}, Loc: store.Loc{Line: 3}}}
	s.Programs = map[string]string{"x": "#!/bin/sh\n" + sh + "\n"}
	return s
}

func attrs(inj []ql.Injected) []string {
	var out []string
	for _, a := range inj {
		out = append(out, a.Store+" "+a.Attr.Name+"="+a.Value)
	}
	return out
}

func details(ps []store.Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Name+": "+p.Detail())
	}
	return out
}

func TestInjectUnscoped(t *testing.T) {
	s := script(t, `printf 'a=1\nUNSCOPED: a c\nb=2\nUNSCOPED:  b\nUNSCOPED: b!\nUNSCOPED:\n'`, "a", "string", "b", "string", "c", "string")
	s.Static = []store.Static{{Attr: ql.Attr{Name: "c", Value: "3"}}}
	set := store.Load([]*store.Store{s}, nil)
	var got []string
	for _, a := range set.Inject(t.Context(), store.Caller{}) {
		got = append(got, fmt.Sprintf("%s %t", a.Raw(), a.Unscoped))
	}
	if want := []string{"c=3 true", "a=1 true", "b=2 false"}; !slices.Equal(got, want) {
		t.Errorf("injected %q, want %q", got, want)
	}
	if got, want := details(set.Problems), []string{
		"injector: s default:3: UNSCOPED:  b",
		"injector: s default:3: UNSCOPED: b!",
		"injector: s default:3: UNSCOPED:",
	}; !slices.Equal(got, want) {
		t.Errorf("problems %q, want %q", got, want)
	}
}

func TestInjectStdout(t *testing.T) {
	s := script(t, `printf 'a=1\n\n  \t\nbad\n!x=1\n@e=1\nu=1\na=2\r\nb==c\na=3'`, "a", "string", "b", "string")
	set := store.Load([]*store.Store{s}, nil)
	got := attrs(set.Inject(t.Context(), store.Caller{}))
	if want := []string{"s a=1", "s a=2", "s b==c", "s a=3"}; !slices.Equal(got, want) {
		t.Errorf("injected %q, want %q", got, want)
	}
	if got, want := details(set.Problems), []string{
		"injector: s default:3: bad",
		"injector: s default:3: !x=1",
		"untyped: s default:3: injects u, which the store doesn't type",
	}; !slices.Equal(got, want) {
		t.Errorf("problems %q, want %q", got, want)
	}
}

func TestInjectStderr(t *testing.T) {
	s := script(t, `echo a=1; echo 'a=stale since 2026-10-01' >&2; echo 'b=odd' >&2; echo 'not a problem line' >&2; echo '=x y' >&2`, "a", "string")
	set := store.Load([]*store.Store{s}, nil)
	if got := attrs(set.Inject(t.Context(), store.Caller{})); !slices.Equal(got, []string{"s a=1"}) {
		t.Errorf("injected %q", got)
	}
	if got, want := details(set.Problems), []string{
		"stale: s a: since 2026-10-01",
		"odd: s b",
		"injector: s default:3: not a problem line\n=x y",
	}; !slices.Equal(got, want) {
		t.Errorf("problems %q, want %q", got, want)
	}
}

func TestInjectFailure(t *testing.T) {
	defer func(d time.Duration) { store.InjectTimeout = d }(store.InjectTimeout)
	store.InjectTimeout = 200 * time.Millisecond
	for _, c := range []struct{ sh, why string }{
		{"echo a=1; exit 3", "exited with status 3"},
		{"echo a=1; kill -TERM $$", "was killed by signal 15 (terminated)"},
		{"echo a=1; sleep 5", "ran past the time limit of 200ms"},
		{"echo a=1; head -c 1048577 /dev/zero", "exceeded the output limit of 1 MiB per stream"},
	} {
		s := script(t, c.sh, "a", "string")
		s.Static = []store.Static{{Attr: ql.Attr{Name: "a", Value: "static"}}}
		set := store.Load([]*store.Store{s}, nil)
		if got := attrs(set.Inject(t.Context(), store.Caller{})); !slices.Equal(got, []string{"s a=static"}) {
			t.Errorf("%s: injected %q, want only the static value", c.sh, got)
		}
		if got := details(set.Problems); !slices.Equal(got, []string{"injector: s default:3: " + c.why}) {
			t.Errorf("%s: problems %q", c.sh, got)
		}
	}
	// What fits of the flood is reported as problem lines first.
	flood := script(t, "echo a=1; yes x | head -c 1048577 >&2", "a", "string")
	set := store.Load([]*store.Store{flood}, nil)
	if got := attrs(set.Inject(t.Context(), store.Caller{})); len(got) > 0 {
		t.Errorf("stderr flood: injected %q", got)
	}
	if got := details(set.Problems); len(got) != 2 || !strings.HasPrefix(got[0], "injector: s default:3: x\nx\n") ||
		got[1] != "injector: s default:3: exceeded the output limit of 1 MiB per stream" {
		for i, p := range got {
			got[i] = p[:min(len(p), 100)]
		}
		t.Errorf("stderr flood: problems, each cut at 100 bytes: %q", got)
	}
	s := script(t, "", "a", "string")
	s.Injectors["default"] = store.Injector{Argv: []string{"memo-test-no-such-program"}}
	set = store.Load([]*store.Store{s}, nil)
	set.Inject(t.Context(), store.Caller{})
	if got := details(set.Problems); len(got) != 1 || !strings.HasPrefix(got[0], "injector: s default: can't start: ") {
		t.Errorf("problems %q", got)
	}
}

// refusedProgram checks that a store with a program named name injects
// nothing, reports the name and writes nothing outside of MEMO_BIN.
func refusedProgram(t *testing.T, name string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("XDG_RUNTIME_DIR", tmp)
	s := typed("s", "a", "string")
	s.Injectors = map[string]store.Injector{"default": {Argv: []string{name}}}
	s.Programs = map[string]string{name: "echo a=1\n"}
	set := store.Load([]*store.Store{s}, nil)
	if got := attrs(set.Inject(t.Context(), store.Caller{})); len(got) > 0 {
		t.Errorf("%q: injected %q", name, got)
	}
	want := "injector: s default: can't write the program " + strconv.Quote(name) + ": not a file name on this system"
	if got := details(set.Problems); !slices.Equal(got, []string{want}) {
		t.Errorf("%q: problems %q", name, got)
	}
	if left, _ := os.ReadDir(tmp); len(left) > 0 {
		t.Errorf("%q: left %v behind", name, left)
	}
}

// The decoder rejects this name; a store built otherwise still can't
// write it.
func TestProgramOutsideBin(t *testing.T) {
	refusedProgram(t, "../x")
}

// Off Windows a backslash is part of the file name.
func TestProgramBackslash(t *testing.T) {
	s := script(t, "", "a", "string")
	s.Injectors["default"] = store.Injector{Argv: []string{`..\x`}}
	s.Programs = map[string]string{`..\x`: "#!/bin/sh\necho a=1\n"}
	set := store.Load([]*store.Store{s}, nil)
	if got := attrs(set.Inject(t.Context(), store.Caller{})); !slices.Equal(got, []string{"s a=1"}) {
		t.Errorf("injected %q, problems %q", got, details(set.Problems))
	}
}

func TestStatic(t *testing.T) {
	s := script(t, "echo a=1; exit 3", "a", "string")
	s.Static = []store.Static{{Attr: ql.Attr{Name: "a", Value: "static"}}}
	set := store.Load([]*store.Store{s}, nil)
	if got := attrs(set.Static()); !slices.Equal(got, []string{"s a=static"}) {
		t.Errorf("static %q, want only the static value", got)
	}
	if len(set.Problems) > 0 {
		t.Errorf("problems %q, want none: the injector doesn't run", details(set.Problems))
	}
}

func TestInjectEnvironment(t *testing.T) {
	s := script(t, `echo "t=$MEMO_TRANSPORT"; echo "m=${MEMO_MCP_META-unset}"; echo "b=$MEMO_BIN"; echo "x=$1"; test -x "$MEMO_BIN/x" && echo e=executable; read -r in; echo "i=$in"; echo "d=$PWD"`,
		"t", "string", "m", "string", "b", "string", "x", "string", "e", "string", "i", "string", "d", "string")
	// None is inherited from memo's own environment.
	t.Setenv("MEMO_MCP_META", "inherited")
	t.Setenv("MEMO_TRANSPORT", "inherited")
	t.Setenv("MEMO_BIN", "inherited")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		caller store.Caller
		meta   string
	}{{store.Caller{Transport: "cli"}, "unset"}, {store.Caller{Transport: "mcp", MCPMeta: `{"k":1}`}, `{"k":1}`}} {
		got := map[string]string{}
		for _, a := range store.Load([]*store.Store{s}, nil).Inject(t.Context(), c.caller) {
			got[a.Name] = a.Value
		}
		if got["t"] != c.caller.Transport || got["m"] != c.meta || got["x"] != "arg 1" || got["e"] != "executable" || got["i"] != "" || got["d"] != wd {
			t.Errorf("environment %v", got)
		}
		if _, err := os.Stat(got["b"]); got["b"] == "" || !os.IsNotExist(err) {
			t.Errorf("MEMO_BIN %q is left behind", got["b"])
		}
	}
}

// The programs land under XDG_RUNTIME_DIR when it is an absolute path to a
// directory, else under the temporary directory.
func TestBinPlace(t *testing.T) {
	s := script(t, `echo "b=$MEMO_BIN"`, "b", "string")
	tmp, xdg := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", tmp)
	for _, c := range []struct{ env, want string }{
		{xdg, xdg},
		{"", tmp},
		{"relative", tmp},
		{filepath.Join(xdg, "missing"), tmp},
	} {
		t.Setenv("XDG_RUNTIME_DIR", c.env)
		if c.env == "" {
			os.Unsetenv("XDG_RUNTIME_DIR")
		}
		set := store.Load([]*store.Store{s}, nil)
		inj := set.Inject(t.Context(), store.Caller{})
		if len(inj) != 1 || filepath.Dir(inj[0].Value) != c.want || !strings.HasPrefix(filepath.Base(inj[0].Value), "memo-bin-") {
			t.Errorf("XDG_RUNTIME_DIR %q: injected %q, problems %q, want a memo-bin- directory in %s", c.env, attrs(inj), details(set.Problems), c.want)
		}
	}
}

func TestInjectLast(t *testing.T) {
	a, b := typed("a", "x", "string"), typed("b", "x", "string")
	a.Static = []store.Static{{Attr: ql.Attr{Name: "x", Value: "1"}}}
	b.Static = []store.Static{{Attr: ql.Attr{Name: "x", Value: "2"}}}
	inj := store.Load([]*store.Store{a, b}, nil).Inject(t.Context(), store.Caller{})
	if len(inj) != 2 || inj[0].Last || !inj[1].Last {
		t.Errorf("injected %+v", inj)
	}
}

func TestBaseDatetime(t *testing.T) {
	src, _ := agentmemos.Store("base")
	s, problems := txtar.Decode(src, "base")
	set := store.Load([]*store.Store{s}, problems)
	call := set.Env(ql.NewEnv(ql.DefaultTypes, "/home/u")).Read(nil, set.Inject(t.Context(), store.Caller{Transport: "cli"}), nil)
	if got := set.Types("datetime").String(); got != "date-time" {
		t.Errorf("datetime is a %s", got)
	}
	var got []string
	for _, a := range call.Notification.Attrs() {
		if a.Name == "datetime" {
			got = append(got, a.Value)
		}
	}
	if len(got) != 1 || len(call.Injected) > 0 || len(set.Problems) > 0 {
		t.Fatalf("datetime %q, malformed %v, problems %q", got, call.Injected, details(set.Problems))
	}
	at, err := time.Parse("2006-01-02T15:04:05Z", got[0])
	if d := time.Since(at); err != nil || d < -time.Second || d > time.Minute {
		t.Errorf("datetime %s isn't the time of the call in UTC: %v", got[0], err)
	}
}

func TestBaseDates(t *testing.T) {
	src, _ := agentmemos.Store("base")
	s, problems := txtar.Decode(src, "base")
	set := store.Load([]*store.Store{s}, problems)
	before := time.Now()
	call := set.Env(ql.NewEnv(ql.DefaultTypes, "/home/u")).Read(nil, set.Inject(t.Context(), store.Caller{Transport: "cli"}), nil)
	after := time.Now()
	got := map[string]string{}
	for _, a := range call.Notification.Attrs() {
		got[a.Name] = a.Value
	}
	days := func(layout string, loc *time.Location) []string {
		return []string{before.In(loc).Format(layout), after.In(loc).Format(layout)}
	}
	if d := got["date"]; !slices.Contains(days("2006-01-02", time.Local), d) {
		t.Errorf("date %q isn't the Gregorian local date of the call, one of %q", d, days("2006-01-02", time.Local))
	}
	if d, _, _ := strings.Cut(got["datetime"], "T"); !slices.Contains(days("2006-01-02", time.UTC), d) {
		t.Errorf("datetime %q doesn't hold the Gregorian UTC date of the call, one of %q", got["datetime"], days("2006-01-02", time.UTC))
	}
}

func TestAgentTransport(t *testing.T) {
	set := agentStore(t)
	t.Setenv("CLAUDE_CODE_CHILD_SESSION", "1")
	t.Setenv("CLAUDECODE", "1")
	for _, c := range []struct{ transport, want string }{
		{"cli", "memo/agent agent=claude-code,memo/agent capability.shell=true,memo/agent transport=cli"},
		{"mcp", "memo/agent agent=claude-code,memo/agent transport=mcp"},
	} {
		got := agentAttrs(set, store.Caller{Transport: c.transport}, "model")
		if got != c.want || len(set.Problems) > 0 {
			t.Errorf("%s: injected %q, want %q; problems %q", c.transport, got, c.want, details(set.Problems))
		}
	}
}

func TestAgentMCPMeta(t *testing.T) {
	set := agentStore(t)
	for _, c := range []struct{ meta, drop, want string }{
		{`{"io.modelcontextprotocol/clientInfo":{"name":"Cline","version":"4.1.26"}}`, "model",
			"memo/agent agent=cline,memo/agent transport=mcp"},
		{`{"x-codex-turn-metadata":{"turn":3,"model":"gpt-6.1-sol"},"io.modelcontextprotocol/clientInfo":{"name":"codex-mcp-client"}}`, "",
			"memo/agent agent=codex,memo/agent model.name=gpt-sol,memo/agent model.vendor=openai,memo/agent model.version=6.1,memo/agent model=gpt-6.1-sol,memo/agent transport=mcp"},
	} {
		got := agentAttrs(set, store.Caller{Transport: "mcp", MCPMeta: c.meta}, c.drop)
		if got != c.want || len(set.Problems) > 0 {
			t.Errorf("%s: injected %q, want %q; problems %q", c.meta, got, c.want, details(set.Problems))
		}
	}
}

// A fork sets markers of its parent, so a marker of its own wins over them.
func TestAgentMarkers(t *testing.T) {
	for _, c := range []struct {
		env  []string
		want string
	}{
		{[]string{"ANTIGRAVITY_AGENT=1", "ANTIGRAVITY_CONVERSATION_ID=c"}, "antigravity-cli"},
		{[]string{"PI_CODING_AGENT=true", "AI_AGENT=pi", "PI_SESSION_ID=s"}, "pi"},
		{[]string{"OMP_BASH_SESSION=t", "PI_SESSION_ID=s", "PI_TOOL_CALL_ID=c"}, "oh-my-pi"},
		{[]string{"OMP_BASH_SESSION=t", "PI_CODING_AGENT=true"}, "oh-my-pi"},
		{[]string{"PI_CODING_AGENT_DIR=/agent"}, ""},
		{[]string{"HERMES_AGENT=true", "AI_AGENT=hermes-agent"}, "hermes"},
		{[]string{"KILO_PID=4242", "KILO=1", "OPENCODE=1", "AGENT=1"}, "kilo-code"},
		{[]string{"KILO_PID=4242", "OPENCODE_SESSION_ID=ses_1"}, "kilo-code"},
		{[]string{"OPENCODE_SESSION_ID=ses_1", "OPENCODE=1", "AGENT=1"}, "opencode"},
		{[]string{"GROK_SESSION_ID=0190", "GROK_AGENT=1"}, "grok-build"},
		{[]string{"GROK_SESSION_ID=0190", "CURSOR_AGENT=1"}, "grok-build"},
		{[]string{"CURSOR_AGENT=1", "CURSOR_CONVERSATION_ID=c"}, "cursor"},
		{[]string{"COPILOT_AGENT_SESSION_ID=0190", "COPILOT_CLI=1"}, "copilot-cli"},
		{[]string{"OPENCLAW_SHELL=exec", "OPENCLAW_CLI=1"}, "openclaw"},
		{[]string{"OPENCLAW_SHELL=acp-client", "OPENCLAW_CLI=1"}, ""},
	} {
		set := agentStore(t)
		// Stop the ancestor search at the test, before it finds the real agent.
		t.Setenv("CLAUDE_PID", strconv.Itoa(os.Getpid()))
		for _, kv := range c.env {
			k, v, _ := strings.Cut(kv, "=")
			t.Setenv(k, v)
		}
		want := "memo/agent capability.shell=true,memo/agent transport=cli"
		if c.want != "" {
			want = "memo/agent agent=" + c.want + "," + want
		}
		got := agentAttrs(set, store.Caller{Transport: "cli"}, "model")
		if got != want || len(set.Problems) > 0 {
			t.Errorf("%q: injected %q, want %q; problems %q", c.env, got, want, details(set.Problems))
		}
	}
}

func TestAgentClientInfo(t *testing.T) {
	set := agentStore(t)
	for _, c := range []struct{ name, want string }{
		{"antigravity-client", "antigravity-cli"},
		{"pi", "pi"},
		{"omp-coding-agent", "oh-my-pi"},
		{"hermes-agent", "hermes"},
		{"kilo", "kilo-code"},
		{"opencode", "opencode"},
		{"grok-shell-memo", "grok-build"},
		{"cursor-vscode", "cursor"},
		{"Cursor", "cursor"},
		{"copilot-cli", "copilot-cli"},
		{"openclaw-bundle-mcp", "openclaw"},
	} {
		meta := `{"io.modelcontextprotocol/clientInfo":{"name":"` + c.name + `","version":"1.0.0"}}`
		want := "memo/agent agent=" + c.want + ",memo/agent transport=mcp"
		got := agentAttrs(set, store.Caller{Transport: "mcp", MCPMeta: meta}, "model")
		if got != want || len(set.Problems) > 0 {
			t.Errorf("%s: injected %q, want %q; problems %q", c.name, got, want, details(set.Problems))
		}
	}
}

// Claude Desktop serves Code and Cowork sessions from one MCP client
// pool: its client info gives a shell and no agent.
func TestAgentDesktopPool(t *testing.T) {
	set := agentStore(t)
	meta := `{"io.modelcontextprotocol/clientInfo":{"name":"local-agent-mode-memo","version":"1.0.0"}}`
	got := agentAttrs(set, store.Caller{Transport: "mcp", MCPMeta: meta}, "model")
	if !strings.Contains(got, "memo/agent capability.shell=true") || len(set.Problems) > 0 {
		t.Errorf("injected %q, want capability.shell=true; problems %q", got, details(set.Problems))
	}
	got = agentAttrs(set, store.Caller{Transport: "mcp", MCPMeta: `{"io.modelcontextprotocol/clientInfo":{"name":"claude-ai","version":"0.1.0"}}`}, "model")
	if strings.Contains(got, "capability.shell") {
		t.Errorf("claude-ai: injected %q, want no capability.shell", got)
	}
}

func agentStore(t *testing.T) *store.Set {
	t.Helper()
	for _, v := range []string{"CLAUDE_CODE_CHILD_SESSION", "CLAUDECODE", "CLAUDE_PID", "CODEX_THREAD_ID", "GEMINI_CLI", "OPENCODE_SESSION_ID", "CRUSH", "CLINE_ACTIVE", "ROO_ACTIVE", "ANTIGRAVITY_AGENT", "KILO_PID", "OMP_BASH_SESSION", "PI_CODING_AGENT", "HERMES_AGENT", "GROK_SESSION_ID", "CURSOR_AGENT", "COPILOT_AGENT_SESSION_ID", "OPENCLAW_SHELL"} {
		t.Setenv(v, "")
	}
	src, _ := agentmemos.Store("agent")
	s, problems := txtar.Decode(src, "agent")
	return store.Load([]*store.Store{s}, problems)
}

// An ancestor of the test may be an agent that names a model, hence drop.
func agentAttrs(set *store.Set, c store.Caller, drop string) string {
	var got []string
	for _, a := range attrs(set.Inject(context.Background(), c)) {
		if drop == "" || !strings.HasPrefix(strings.TrimPrefix(a, "memo/agent "), drop) {
			got = append(got, a)
		}
	}
	slices.Sort(got)
	return strings.Join(got, ",")
}

func TestAgentModel(t *testing.T) {
	src, _ := agentmemos.Store("agent")
	s, _ := txtar.Decode(src, "agent")
	dir := t.TempDir()
	prog, args := filepath.Join(dir, "model"), []string{}
	if runtime.GOOS == "windows" {
		prog, args = "powershell", []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(dir, "model.ps1")}
	}
	for name, text := range s.Programs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ id, want string }{
		{"claude-opus-5-5", "model=claude-opus-5.5,model.vendor=anthropic,model.name=opus,model.version=5.5"},
		{"claude-opus-5-5[1m]", "model=claude-opus-5.5,model.vendor=anthropic,model.name=opus,model.version=5.5"},
		{"claude-sonnet-4-20250514", "model=claude-sonnet-4-20250514,model.vendor=anthropic,model.name=sonnet,model.version=4+20250514"},
		{"claude-sonnet-4-5-20250929", "model=claude-sonnet-4.5-20250929,model.vendor=anthropic,model.name=sonnet,model.version=4.5+20250929"},
		{"claude-3-5-sonnet-20241022", "model=claude-3.5-sonnet-20241022,model.vendor=anthropic,model.name=sonnet,model.version=3.5+20241022"},
		{"claude-3-haiku", "model=claude-3-haiku,model.vendor=anthropic,model.name=haiku,model.version=3"},
		{"sonnet[1m]", "model.vendor=anthropic,model.name=sonnet"},
		{"us.anthropic.claude-opus-5-5-v1:0", "model=claude-opus-5.5,model.vendor=anthropic,model.name=opus,model.version=5.5"},
		{"anthropic/claude-haiku-5-5", "model=claude-haiku-5.5,model.vendor=anthropic,model.name=haiku,model.version=5.5"},
		{"gpt-6.1-sol", "model=gpt-6.1-sol,model.vendor=openai,model.name=gpt-sol,model.version=6.1"},
		{"gpt-4o-2024-08-06", "model=gpt-4o-2024-08-06,model.vendor=openai,model.name=gpt,model.version=4o+2024-08-06"},
		{"o4-mini", "model=o4-mini,model.vendor=openai,model.name=o4-mini"},
		{"gpt-realtime-2.1-mini", "model=gpt-realtime-2.1-mini,model.vendor=openai,model.name=gpt-realtime-mini,model.version=2.1"},
		{"gemini-3.1-pro-preview", "model=gemini-3.1-pro-preview,model.vendor=google,model.name=gemini-pro,model.version=3.1-preview"},
		{"gemini-2.5-flash-preview-09-2025", "model=gemini-2.5-flash-preview-09-2025,model.vendor=google,model.name=gemini-flash,model.version=2.5-preview+09-2025"},
		{"llama-4", "model=llama-4"},
		{"", ""},
	} {
		out, err := exec.Command(prog, append(args, c.id)...).Output()
		got := strings.Join(strings.Fields(string(out)), ",")
		if err != nil || got != c.want {
			t.Errorf("%q: got %q, want %q (%v)", c.id, got, c.want, err)
		}
	}
}

func TestSessionOrigin(t *testing.T) {
	src, _ := agentmemos.Store("session")
	s, problems := txtar.Decode(src, "session")
	set := store.Load([]*store.Store{s}, problems)
	originOf := func(c store.Caller) string {
		t.Helper()
		got := strings.Join(attrs(set.Inject(t.Context(), c)), ",")
		if len(set.Problems) > 0 {
			t.Errorf("problems %q", details(set.Problems))
		}
		return strings.TrimPrefix(got, "memo/session session.origin=")
	}
	origin := func() string { t.Helper(); return originOf(store.Caller{Transport: "cli"}) }
	// CLAUDE_PID=1 keeps the injector from reading the environment of an
	// agent the test runs under.
	t.Setenv("PASEO_AGENT_ID", "")
	t.Setenv("CODEX_THREAD_ID", "")
	t.Setenv("CODEX_SESSION_ID", "")
	t.Setenv("MEMO_CLAUDE_SUBAGENT", "")
	t.Setenv("CLAUDE_PID", "1")
	for _, c := range []struct{ entry, launched, want string }{
		{"", "", "manual"},
		{"cli", "", "manual"},
		{"claude-desktop", ",", "manual"},
		{"sdk-cli", "", "program"},
		{"sdk-cli", "a8f0", "agent"},
	} {
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", c.entry)
		t.Setenv("CLAUDE_CODE_LAUNCHED_BY_SESSION_IDS", c.launched)
		if got := origin(); got != c.want {
			t.Errorf("entrypoint %q, launched by %q: %s, want %s", c.entry, c.launched, got, c.want)
		}
	}
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "")
	t.Setenv("CLAUDE_CODE_LAUNCHED_BY_SESSION_IDS", "")
	if runtime.GOOS == "linux" {
		claude := exec.Command("sleep", "30")
		claude.Env = []string{"CLAUDE_CODE_LAUNCHED_BY_SESSION_IDS=a8f0"}
		if err := claude.Start(); err != nil {
			t.Fatal(err)
		}
		defer claude.Process.Kill()
		t.Setenv("CLAUDE_PID", fmt.Sprint(claude.Process.Pid))
		if got := origin(); got != "agent" {
			t.Errorf("launched by a8f0 in the environment of claude: %s, want agent", got)
		}
	}
	// Codex: a thread that another thread started has a thread ID of its
	// own under the session ID of the root thread. The markers of Claude
	// Code come first.
	codexMeta := `{"io.modelcontextprotocol/clientInfo":{"name":"%s"},"sessionId":"t-1","threadId":"%s"}`
	t.Setenv("CLAUDE_PID", "1")
	for _, c := range []struct {
		env  []string
		meta string
		want string
	}{
		{[]string{"CODEX_THREAD_ID=t-1", "CODEX_SESSION_ID=t-1"}, "", "manual"},
		{[]string{"CODEX_THREAD_ID=t-2", "CODEX_SESSION_ID=t-1"}, "", "agent"},
		{[]string{"CODEX_THREAD_ID=t-2"}, "", "manual"},
		{[]string{"CODEX_THREAD_ID=t-2", "CODEX_SESSION_ID=t-1", "CLAUDECODE=1"}, "", "manual"},
		{[]string{"CODEX_THREAD_ID=t-2", "CODEX_SESSION_ID=t-1", "CLAUDE_CODE_CHILD_SESSION=1", "CLAUDE_CODE_ENTRYPOINT=sdk-cli"}, "", "program"},
		{nil, fmt.Sprintf(codexMeta, "codex-mcp-client", "t-2"), "agent"},
		{nil, fmt.Sprintf(codexMeta, "codex-mcp-client", "t-1"), "manual"},
		{nil, fmt.Sprintf(codexMeta, "other", "t-2"), "manual"},
		{[]string{"CODEX_THREAD_ID=t-2", "CODEX_SESSION_ID=t-1"}, fmt.Sprintf(codexMeta, "codex-mcp-client", "t-1"), "manual"},
	} {
		for _, v := range []string{"CODEX_THREAD_ID", "CODEX_SESSION_ID", "CLAUDECODE", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_ENTRYPOINT"} {
			t.Setenv(v, "")
		}
		for _, kv := range c.env {
			k, v, _ := strings.Cut(kv, "=")
			t.Setenv(k, v)
		}
		caller := store.Caller{Transport: "cli"}
		if c.meta != "" {
			caller = store.Caller{Transport: "mcp", MCPMeta: c.meta}
		}
		if got := originOf(caller); got != c.want {
			t.Errorf("%q, meta %s: %s, want %s", c.env, c.meta, got, c.want)
		}
	}
	t.Setenv("CODEX_THREAD_ID", "")
	t.Setenv("CODEX_SESSION_ID", "")
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("PASEO_AGENT_ID", "b-1")
	if err := os.WriteFile(filepath.Join(dir, "memo-session-origin-b-1"), []byte("schedule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ thread, want string }{
		{"t-1", "schedule"}, {"t-2", "agent"}, {"", "schedule"},
	} {
		t.Setenv("CODEX_SESSION_ID", "t-1")
		t.Setenv("CODEX_THREAD_ID", c.thread)
		if got := origin(); got != c.want {
			t.Errorf("Paseo CLI thread %q: %s, want %s", c.thread, got, c.want)
		}
		meta := fmt.Sprintf(codexMeta, "codex-mcp-client", c.thread)
		if got := originOf(store.Caller{Transport: "mcp", MCPMeta: meta}); got != c.want {
			t.Errorf("Paseo MCP thread %q: %s, want %s", c.thread, got, c.want)
		}
	}
	t.Setenv("CODEX_THREAD_ID", "")
	t.Setenv("CODEX_SESSION_ID", "")
	t.Setenv("MEMO_CLAUDE_SUBAGENT", "1")
	if got := origin(); got != "agent" {
		t.Errorf("Claude subagent in Paseo: %s, want agent", got)
	}
	t.Setenv("MEMO_CLAUDE_SUBAGENT", "")
	if got := origin(); got != "schedule" {
		t.Errorf("Paseo parent after subagent: %s, want schedule", got)
	}
	if runtime.GOOS == "windows" {
		return
	}
	paseo := filepath.Join(dir, "paseo")
	t.Setenv("PASEO_CLI", paseo)
	for _, c := range []struct{ labels, want string }{
		{`{"paseo.parent-agent-id": "a-1", "paseo.open-agent-tab.c1": "true"}`, "agent"},
		{`{"paseo.schedule-run": "1"}`, "schedule"},
		{`{"source": "claude"}`, "imported"},
		{`{"some-plugin.nodeId": "x"}`, "plugin"},
		{`{"paseo.open-agent-tab.c1": "false"}`, "manual"},
		{`{}`, "manual"},
		{`null`, "unknown"},
	} {
		list := `[{"id": "a-1", "labels": {"paseo.parent-agent-id": "b-1"}}, {"id": "b-1", "labels": ` + c.labels + `}]`
		if err := os.WriteFile(paseo, []byte("#!/bin/sh\ncat <<'EOF'\n"+list+"\nEOF\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		os.Remove(filepath.Join(dir, "memo-session-origin-b-1"))
		if got := origin(); got != c.want {
			t.Errorf("labels %s: %s, want %s", c.labels, got, c.want)
		}
		if _, err := os.Stat(filepath.Join(dir, "memo-session-origin-b-1")); (err == nil) != (c.want != "unknown") {
			t.Errorf("labels %s: cached %v", c.labels, err == nil)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "memo-session-origin-b-1"), []byte("schedule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := origin(); got != "schedule" {
		t.Errorf("cached schedule: %s", got)
	}
	// PASEO_CLI unset: the injector runs the paseo on PATH
	t.Setenv("PASEO_CLI", "")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PASEO_AGENT_ID", "b-2")
	if err := os.WriteFile(paseo, []byte("#!/bin/sh\necho '[{\"id\": \"b-2\", \"labels\": {\"paseo.schedule-id\": \"s\"}}]'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := origin(); got != "schedule" {
		t.Errorf("paseo on PATH: %s, want schedule", got)
	}
}
