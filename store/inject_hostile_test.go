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
	injectorFailures(t, true, false)
}

// The same for an injector killed by a signal: it has no exit status, so
// its failure names the signal.
func TestInjectorKilledBySignal(t *testing.T) {
	injectorFailures(t, false, true)
}

// The same, without children left running or signals.
func TestInjectorFailureReasons(t *testing.T) {
	injectorFailures(t, false, false)
}

// injectorFailures runs every script of zero to two attributes, a child
// left running when children allows, and an ending. Concurrent Inject
// calls in one process can fail in memo itself: a fork in one call
// inherits a program file another call still has open for writing, and
// the exec of that file fails with "text file busy". Until that is
// fixed the subtests run one after another; then they go parallel.
func injectorFailures(t *testing.T, children, signals bool) {
	defer func(d time.Duration) { store.InjectTimeout = d }(store.InjectTimeout)
	// With children, the default limit: it must outlast the second
	// exec.Cmd.WaitDelay gives a child to let go of standard output, with
	// room for a loaded builder.
	if !children {
		store.InjectTimeout = 200 * time.Millisecond
	}
	ends := []string{"exit 0", "exit 1", "exit 7", "exec sleep 3"}
	if children {
		ends = []string{"exit 0", "exit 1"}
	}
	if signals {
		ends = append(ends, "kill -KILL $$", "kill -TERM $$")
	}
	for n := range 3 {
		for _, child := range []bool{false, true} {
			if child && !children {
				continue
			}
			for _, end := range ends {
				var sh []string
				var want []string
				for i := range n {
					sh = append(sh, fmt.Sprintf("echo a=%d", i))
					want = append(want, fmt.Sprintf("s a=%d", i))
				}
				if child {
					sh = append(sh, "sleep 4 &")
				}
				sh = append(sh, end)
				t.Run(strings.Join(sh, "; "), func(t *testing.T) {
					s := script(t, strings.Join(sh, "\n"), "a", "string")
					set := store.Load([]*store.Store{s}, nil)
					got := attrs(set.Inject(store.Caller{}))
					problems := details(set.Problems)
					switch end {
					case "exit 0":
						if !slices.Equal(got, want) || len(problems) > 0 {
							t.Fatalf("%q: injected %q with problems %q, want %q", sh, got, problems, want)
						}
					default:
						why := map[string]string{"exit 1": "exited with status 1", "exit 7": "exited with status 7", "exec sleep 3": "ran past the time limit", "kill -KILL $$": "killed", "kill -TERM $$": "terminated"}[end]
						if len(got) > 0 || len(problems) != 1 || !strings.Contains(problems[0], why) || strings.Contains(problems[0], "can't start") || strings.Contains(problems[0], "status -1") {
							t.Fatalf("%q: injected %q with problems %q, want one failure that says %q", sh, got, problems, why)
						}
					}
				})
			}
		}
	}
}

// An injector that floods standard output costs bounded memory: what it
// writes past a bound is dropped and reported, not held, also in the
// detail of an `injector` problem.
func TestInjectorOutputBounded(t *testing.T) {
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
	defer func(d time.Duration) { store.InjectTimeout = d }(store.InjectTimeout)
	store.InjectTimeout = 200 * time.Millisecond
	// The child holds standard output, or doesn't.
	for held, redirect := range map[string]string{"held": "", "redirected": " >/dev/null 2>&1"} {
		for _, end := range []string{"exec sleep 30", "sleep 30"} {
			t.Run(end+" "+held, func(t *testing.T) {
				pidfile := filepath.Join(t.TempDir(), "pid")
				sh := fmt.Sprintf("sleep 30%s & echo $! >%s\n%s", redirect, pidfile, end)
				s := script(t, sh, "a", "string")
				store.Load([]*store.Store{s}, nil).Inject(store.Caller{})
				b, err := os.ReadFile(pidfile)
				if err != nil {
					t.Fatal(err)
				}
				pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
				if err != nil {
					t.Fatal(err)
				}
				// The kill is delivered, and the orphan reaped, shortly after.
				running := func() bool {
					p, err := os.FindProcess(pid)
					return err == nil && p.Signal(syscall.Signal(0)) == nil
				}
				for i := 0; i < 100 && running(); i++ {
					time.Sleep(10 * time.Millisecond)
				}
				if p, _ := os.FindProcess(pid); running() {
					p.Kill()
					t.Fatalf("%q: process %d still runs after Inject returns", sh, pid)
				}
			})
		}
	}
}
