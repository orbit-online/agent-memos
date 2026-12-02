// Package transport is what every transport of memo shares: a Service
// that loads the stores of a call, adds the injected attributes and
// answers. A transport (the CLI in cmd/memo, MCP, the language server in
// lsp, the browser UI in web) only turns its requests into calls of a
// Service and passes the answers on.
package transport

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/output"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/txtar"
)

// PRead is the problem of a store file that can't be read, or an
// embedded store memo doesn't ship.
const PRead = "read"

// Embed starts a store that names an embedded store instead of a file,
// in a config's stores and in --store: `embed:base`.
const Embed = "embed:"

// Service answers calls over stores.
type Service struct {
	Setup
	// Resolve, when set, gives the Setup anew for every call, so a server
	// picks up a changed config or a new file a glob matches.
	Resolve func() Setup
	// Config is the config file of the call, given or default; "" when
	// there is no config directory. CreateStore writes next to it.
	Config string
	Env    ql.Env
	// Caller is what the call adds to the environment of injectors.
	Caller store.Caller
	// Transmits reports which bytes the transport can transmit; nil means
	// every byte.
	Transmits func(byte) bool
}

// New returns a Service for command-line calls over a setup with the
// environment's home directory.
func New(setup Setup) Service {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return Service{Setup: setup, Env: ql.NewEnv(nil, home),
		Caller: store.Caller{Transport: "cli"}}
}

type loaded struct {
	set     *store.Set
	sources map[*store.Store][]byte
}

// Analysis is the loaded stores with their sources, problems and likely
// mistakes.
type Analysis struct {
	Set      *store.Set
	Sources  map[*store.Store][]byte
	Problems []store.Problem
	Warnings []store.Problem
}

// Analyze loads the stores with the files in overlay read from it instead
// of disk, the way an editor sees them. Overlay files that aren't stores
// of the call are loaded after them, in path order.
func (s Service) Analyze(overlay map[string][]byte) Analysis {
	l := s.loadWith(overlay)
	return Analysis{Set: l.set, Sources: l.sources, Problems: l.set.Problems, Warnings: s.warnings(l)}
}

func (s Service) load() loaded { return s.loadWith(nil) }

// Current returns the service with the Setup as Resolve gives it now.
func (s Service) Current() Service {
	if s.Resolve != nil {
		s.Setup = s.Resolve()
	}
	return s
}

func (s Service) loadWith(overlay map[string][]byte) loaded {
	s = s.Current()
	var stores []*store.Store
	problems := append([]store.Problem(nil), s.Problems...)
	sources := map[*store.Store][]byte{}
	decode := func(src []byte, source string) {
		st, ps := txtar.Decode(src, source)
		problems = append(problems, ps...)
		if st != nil {
			for _, m := range st.Memos {
				m.Disabled = m.Disabled || s.Disables(source, m.Slug)
			}
			st.Dir = storeDir(source)
			stores = append(stores, st)
			sources[st] = src
		}
	}
	paths := append([]string(nil), s.Stores...)
	for _, p := range slices.Sorted(maps.Keys(overlay)) {
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	for _, path := range paths {
		src, ok := overlay[path]
		var err error
		if name, embedded := strings.CutPrefix(path, Embed); embedded && !ok {
			if src, ok = agentmemos.Store(name); !ok {
				problems = append(problems, store.Problem{Name: PRead, Store: path, Msg: "memo ships no store " + name})
				continue
			}
		}
		if !ok {
			src, err = readPortable(path)
		}
		if err != nil {
			problems = append(problems, store.Problem{Name: PRead, Store: path, Source: path, Msg: cause(err)})
			continue
		}
		decode(src, path)
	}
	return loaded{store.Load(stores, problems), sources}
}

// Inject returns the attributes a call over set injects: the stores',
// from their static values and, when run is set, their injectors.
func (s Service) Inject(set *store.Set, run bool) []ql.Injected {
	if run {
		return set.Inject(s.Caller)
	}
	return set.Static()
}

func (s Service) call(written []byte) output.Call {
	set := s.load().set
	env := set.Env(s.Env)
	return output.Call{Set: set, Env: env, Read: env.Read(written, s.Inject(set, true), s.Transmits), Transmits: s.Transmits}
}

// editProblems returns the problems an edit is checked for, with the
// files in overlay read from it: the stores' and those of a call
// (output.CallProblems) from static values, without running injectors.
func (s Service) editProblems(overlay map[string][]byte) []store.Problem {
	set := s.loadWith(overlay).set
	env := set.Env(s.Env)
	c := output.Call{Set: set, Env: env, Read: env.Read(nil, s.Inject(set, false), s.Transmits), Transmits: s.Transmits}
	return append(slices.Clone(set.Problems), output.CallProblems(c)...)
}

// Injected returns the attributes a get call injects here, as the
// notification has them, and the problems `memo check` reports.
func (s Service) Injected() ([]ql.Attr, []store.Problem) {
	c := s.call(nil)
	return c.Read.Notification.Attrs(), append(slices.Clone(c.Set.Problems), output.CallProblems(c)...)
}

// DisabledMemo is a memo the config disables, with what that changes: a
// note per before or after pragma of a present memo that refers to it.
type DisabledMemo struct {
	Store, Slug string // the store as loaded
	Notes       []string
}

// Disabled returns the memos the config disables, in store order, and the
// stores' problems.
func (s Service) Disabled() ([]DisabledMemo, []store.Problem) {
	s = s.Current()
	set := s.load().set
	var out []DisabledMemo
	at := map[[2]string]int{}
	for _, st := range set.Stores {
		for _, m := range st.Memos {
			if s.Disables(st.Source, m.Slug) {
				at[[2]string{st.Source, m.Slug}] = len(out)
				out = append(out, DisabledMemo{Store: st.Source, Slug: m.Slug})
			}
		}
	}
	s.disabledRefs(set, func(st *store.Store, m *store.Memo, r store.Ref, after bool, to *store.Store) {
		i, ok := at[[2]string{to.Source, r.Slug}]
		if !ok || m.Absent() {
			return
		}
		who := m.Slug
		if st != to {
			who = st.Source + " " + who
		}
		how := "before"
		if after {
			how = "after"
		}
		out[i].Notes = append(out[i].Notes, who+" orders "+how+" it")
	})
	return out, set.Problems
}

// disabledRefs calls f for each before (after false) and after pragma that
// is in a memo the config disables or refers to one, with the store it
// refers into.
func (s Service) disabledRefs(set *store.Set, f func(st *store.Store, m *store.Memo, r store.Ref, after bool, to *store.Store)) {
	if len(s.Disable) == 0 {
		return
	}
	for _, st := range set.Stores {
		for _, m := range st.Memos {
			from := s.Disables(st.Source, m.Slug)
			for i, r := range append(slices.Clone(m.Before), m.After...) {
				if to := set.Target(st, r); to != nil && (from || s.Disables(to.Source, r.Slug)) {
					f(st, m, r, i >= len(m.Before), to)
				}
			}
		}
	}
}

// Get answers `memo:get:N` for the written notification N.
func (s Service) Get(written []byte) []byte { return output.Get(s.call(written)) }

// List answers `memo:list` (name "") and `memo:list:N`. Callers check
// N with CheckName first.
func (s Service) List(name string) []byte { return output.List(s.call(nil), name) }

// CheckName returns an error when name, the N of `memo:list:N`, isn't an
// attribute name (memo.md, Filters: `name`), so that `memo:list:N` isn't
// a lookup. The empty name is `memo:list`.
func CheckName(name string) error {
	for i := 0; i < len(name); i++ {
		if !ql.IsNameChar(name[i]) {
			return fmt.Errorf("%q isn't an attribute name", name)
		}
	}
	return nil
}

// Check returns the problems of the stores and their injectors, and those
// every answer of a call reports (output.CallProblems), one per line, and
// whether there are none.
func (s Service) Check(format Format) (report []byte, ok bool) {
	c := s.call(nil)
	ps := append(slices.Clone(c.Set.Problems), output.CallProblems(c)...)
	return format.lines("error", ps), len(ps) == 0
}

// Lint returns the likely mistakes in the stores, one per line, and
// whether there are none.
func (s Service) Lint(format Format) (report []byte, ok bool) {
	ws := s.Warnings()
	return format.lines("warning", ws), len(ws) == 0
}

// Findings returns the problems Check reports (lint false) or the likely
// mistakes Lint reports (lint true): all of them, or those of the store
// arg names when it isn't "" (see resolve).
func (s Service) Findings(lint bool, arg string) ([]store.Problem, error) {
	s = s.Current()
	var ps []store.Problem
	if lint {
		ps = s.Warnings()
	} else {
		c := s.call(nil)
		ps = append(slices.Clone(c.Set.Problems), output.CallProblems(c)...)
	}
	if arg != "" {
		path, err := s.resolve(arg)
		if err != nil {
			return nil, err
		}
		ps = slices.DeleteFunc(ps, func(p store.Problem) bool { return p.Source != path && p.Store != path })
	}
	return ps, nil
}

// TextLines formats findings as Check (lint false) and Lint (lint true)
// print them, a line each without its line feed.
func TextLines(lint bool, ps []store.Problem) []string {
	level := "error"
	if lint {
		level = "warning"
	}
	var lines []string
	for _, l := range strings.SplitAfter(string(Text.lines(level, ps)), "\n") {
		if l != "" {
			lines = append(lines, strings.TrimSuffix(l, "\n"))
		}
	}
	return lines
}

// Warnings returns the likely mistakes in the stores.
func (s Service) Warnings() []store.Problem { return s.warnings(s.load()) }

func (s Service) warnings(l loaded) []store.Problem {
	ws := l.set.Lint(l.set.Env(s.Env))
	// A reference to or from a memo the config disables dangles by the
	// user's choice, in a store they may not be able to change: memo show
	// disabled shows it instead.
	type at struct {
		source string
		loc    store.Loc
	}
	chosen := map[at]bool{}
	s.disabledRefs(l.set, func(st *store.Store, _ *store.Memo, r store.Ref, _ bool, _ *store.Store) {
		chosen[at{st.Source, r.Loc}] = true
	})
	ws = slices.DeleteFunc(ws, func(p store.Problem) bool {
		return p.Name == "dangling-reference" && chosen[at{p.Source, p.Loc}]
	})
	for _, st := range l.set.Stores {
		ws = append(ws, txtar.Lint(l.sources[st], st.Source, st.Label())...)
	}
	ignored := map[string]bool{} // sources, which two stores can share
	for _, st := range l.set.Stores {
		if !ignored[st.Source] {
			ignored[st.Source] = true
			ws = txtar.Ignore(l.sources[st], st.Source, st.Label(), ws)
		}
	}
	return ws
}

// Format is how Check and Lint write their reports.
type Format string

const (
	// Text is a line per problem: LEVEL: NAME: DETAIL.
	Text Format = "text"
	// GitHub is a GitHub Actions workflow command per problem, which
	// annotates the file at the problem's location.
	GitHub Format = "github"
)

// Lines formats problems one per line, as check (level error) and lint
// (level warning) print them.
func (f Format) Lines(level string, ps []store.Problem) []byte { return f.lines(level, ps) }

func (f Format) lines(level string, ps []store.Problem) []byte {
	var b strings.Builder
	for _, p := range ps {
		if f != GitHub {
			b.WriteString(level + ": " + p.Name + ": " + oneLine(p.Detail()) + "\n")
			continue
		}
		var props []string
		if p.Source != "" {
			props = append(props, "file="+ghProperty(p.Source))
			if p.Located() {
				props = append(props, fmt.Sprintf("line=%d", p.Line))
			}
			if p.Col > 0 {
				props = append(props, fmt.Sprintf("col=%d", p.Col), fmt.Sprintf("endColumn=%d", p.EndCol))
			}
		}
		props = append(props, "title="+ghProperty("memo "+p.Name))
		b.WriteString("::" + level + " " + strings.Join(props, ",") + "::" + ghData(p.Detail()) + "\n")
	}
	return []byte(b.String())
}

// ghData and ghProperty escape a workflow command's message and
// properties, as the runner unescapes them.
func ghData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func ghProperty(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}

// cause is why reading a file failed, without the operation and path an
// *fs.PathError adds: the problem's detail names the file already.
func cause(err error) string {
	if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", `\n`) }

// storeDir returns the store directory of a store found at path, read as
// a path value, or "" for an embedded store or one whose directory isn't
// an absolute path value (memo.md, `path`).
func storeDir(path string) string {
	if strings.HasPrefix(path, Embed) {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if dir := ql.ReadPath(filepath.Dir(abs)); ql.IsPathForm(dir) {
		return dir
	}
	return ""
}
