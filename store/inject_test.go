package store_test

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// script is a store whose default injector is the script x.
func script(t *testing.T, sh string, types ...string) *store.Store {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	s := typed("s", types...)
	s.Injectors = map[string]store.Injector{"default": {Argv: []string{"x", "arg 1"}, Loc: store.Loc{Line: 3}}}
	s.Scripts = map[string]string{"x": "#!/bin/sh\n" + sh + "\n"}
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

func TestInjectStdout(t *testing.T) {
	s := script(t, `printf 'a=1\n\n  \t\nbad\n!x=1\n@e=1\nu=1\na=2\r\nb==c\na=3'`, "a", "string", "b", "string")
	set := store.Load([]*store.Store{s}, nil)
	got := attrs(set.Inject(store.Caller{}))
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
	if got := attrs(set.Inject(store.Caller{})); !slices.Equal(got, []string{"s a=1"}) {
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
		if got := attrs(set.Inject(store.Caller{})); !slices.Equal(got, []string{"s a=static"}) {
			t.Errorf("%s: injected %q, want only the static value", c.sh, got)
		}
		if got := details(set.Problems); !slices.Equal(got, []string{"injector: s default:3: " + c.why}) {
			t.Errorf("%s: problems %q", c.sh, got)
		}
	}
	s := script(t, "", "a", "string")
	s.Injectors["default"] = store.Injector{Argv: []string{"memo-test-no-such-program"}}
	set := store.Load([]*store.Store{s}, nil)
	set.Inject(store.Caller{})
	if got := details(set.Problems); len(got) != 1 || !strings.HasPrefix(got[0], "injector: s default: can't start: ") {
		t.Errorf("problems %q", got)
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
		for _, a := range store.Load([]*store.Store{s}, nil).Inject(c.caller) {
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

// Every store's attributes are returned, the last claimant's marked.
func TestInjectLast(t *testing.T) {
	a, b := typed("a", "x", "string"), typed("b", "x", "string")
	a.Static = []store.Static{{Attr: ql.Attr{Name: "x", Value: "1"}}}
	b.Static = []store.Static{{Attr: ql.Attr{Name: "x", Value: "2"}}}
	inj := store.Load([]*store.Store{a, b}, nil).Inject(store.Caller{})
	if len(inj) != 2 || inj[0].Last || !inj[1].Last {
		t.Errorf("injected %+v", inj)
	}
}
