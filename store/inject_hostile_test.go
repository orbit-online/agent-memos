package store_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/store"
)

// An injector fails only as Injectors 6 says, and its failure says why:
// a status other than zero, the time limit, or a program that can't
// start. One that exits with status 0 in time injects what it wrote,
// also when a child it leaves running still holds its standard output.
func TestInjectorFailsOnlyAsInjectors6Says(t *testing.T) {
	t.Skip(`an injector that exits 0 within its time limit but leaves a child holding stdout fails as "can't start: exec: WaitDelay expired before I/O complete"; minimal input script "sleep 4 & exit 0"`)
	injectorFailures(t, true, false)
}

// The same for an injector killed by a signal: it has no exit status, so
// its failure names the signal.
func TestInjectorKilledBySignal(t *testing.T) {
	t.Skip(`an injector killed by a signal is reported as "exited with status -1"; minimal input script "kill -TERM $$"`)
	injectorFailures(t, false, true)
}

// The same, without children left running or signals.
func TestInjectorFailureReasons(t *testing.T) {
	injectorFailures(t, false, false)
}

func injectorFailures(t *testing.T, children, signals bool) {
	defer func(d time.Duration) { store.InjectTimeout = d }(store.InjectTimeout)
	// Longer than the second exec.Cmd.WaitDelay gives a child to let go
	// of standard output, as the default 5 seconds is.
	store.InjectTimeout = 200 * time.Millisecond
	if children {
		store.InjectTimeout = 2 * time.Second
	}
	rapid.Check(t, func(r *rapid.T) {
		var sh []string
		var want []string
		for i := range rapid.IntRange(0, 2).Draw(r, "attrs") {
			sh = append(sh, fmt.Sprintf("echo a=%d", i))
			want = append(want, fmt.Sprintf("s a=%d", i))
		}
		if children && rapid.Bool().Draw(r, "child") {
			sh = append(sh, "sleep 4 &")
		}
		ends := []string{"exit 0", "exit 1", "exit 7", "exec sleep 3"}
		if children {
			ends = []string{"exit 0", "exit 1"}
		}
		if signals {
			ends = append(ends, "kill -KILL $$", "kill -TERM $$")
		}
		end := rapid.SampledFrom(ends).Draw(r, "end")
		sh = append(sh, end)
		s := script(t, strings.Join(sh, "\n"), "a", "string")
		set := store.Load([]*store.Store{s}, nil)
		got := attrs(set.Inject(store.Caller{}))
		problems := details(set.Problems)
		switch end {
		case "exit 0":
			if !slices.Equal(got, want) || len(problems) > 0 {
				r.Fatalf("%q: injected %q with problems %q, want %q", sh, got, problems, want)
			}
		default:
			why := map[string]string{"exit 1": "exited with status 1", "exit 7": "exited with status 7", "exec sleep 3": "ran past the time limit", "kill -KILL $$": "killed", "kill -TERM $$": "terminated"}[end]
			if len(got) > 0 || len(problems) != 1 || !strings.Contains(problems[0], why) || strings.Contains(problems[0], "can't start") || strings.Contains(problems[0], "status -1") {
				r.Fatalf("%q: injected %q with problems %q, want one failure that says %q", sh, got, problems, why)
			}
		}
	})
}

// An injector that floods standard output costs bounded memory: what it
// writes past a bound is dropped and reported, not held, also in the
// detail of an `injector` problem.
func TestInjectorOutputBounded(t *testing.T) {
	t.Skip(`injector output is held whole; minimal input script "yes a=1 | head -c 268435456" allocates 42 GB in 93 s`)
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	const bound = 64 << 20
	defer func(d time.Duration) { store.InjectTimeout = d }(store.InjectTimeout)
	store.InjectTimeout = 2 * time.Second
	rapid.Check(t, func(r *rapid.T) {
		size := rapid.SampledFrom([]int{1 << 28, 1 << 29}).Draw(r, "size")
		// One long line that isn't an attribute, or many that are.
		sh := rapid.SampledFrom([]string{
			fmt.Sprintf(`head -c %d /dev/zero | tr '\0' a`, size),
			fmt.Sprintf(`yes a=1 | head -c %d`, size),
			fmt.Sprintf(`head -c %d /dev/zero | tr '\0' a >&2`, size),
		}).Draw(r, "script")
		s := script(t, sh, "a", "string")
		set := store.Load([]*store.Store{s}, nil)
		var m0, m1 runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m0)
		inj := set.Inject(store.Caller{})
		runtime.ReadMemStats(&m1)
		if alloc := m1.TotalAlloc - m0.TotalAlloc; alloc > 4*bound {
			r.Fatalf("%s: %d MB allocated", sh, alloc>>20)
		}
		held := 0
		for _, a := range inj {
			held += len(a.Name) + len(a.Value)
		}
		for _, p := range set.Problems {
			held += len(p.Detail())
		}
		if held > bound {
			r.Fatalf("%s: %d MB held in attributes and problems", sh, held>>20)
		}
		if len(set.Problems) == 0 {
			r.Fatalf("%s: no problem reported", sh)
		}
	})
}

// An injector that runs past its time limit leaves nothing running: the
// processes it started end with it, so a call that runs injectors, which
// the MCP transport makes for every tool call, doesn't pile them up.
func TestInjectorLeavesNothingRunning(t *testing.T) {
	t.Skip(`only the injector's own process is killed at the time limit; minimal input script "sleep 30 >/dev/null 2>&1 & echo $! >PIDFILE; sleep 30" leaves the first sleep running`)
	defer func(d time.Duration) { store.InjectTimeout = d }(store.InjectTimeout)
	store.InjectTimeout = 200 * time.Millisecond
	dir := t.TempDir()
	rapid.Check(t, func(r *rapid.T) {
		pidfile := filepath.Join(dir, "pid")
		os.Remove(pidfile)
		// The child holds standard output, or doesn't.
		redirect := rapid.SampledFrom([]string{"", " >/dev/null 2>&1"}).Draw(r, "redirect")
		end := rapid.SampledFrom([]string{"exec sleep 30", "sleep 30"}).Draw(r, "end")
		sh := fmt.Sprintf("sleep 30%s & echo $! >%s\n%s", redirect, pidfile, end)
		s := script(t, sh, "a", "string")
		store.Load([]*store.Store{s}, nil).Inject(store.Caller{})
		b, err := os.ReadFile(pidfile)
		if err != nil {
			r.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			r.Fatal(err)
		}
		if p, err := os.FindProcess(pid); err == nil && p.Signal(syscall.Signal(0)) == nil {
			p.Kill()
			r.Fatalf("%q: process %d still runs after Inject returns", sh, pid)
		}
	})
}
