// Package transport holds the Service that the CLI, the MCP server and
// the language server answer through.
package transport

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/internal/output"
	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/store"
	"github.com/orbit-online/agent-memos/internal/txtar"
)

const PRead = "read"

const Embed = "embed:"

type Service struct {
	Setup
	// Config is the config file of the call, given or default; "" when
	// there is no config directory.
	Config string
	Env    ql.Env
	Caller store.Caller
	// RequestProblems are what the transport finds in the request, such as
	// its MCP _meta, reported by every call that runs injectors.
	RequestProblems []store.Problem
	// Transmits reports whether the transport can transmit a string; nil
	// means every string.
	Transmits func(string) bool
	// Version is the version of memo that the servers report.
	Version string
	// NoInjectors keeps Findings from running an injector.
	NoInjectors bool
}

func New(setup Setup) Service {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return Service{Setup: setup, Env: ql.NewEnv(nil, home),
		Caller: store.Caller{Transport: "cli"}}
}

type loaded struct {
	set      *store.Set
	texts    map[*store.Store][]byte
	broken   []file                    // read but not decoded
	excluded map[*store.Store][]string // by excludedSlugs
}

type file struct {
	source, label string
	src           []byte
}

type Analysis struct {
	Set      *store.Set
	Texts    map[*store.Store][]byte
	Problems []store.Problem
	Warnings []store.Problem
}

// Analyze reads the files in overlay from it instead of disk, the way an
// editor sees them, and loads those that aren't stores of the call after
// them, in path order. Its problems are those of check that arise without
// running an injector.
func (s Service) Analyze(overlay map[string][]byte) Analysis {
	all := s.withAll().loadWith(overlay)
	a := Analysis{Set: all.set, Texts: all.texts, Problems: output.Problems(s.static(all)), Warnings: s.unexcluded(all, s.warnings(all))}
	if len(s.Exclude) > 0 {
		// Hover and go to definition answer a lookup as get does.
		l := s.loadWith(overlay)
		a.Set, a.Texts = l.set, l.texts
		a.Problems = s.unexcluded(all, withCycles(slices.Clone(a.Problems), l.set))
	}
	return a
}

func (s Service) load() loaded { return s.loadWith(nil) }

func (s Service) loadWith(overlay map[string][]byte) loaded {
	var stores []*store.Store
	problems := append([]store.Problem(nil), s.Problems...)
	texts := map[*store.Store][]byte{}
	var broken []file
	excluded := map[*store.Store][]string{}
	decode := func(src []byte, source string) *store.Store {
		st, ps := txtar.Decode(src, source)
		if st != nil {
			problems = append(problems, slices.DeleteFunc(ps, s.inExcluded(src, source))...)
			excluded[st] = s.excludedSlugs(src, source)
			st.Memos = slices.DeleteFunc(st.Memos, func(m *store.Memo) bool { return s.Excludes(source, m.Slug) })
			st.Dir = storeDir(source)
			stores = append(stores, st)
			texts[st] = src
		} else {
			problems = append(problems, ps...)
			broken = append(broken, file{source, ps[0].Store, src})
		}
		return st
	}
	paths := append([]string(nil), s.Stores...)
	for _, p := range slices.Sorted(maps.Keys(overlay)) {
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	// A path listed again is decoded once, so its problems appear once. Its
	// store is copied to take the later place, where duplicate-store finds it.
	decoded := map[string]*store.Store{}
	for _, path := range paths {
		if prev, again := decoded[path]; again {
			if prev != nil {
				st := *prev
				stores = append(stores, &st)
				texts[&st], excluded[&st] = texts[prev], excluded[prev]
			}
			continue
		}
		decoded[path] = nil
		src, ok := overlay[path]
		var err error
		if name, embedded := strings.CutPrefix(path, Embed); embedded && !ok {
			if src, err = agentmemos.Store(name); err != nil {
				problems = append(problems, store.Problem{Name: PRead, Store: path, Msg: err.Error()})
				continue
			}
		} else if !ok {
			src, err = readPortable(path)
		}
		if err != nil {
			problems = append(problems, store.Problem{Name: PRead, Store: path, Source: path, Msg: cause(err)})
			continue
		}
		decoded[path] = decode(src, path)
	}
	return loaded{store.Load(stores, problems), texts, broken, excluded}
}

// withAll is s with nothing excluded: check and lint judge a store as a
// whole, and the edit tools check what they write to any memo.
func (s Service) withAll() Service {
	s.Exclude = nil
	return s
}

// excludedSlugs gives the slugs of the memos of src that the config
// excludes from the store found at source, in memo order.
func (s Service) excludedSlugs(src []byte, source string) []string {
	if len(s.Exclude[source]) == 0 {
		return nil
	}
	return slices.DeleteFunc(memoSlugs(txtar.Split(src)), func(slug string) bool { return !s.Excludes(source, slug) })
}

// excludedOf gives excludedSlugs for each store of l.
func (s Service) excludedOf(l loaded) map[*store.Store][]string {
	out := map[*store.Store][]string{}
	for st, src := range l.texts {
		out[st] = s.excludedSlugs(src, st.Source)
	}
	return out
}

// withCycles replaces the cycle problems of ps by those of reduced, loaded
// as get loads: a cycle through an excluded memo orders no answer.
func withCycles(ps []store.Problem, reduced *store.Set) []store.Problem {
	cycle := func(p store.Problem) bool { return p.Name == store.PCycle }
	return append(slices.DeleteFunc(ps, cycle), slices.DeleteFunc(slices.Clone(reduced.Problems), func(p store.Problem) bool { return !cycle(p) })...)
}

// inExcluded reports whether a problem lies in an entry of a memo the
// config excludes from the store found at source.
func (s Service) inExcluded(src []byte, source string) func(store.Problem) bool {
	var spans [][2]int
	if len(s.Exclude[source]) > 0 {
		for _, e := range txtar.Split(src).Entries {
			if slug, ok := txtar.MemoOf(e.Name); ok && s.Excludes(source, slug) {
				spans = append(spans, [2]int{e.Line, e.Line + len(e.Content)})
			}
		}
	}
	return func(p store.Problem) bool {
		return p.Source == source && slices.ContainsFunc(spans, func(sp [2]int) bool { return sp[0] <= p.Line && p.Line <= sp[1] })
	}
}

// unexcluded drops from ps, found in l loaded withAll, those that lie in a
// memo the config excludes and each dangling-reference to one the store
// has. The rest of the store is judged with the memo, so that excluding it
// raises nothing.
func (s Service) unexcluded(l loaded, ps []store.Problem) []store.Problem {
	if len(s.Exclude) == 0 {
		return ps
	}
	type at struct {
		source string
		loc    store.Loc
	}
	refs := map[at]bool{}
	for st, src := range l.texts {
		ps = slices.DeleteFunc(ps, s.inExcluded(src, st.Source))
	}
	excludedRefs(l.set, s.excludedOf(l), func(st *store.Store, _ *store.Memo, r store.Ref, _ bool, _ *store.Store) {
		refs[at{st.Source, r.Loc}] = true
	})
	return slices.DeleteFunc(ps, func(p store.Problem) bool {
		return p.Name == "dangling-reference" && refs[at{p.Source, p.Loc}]
	})
}

func (s Service) call(ctx context.Context, written []byte) output.Call {
	return s.callOn(ctx, s.load(), written)
}

func (s Service) callOn(ctx context.Context, l loaded, written []byte) output.Call {
	set := l.set
	set.Problems = append(set.Problems, s.RequestProblems...)
	env := set.Env(s.Env)
	return output.Call{Set: set, Env: env, Read: env.Read(written, set.Inject(ctx, s.Caller), s.Transmits), Transmits: s.Transmits}
}

// static is the call of check on l with the static values alone, which
// runs no injector.
func (s Service) static(l loaded) output.Call {
	env := l.set.Env(s.Env)
	return output.Call{Set: l.set, Env: env, Read: env.Read(nil, l.set.Static(), s.Transmits), Transmits: s.Transmits}
}

func (s Service) editProblems(overlay map[string][]byte) []store.Problem {
	return output.Problems(s.static(s.withAll().loadWith(overlay)))
}

func (s Service) Injected(ctx context.Context) ([]ql.Attr, []store.Problem) {
	c := s.call(ctx, nil)
	return c.Read.Notification.Attrs(), output.Problems(c)
}

// ExcludedMemo is a memo the config excludes, with a note per before or
// after pragma of a present memo that refers to it.
type ExcludedMemo struct {
	Source, Slug string // the store as loaded
	Notes        []string
}

func (s Service) Excluded() ([]ExcludedMemo, []store.Problem) {
	l := s.load()
	var out []ExcludedMemo
	at := map[[2]string]int{}
	for _, st := range l.set.Stores {
		for _, slug := range l.excluded[st] {
			at[[2]string{st.Source, slug}] = len(out)
			out = append(out, ExcludedMemo{Source: st.Source, Slug: slug})
		}
	}
	excludedRefs(l.set, l.excluded, func(st *store.Store, m *store.Memo, r store.Ref, after bool, to *store.Store) {
		if m.Absent() {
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
		i := at[[2]string{to.Source, r.Slug}]
		out[i].Notes = append(out[i].Notes, who+" orders "+how+" it")
	})
	return out, l.set.Problems
}

// excludedRefs calls f for each before or after pragma that refers to a
// memo of has, the slugs of the excluded memos each store has.
func excludedRefs(set *store.Set, has map[*store.Store][]string, f func(st *store.Store, m *store.Memo, r store.Ref, after bool, to *store.Store)) {
	for _, st := range set.Stores {
		for _, m := range st.Memos {
			for i, r := range append(slices.Clone(m.Before), m.After...) {
				if to := set.Target(st, r); to != nil && slices.Contains(has[to], r.Slug) {
					f(st, m, r, i >= len(m.Before), to)
				}
			}
		}
	}
}

func (s Service) Get(ctx context.Context, written []byte) []byte {
	return output.Get(s.call(ctx, written))
}

// Callers check name with CheckName first.
func (s Service) List(ctx context.Context, name string) []byte {
	return output.List(s.call(ctx, nil), name)
}

// With any byte that can't be in an attribute name, `memo:list:N` would be
// no lookup (memo.md, Filters: `name`).
func CheckName(name string) error {
	for i := 0; i < len(name); i++ {
		if !ql.IsNameChar(name[i]) {
			return fmt.Errorf("%q isn't an attribute name", name)
		}
	}
	return nil
}

// Findings are the warnings of memo lint if lint is set, otherwise the
// problems of memo check, without those of the injectors if NoInjectors
// is set. An arg other than "" limits them to the store storePath finds
// for it.
func (s Service) Findings(ctx context.Context, lint bool, arg string) ([]store.Problem, error) {
	l := s.withAll().load()
	var ps []store.Problem
	if lint {
		ps = s.warnings(l)
	} else {
		if s.NoInjectors {
			ps = output.Problems(s.static(l))
		} else {
			ps = output.Problems(s.callOn(ctx, l, nil))
		}
		if len(s.Exclude) > 0 {
			ps = withCycles(ps, s.load().set)
		}
	}
	ps = s.unexcluded(l, ps)
	if arg != "" {
		path, err := s.storePath(arg)
		if err != nil {
			return nil, err
		}
		ps = slices.DeleteFunc(ps, func(p store.Problem) bool { return p.Source != path && p.Store != path })
	}
	return ps, nil
}

func TextLines(lint bool, ps []store.Problem) []string {
	level := "error"
	if lint {
		level = "warning"
	}
	var lines []string
	for _, l := range strings.SplitAfter(string(Text.Lines(level, ps)), "\n") {
		if l != "" {
			lines = append(lines, strings.TrimSuffix(l, "\n"))
		}
	}
	return lines
}

func (s Service) warnings(l loaded) []store.Problem {
	ws := l.set.Lint(l.set.Env(s.Env), s.excludedOf(l))
	for _, st := range l.set.Stores {
		ws = append(ws, txtar.Lint(l.texts[st], st.Source, st.Label())...)
	}
	// The other cases aren't checked in a file that doesn't decode, so an
	// unused-ignore there would be noise.
	for _, f := range l.broken {
		ws = append(ws, slices.DeleteFunc(txtar.Ignore(f.src, f.source, f.label, txtar.BOM(f.src, f.source, f.label)),
			func(p store.Problem) bool { return p.Name != "bom" })...)
	}
	for _, st := range l.set.Stores {
		ws = txtar.Ignore(l.texts[st], st.Source, st.Label(), ws)
	}
	return ws
}

type Format string

const (
	Text   Format = "text"
	GitHub Format = "github"
)

func (f Format) Lines(level string, ps []store.Problem) []byte {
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
