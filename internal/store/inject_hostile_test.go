package store_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/store"
)

// Covers an injector that exits with status 0 in time while a child it
// leaves running still holds its standard output.
func TestInjectorFailsOnlyAsInjectors6Says(t *testing.T) {
	injectorFailures(t, true)
}

// Covers exit statuses, the time limit and an injector killed by a signal,
// without children left running.
func TestInjectorKilledBySignal(t *testing.T) {
	injectorFailures(t, false)
}

func injectorFailures(t *testing.T, children bool) {
	// Restored in a cleanup: a deferred call would run before the parallel
	// subtests do.
	d := store.InjectTimeout
	t.Cleanup(func() { store.InjectTimeout = d })
	// With children, the default limit: it must outlast the second
	// exec.Cmd.WaitDelay gives a child to let go of standard output, with
	// room for a loaded builder.
	if !children {
		store.InjectTimeout = 200 * time.Millisecond
	}
	ends := []string{"exit 0", "exit 1", "exit 7", "exec sleep 3", "kill -KILL $$", "kill -TERM $$"}
	if children {
		ends = []string{"exit 0", "exit 1"}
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
					t.Parallel()
					s := script(t, strings.Join(sh, "\n"), "a", "string")
					set := store.Load([]*store.Store{s}, nil)
					got := attrs(set.Inject(t.Context(), store.Caller{}))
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

// Concurrent Inject calls in one process, as `memo mcp` makes, all
// start their programs: none finds its program file held open for writing
// by the child of another call ("text file busy").
func TestInjectConcurrently(t *testing.T) {
	// A store of its own for each Load, which changes the stores it loads.
	stores := make([]*store.Store, 16*20)
	for i := range stores {
		stores[i] = script(t, "echo a=1", "a", "string")
	}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			for _, s := range stores[g*20 : (g+1)*20] {
				set := store.Load([]*store.Store{s}, nil)
				if got := attrs(set.Inject(t.Context(), store.Caller{})); len(got) != 1 || len(set.Problems) > 0 {
					t.Errorf("injected %q with problems %q", got, details(set.Problems))
					return
				}
			}
		})
	}
	wg.Wait()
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
		inj := set.Inject(t.Context(), store.Caller{})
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

// An injector that memo ends, past the time limit or the output limit,
// leaves nothing running.
func TestInjectorLeavesNothingRunning(t *testing.T) {
	defer func(d time.Duration) { store.InjectTimeout = d }(store.InjectTimeout)
	store.InjectTimeout = 200 * time.Millisecond
	for held, redirect := range map[string]string{"held": "", "redirected": " >/dev/null 2>&1"} {
		for _, end := range []string{"exec sleep 30", "sleep 30", "head -c 2000000 /dev/zero"} {
			t.Run(end+" "+held, func(t *testing.T) {
				sh, pid := injectWithChild(t, redirect, end)
				if !stops(pid) {
					kill(pid)
					t.Fatalf("%q: process %d still runs after Inject returns", sh, pid)
				}
			})
		}
	}
}

// What an injector that ends in time leaves in the background runs on,
// also when it holds the output of the injector.
func TestInjectorLeavesItsChildrenRunning(t *testing.T) {
	for held, redirect := range map[string]string{"held": "", "redirected": " >/dev/null 2>&1"} {
		for _, end := range []string{"exit 0", "exit 1"} {
			t.Run(end+" "+held, func(t *testing.T) {
				t.Parallel()
				sh, pid := injectWithChild(t, redirect, end)
				defer kill(pid)
				if stops(pid) {
					t.Fatalf("%q: process %d stops after Inject returns", sh, pid)
				}
			})
		}
	}
}

// injectWithChild runs an injector that starts `sleep 30` in the
// background, with redirect, and then end. It returns the script and the
// PID of the sleep.
func injectWithChild(t *testing.T, redirect, end string) (string, int) {
	t.Helper()
	pidfile := filepath.Join(t.TempDir(), "pid")
	sh := fmt.Sprintf("sleep 30%s & echo $! >%s\n%s", redirect, pidfile, end)
	s := script(t, sh, "a", "string")
	store.Load([]*store.Store{s}, nil).Inject(t.Context(), store.Caller{})
	b, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	return sh, pid
}

// stops reports whether the process pid is gone within a second: a kill
// sent before Inject returns is delivered, and the orphan reaped, shortly
// after.
func stops(pid int) bool {
	runs := func() bool {
		p, err := os.FindProcess(pid)
		return err == nil && p.Signal(syscall.Signal(0)) == nil
	}
	for i := 0; i < 100 && runs(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	return !runs()
}

func kill(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		p.Kill()
	}
}
