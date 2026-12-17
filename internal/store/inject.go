package store

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/orbit-online/agent-memos/internal/ql"
)

// Caller is what a call adds to the environment of an injector
// (Injectors 2).
type Caller struct {
	Transport string // MEMO_TRANSPORT
	MCPMeta   string // MEMO_MCP_META, "" when the call has none
}

// InjectTimeout is the time limit of an injector (Injectors 6).
var InjectTimeout = injectTimeoutFor(runtime.GOOS)

// The first start of PowerShell, which runs the Windows injectors of the
// embedded stores, can take tens of seconds on a slow disk.
func injectTimeoutFor(goos string) time.Duration {
	if goos == "windows" {
		return 60 * time.Second
	}
	return 5 * time.Second
}

var (
	mu          sync.Mutex
	interrupted bool
	runs        sync.WaitGroup
)

// Interrupt ends every run for a memo that is about to end on a signal:
// an injector runs in a process group of its own, so a signal to memo's
// group doesn't reach it. cancel ends the contexts of the calls, and
// Interrupt returns once every run has removed its bin directory. From
// then on no run starts or returns, so memo can't answer with what the
// cancel broke.
func Interrupt(cancel context.CancelFunc) {
	mu.Lock()
	interrupted = true
	mu.Unlock()
	cancel()
	runs.Wait()
}

func enter() {
	mu.Lock()
	if interrupted {
		mu.Unlock()
		select {}
	}
	runs.Add(1)
	mu.Unlock()
}

func leave() {
	mu.Lock()
	park := interrupted
	runs.Done()
	mu.Unlock()
	if park {
		select {}
	}
}

// maxOutput is in bytes, per stream.
const maxOutput = 1 << 20

// A write past maxOutput fails, which closes the pipe, so the rest is never
// read.
type capped struct {
	buf  bytes.Buffer
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) > maxOutput {
		c.over = true
		return 0, errors.New("output limit exceeded")
	}
	return c.buf.Write(p)
}

// Inject returns the injected attributes of every store: its static
// values and the output of its injector. The attributes of a store that
// isn't the last claimant of their name are returned too, so that
// malformed ones are reported. Its problems are added to the set's. The
// end of ctx ends the injectors.
func (set *Set) Inject(ctx context.Context, c Caller) []ql.Injected { return set.inject(ctx, &c) }

// Static returns the injected attributes of every store without running
// their injectors: the static values alone.
func (set *Set) Static() []ql.Injected { return set.inject(context.Background(), nil) }

func (set *Set) inject(ctx context.Context, c *Caller) []ql.Injected {
	var out []ql.Injected
	for _, s := range set.Stores {
		attrs := make([]ql.Injected, 0, len(s.Static))
		for _, a := range s.Static {
			attrs = append(attrs, ql.Injected{Attr: a.Attr, Unscoped: true, Dir: s.Dir, Static: true,
				Entry: a.Loc.Entry, Line: a.Loc.Line, Col: a.Loc.Col, EndCol: a.Loc.EndCol})
		}
		if c != nil {
			attrs = append(attrs, set.runInjector(ctx, s, *c)...)
		}
		for _, a := range attrs {
			if !set.Omitted(a.Name) {
				a.Store, a.Source, a.Last = s.Label(), s.Source, set.LastClaimant(a.Name) == s
				out = append(out, a)
			}
		}
	}
	return out
}

func injectorFor(goos string, injectors map[string]Injector) string {
	var names []string
	if goos == "linux" || goos == "darwin" || goos == "windows" {
		names = append(names, goos)
	}
	if goos != "windows" {
		names = append(names, "unix")
	}
	for _, n := range append(names, "default") {
		if _, ok := injectors[n]; ok {
			return n
		}
	}
	return ""
}

func (set *Set) runInjector(ctx context.Context, s *Store, c Caller) []ql.Injected {
	name := injectorFor(runtime.GOOS, s.Injectors)
	if name == "" {
		return nil
	}
	inj := s.Injectors[name]
	p := func(problem, where, msg string) {
		set.problem(Problem{Name: problem, Source: s.Source, Store: s.Label(), Where: where, Loc: inj.Loc, Msg: msg})
	}
	stdout, stderr, err := run(ctx, s, inj.Argv, c)
	var text []string
	for _, l := range lines(stderr) {
		n, rest, _ := strings.Cut(l, "=")
		problem, detail, _ := strings.Cut(rest, " ")
		if isName(n) && problem != "" {
			set.problem(Problem{Name: problem, Source: s.Source, Store: s.Label(), Where: n, Msg: detail})
		} else {
			text = append(text, l)
		}
	}
	if t := strings.TrimSpace(strings.Join(text, "\n")); t != "" {
		p(PInjector, name, t)
	}
	if err != nil {
		p(PInjector, name, err.Error())
		return nil
	}
	var out []ql.Injected
	unscoped := map[string]bool{}
	for _, l := range lines(stdout) {
		n, v, ok := strings.Cut(l, "=")
		names, unscopedLine := unscopedNames(l)
		switch {
		case Blank(l):
		case unscopedLine:
			for _, n := range names {
				unscoped[n] = true
			}
		case !ok || !isName(n):
			p(PInjector, name, l)
		case ext(n):
		case !typed(s, n):
			p(PUntyped, name, "injects "+n+", which the store doesn't type")
		default:
			out = append(out, ql.Injected{Attr: ql.Attr{Name: n, Value: v}, Where: name,
				Entry: inj.Loc.Entry, Line: inj.Loc.Line, Col: inj.Loc.Col, EndCol: inj.Loc.EndCol})
		}
	}
	for i := range out {
		out[i].Unscoped = unscoped[out[i].Name]
	}
	return out
}

func unscopedNames(l string) ([]string, bool) {
	rest, ok := strings.CutPrefix(l, "UNSCOPED: ")
	if !ok {
		return nil, false
	}
	names := strings.Split(rest, " ")
	return names, !slices.ContainsFunc(names, func(n string) bool { return !isName(n) })
}

func run(call context.Context, s *Store, argv []string, c Caller) (stdout, stderr []byte, err error) {
	enter()
	defer leave()
	bin, env, err := binDir()
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(bin)
	// No fork while a program file is open for writing: a child would hold
	// it until its exec, and an exec of that file meanwhile fails with ETXTBSY.
	syscall.ForkLock.RLock()
	for name, text := range s.Programs {
		if !filepath.IsLocal(name) {
			syscall.ForkLock.RUnlock()
			return nil, nil, errors.New("can't write the program " + strconv.Quote(name) + ": not a file name on this system")
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			syscall.ForkLock.RUnlock()
			return nil, nil, err
		}
	}
	syscall.ForkLock.RUnlock()
	prog := argv[0]
	_, own := s.Programs[prog]
	if own {
		prog = filepath.Join(bin, prog)
	}
	ctx, cancel := context.WithTimeout(call, InjectTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, argv[1:]...)
	cmd.Env = append(environ(), "MEMO_TRANSPORT="+c.Transport, "MEMO_BIN="+bin)
	if c.MCPMeta != "" {
		cmd.Env = append(cmd.Env, "MEMO_MCP_META="+c.MCPMeta)
	}
	var out, errOut capped
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.WaitDelay = time.Second
	kill := group(cmd)
	late := false
	cmd.Cancel = func() error { late = call.Err() == nil; return kill() }
	if err = cmd.Start(); err == nil {
		err = cmd.Wait()
		// Past the output limit memo ends the injector by closing the pipe,
		// so it ends what the injector started too. What an injector that
		// ends on its own leaves in the background runs on.
		if out.over || errOut.over {
			kill()
		}
	}
	var exit *exec.ExitError
	switch {
	case out.over || errOut.over:
		err = errors.New("exceeded the output limit of 1 MiB per stream")
	case late:
		err = errors.New("ran past the time limit of " + InjectTimeout.String())
	case err != nil && call.Err() != nil:
		err = errors.New("was ended with its call")
	case errors.Is(err, exec.ErrWaitDelay):
		// It exited with status 0 in time, but something it started still
		// held its output (Injectors 6).
		err = nil
	case errors.As(err, &exit) && signal(exit) != "":
		err = errors.New("was killed by signal " + signal(exit))
	case errors.As(err, &exit):
		err = errors.New("exited with status " + strconv.Itoa(exit.ExitCode()))
	case err != nil:
		err = cantStart(err, own, bin, env)
	}
	return out.buf.Bytes(), errOut.buf.Bytes(), err
}

// The runtime directory allows running programs where the temporary
// directory is often mounted noexec. env is the variable that chose the place.
func binDir() (dir, env string, err error) {
	if d := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(d) {
		if dir, err := os.MkdirTemp(d, "memo-bin-"); err == nil {
			return dir, "XDG_RUNTIME_DIR", nil
		}
	}
	env = "TMPDIR"
	if runtime.GOOS == "windows" {
		env = "TMP"
	}
	dir, err = os.MkdirTemp("", "memo-bin-")
	return dir, env, err
}

// memo writes its own programs executable, so a permission error there most
// likely comes from a file system mounted noexec.
func cantStart(err error, own bool, bin, env string) error {
	msg := "can't start: " + err.Error()
	if own && errors.Is(err, fs.ErrPermission) {
		msg += " (" + filepath.Dir(bin) + " may forbid running programs: point " + env + " at a directory that allows them)"
	}
	return errors.New(msg)
}

// environ is the environment of memo without the variables a call adds
// to an injector's (Injectors 2), so that none is inherited.
func environ() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc([]string{"MEMO_TRANSPORT", "MEMO_MCP_META", "MEMO_BIN"}, func(v string) bool {
			// Windows ignores the case of variable names.
			return name == v || runtime.GOOS == "windows" && strings.EqualFold(name, v)
		}) {
			env = append(env, kv)
		}
	}
	return env
}

func lines(b []byte) []string {
	var out []string
	for _, l := range strings.SplitAfter(string(b), "\n") {
		if t, ok := strings.CutSuffix(l, "\n"); ok {
			l = strings.TrimSuffix(t, "\r")
		}
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func typed(s *Store, name string) bool {
	for _, t := range s.Types {
		if t.Name == name {
			return true
		}
	}
	return false
}

func isName(s string) bool {
	for i := 0; i < len(s); i++ {
		if !ql.IsNameChar(s[i]) {
			return false
		}
	}
	return s != ""
}
