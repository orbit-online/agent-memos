package transport

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/orbit-online/agent-memos/internal/ql"
)

// An embedded store takes its place in store order: base, named first,
// types and injects date, so the file's filter on it covers; a name memo
// ships no store for is a read problem.
func TestEmbed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.memo")
	file := "-- store/properties --\nversion=1.0\nname=a.memo\n-- a/pragmas --\nfilter=date>=2000-01-01 topic=x\n-- a/instructions --\nSince 2000.\n"
	if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "OK\n\nSCOPE: date>=2000-01-01 topic=x\nSince 2000.\n"
	if got := string(New(Setup{Stores: []string{Embed + "base", path}}).Get(t.Context(), []byte("topic=x"))); got != want {
		t.Errorf("get %q, want %q", got, want)
	}
	want = "BROKEN: read: embed:nope: memo ships no store nope\n"
	if got := string(New(Setup{Stores: []string{Embed + "nope"}}).Get(t.Context(), nil)); !strings.HasPrefix(got, want) {
		t.Errorf("get %q, want it to start with %q", got, want)
	}
}

func TestDuplicateStore(t *testing.T) {
	dir := t.TempDir()
	write := func(file, text string) string {
		p := filepath.Join(dir, file)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	path := func(file, name string) string {
		return write(file, "-- store/properties --\nversion=1.0\nname="+name+"\n")
	}
	a, b, c := path("a.memo", "t/dup"), path("b.memo", "t/dup"), path("c.memo", "t/dup")
	base := path("base.memo", "memo/base")
	// A file listed again is decoded once; two files of one name each have
	// their problems.
	bad := "-- store/properties --\nversion=1.0\nname=t/dup\n-- bad --\n"
	p, q := write("p.memo", bad), write("q.memo", bad)
	entry := "error: entry: t/dup bad:4: names no section\n"
	for _, tc := range []struct {
		stores []string
		want   string
	}{
		{[]string{a, b}, "error: duplicate-store: " + a + " store/properties:1: store t/dup is loaded again later, from " + b + "\n"},
		{[]string{a, b, c}, "error: duplicate-store: " + a + " store/properties:1: store t/dup is loaded again later, from " + c + "\n" +
			"error: duplicate-store: " + b + " store/properties:1: store t/dup is loaded again later, from " + c + "\n"},
		{[]string{a, a}, "error: duplicate-store: " + a + " store/properties:1: store t/dup is listed more than once\n"},
		{[]string{base, Embed + "base"}, "error: duplicate-store: " + base + " store/properties:1: store memo/base is loaded again later, from embed:base\n"},
		{[]string{Embed + "base", Embed + "base"}, "error: duplicate-store: embed:base store/properties:1: store memo/base is listed more than once\n"},
		{[]string{p, p}, entry + "error: duplicate-store: " + p + " store/properties:1: store t/dup is listed more than once\n"},
		{[]string{p, q}, entry + entry + "error: duplicate-store: " + p + " store/properties:1: store t/dup is loaded again later, from " + q + "\n"},
	} {
		ps, _ := New(Setup{Stores: tc.stores}).Findings(t.Context(), false, "")
		if got := Text.Lines("error", ps); string(got) != tc.want {
			t.Errorf("check %q:\n%s\nwant:\n%s", tc.stores, got, tc.want)
		}
	}
}

// The stores memo ships load and lint clean together, and embed:docs
// answers a section of the docs by doc=PAGE/ANCHOR.
func TestBuiltin(t *testing.T) {
	s := New(Setup{Stores: Builtin})
	if ps, _ := s.Findings(t.Context(), false, ""); len(ps) > 0 {
		t.Errorf("check:\n%s", Text.Lines("error", ps))
	}
	if ws, _ := s.Findings(t.Context(), true, ""); len(ws) > 0 {
		t.Errorf("lint:\n%s", Text.Lines("warning", ws))
	}
	const scope = "OK\n\nSCOPE: doc=cli/memo-lint\n"
	got := string(s.Get(t.Context(), []byte("doc=cli/memo-lint")))
	body, ok := strings.CutPrefix(got, scope)
	if !ok || !strings.Contains(body, "memo lint") {
		t.Errorf("get doc=cli/memo-lint %q, want %q followed by the command reference", got, scope)
	}
}

// Directives ignore the warnings of both linters, never a problem: a
// problem's name names no warning.
func TestLintIgnore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.memo")
	src := "\xef\xbb\xbf\n" +
		"# lint-ignore-file bom,store\n" + // 2
		"-- store/properties --\n" +
		"version=1.0\n" +
		"name=a.memo\n" +
		"colour=blue\n" + // 6
		"-- a/pragmas --\n" +
		"# lint-ignore-memo undocumented,no-filter\n" + // 8
		"filter=topic=x\n" +
		"-- a/instructions --\n" +
		"A.\n" +
		"-- b/instructions --\n" + // 12
		"B.\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := Service{Setup: Setup{Stores: []string{path}}, Env: ql.NewEnv(nil, "/home/u")}
	ps, _ := svc.Findings(t.Context(), false, "")
	if report := Text.Lines("error", ps); !strings.Contains(string(report), "error: store: a.memo store/properties:6: unknown key colour") {
		t.Errorf("check %q, want the store problem", report)
	}
	var got []string
	ws, _ := svc.Findings(t.Context(), true, "")
	for _, w := range ws {
		got = append(got, fmt.Sprintf("%s %d %s", w.Name, w.Line, w.Msg))
	}
	want := []string{
		"no-filter 12 the memo has no filter, so it never matches",
		"unused-ignore 2 store names no warning",
		"unused-ignore 8 lint-ignore-memo no-filter ignores no warning",
	}
	if !slices.Equal(got, want) {
		t.Errorf("warnings\n%q\nwant\n%q", got, want)
	}
}

// injectorStore is a store whose injector reports the call's transport
// and whether its _meta holds k=v.
func injectorStore(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	path := filepath.Join(t.TempDir(), "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a.memo\n-- store/types --\ntransport=string\nmeta=string\n" +
		"-- store/values/dynamic --\ndefault=x\n-- store/bin/x --\n#!/bin/sh\necho \"transport=$MEMO_TRANSPORT\"\n" +
		"case \"$MEMO_MCP_META\" in *'\"k\":\"v\"'*) echo meta=yes;; esac\n" +
		"-- cli/pragmas --\nfilter=transport=cli\n-- cli/instructions --\nCLI.\n" +
		"-- mcp/pragmas --\nfilter=transport=mcp\n-- mcp/instructions --\nMCP.\n" +
		"-- meta/pragmas --\nfilter=meta=yes\n-- meta/instructions --\nMeta.\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLITransport(t *testing.T) {
	got := string(New(Setup{Stores: []string{injectorStore(t)}}).Get(t.Context(), nil))
	if !strings.Contains(got, "CLI.") || strings.Contains(got, "MCP.") || strings.Contains(got, "Meta.") {
		t.Errorf("get %q, want only the CLI memo", got)
	}
}

// The MCP server reads the config once per call, so a store file a glob of
// the config matches only later is loaded by the next call.
func TestMCPReadsConfigOncePerCall(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(config, []byte("stores:\n- "+filepath.ToSlash(dir)+"/*.memo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	memo := func(name string) {
		src := "-- store/properties --\nversion=1.0\nname=" + name + "\n-- " + name + "/pragmas --\nfilter=topic=x\n-- " + name + "/instructions --\nFrom " + name + ".\n"
		if err := os.WriteFile(filepath.Join(dir, name+".memo"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	memo("a")
	var reads atomic.Int32
	cs := mcpSetupSession(t, New(Setup{}), func() Setup { reads.Add(1); return Stores(nil, config) })
	once := func(tool string, args map[string]any) string {
		t.Helper()
		reads.Store(0)
		out, isErr := call(t, cs, tool, args)
		if isErr {
			t.Errorf("%s: %s", tool, out)
		}
		if n := reads.Load(); n != 1 {
			t.Errorf("%s read the config %d times, want 1", tool, n)
		}
		return out
	}
	if got, want := once("get", map[string]any{"notification": "topic=x"}), "OK\n\nSCOPE: topic=x\nFrom a.\n"; got != want {
		t.Errorf("get %q, want %q", got, want)
	}
	memo("b")
	if got, want := once("get", map[string]any{"notification": "topic=x"}), "OK\n\nSCOPE: topic=x\nFrom a.\n\nFrom b.\n"; got != want {
		t.Errorf("get after adding b %q, want %q", got, want)
	}
	once("show", map[string]any{"store": "a"})
	once("write_memo", map[string]any{"store": "a", "memo": "c", "instructions": "C."})
}

// A call sees one config: write_memo finds its store though the config drops
// it during the call.
func TestMCPCallSeesOneConfig(t *testing.T) {
	path := writeStore(t, "-- store/properties --\nversion=1.0\nname=a\n")
	missing := filepath.Join(t.TempDir(), "missing.memo")
	var reads atomic.Int32
	cs := mcpSetupSession(t, New(Setup{}), func() Setup {
		if reads.Add(1) <= 2 {
			return Setup{Stores: []string{path}}
		}
		return Setup{Stores: []string{missing}}
	})
	if out, isErr := call(t, cs, "write_memo", map[string]any{"store": "a", "memo": "m", "instructions": "M."}); isErr {
		t.Errorf("write_memo: %s", out)
	}
	if out, _ := call(t, cs, "check", map[string]any{}); !strings.Contains(out, filepath.Base(missing)) {
		t.Errorf("check after the change %s, want the problem of %s", out, missing)
	}
}

// An edit that adds a static value that doesn't fit its type is refused:
// the problem `injected` belongs to every call, not to the stores.
func TestEditRefusesInjected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.memo")
	src := "-- store/properties --\nversion=1.0\nname=s\n-- store/types --\npriority=number\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	static := []Item{{Key: "priority", Value: "high"}}
	if _, err := New(Setup{Stores: []string{path}}).SetStore(path, "", StoreEdit{Static: &static}); err == nil || !strings.Contains(err.Error(), "injected: s store/values/static:7: priority=high doesn't fit the type number") {
		t.Errorf("set_store with priority=high: %v, want it refused for injected", err)
	}
	if got, _ := os.ReadFile(path); string(got) != src {
		t.Errorf("the store changed:\n%s", got)
	}
}

// With NoInjectors, check runs no injector and reports none of its
// problems; without it, the injector runs and its failure is reported.
func TestNoInjectors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the injector is a shell script")
	}
	dir := t.TempDir()
	ran, path := filepath.Join(dir, "ran"), filepath.Join(dir, "a.memo")
	file := "-- store/properties --\nversion=1.0\nname=a.memo\n-- store/values/dynamic --\ndefault=x\n" +
		"-- store/bin/x --\n#!/bin/sh\n: >'" + ran + "'\nexit 3\n"
	if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := New(Setup{Stores: []string{path}})
	svc.NoInjectors = true
	ps, _ := svc.Findings(t.Context(), false, "")
	if _, err := os.Stat(ran); len(ps) > 0 || err == nil {
		t.Fatalf("without injectors: ran %v, problems:\n%s", err == nil, Text.Lines("error", ps))
	}
	svc.NoInjectors = false
	ps, _ = svc.Findings(t.Context(), false, "")
	if _, err := os.Stat(ran); len(ps) != 1 || ps[0].Name != "injector" || err != nil {
		t.Fatalf("with injectors: ran %v, problems:\n%s", err == nil, Text.Lines("error", ps))
	}
}
