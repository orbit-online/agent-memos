// Package transport is what every transport of memo shares: a Service
// that loads the stores of a call, adds the injected attributes and
// answers. A transport (the CLI in cmd/memo, later MCP) only turns its
// requests into calls of a Service and passes the answers on.
package transport

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/orbit-online/agent-memos/output"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/txtar"
)

// PRead is the problem of a store file that can't be read.
const PRead = "read"

// Service answers calls over stores.
type Service struct {
	// Embedded are stores that aren't files, loaded before Stores in
	// this order.
	Embedded []Embedded
	Stores   []string        // store files, in store order
	Problems []store.Problem // found before loading, such as the config's
	Env      ql.Env
	// Caller is what the call adds to the environment of injectors.
	Caller store.Caller
	// Injected returns the attributes a call injects besides the stores'.
	// A name a store claims is the stores' alone.
	Injected func() []ql.Injected
	// Transmits reports which bytes the transport can transmit; nil means
	// every byte.
	Transmits func(byte) bool
}

// Embedded is a store that isn't a file, such as one built into memo.
type Embedded struct {
	Source string // what problems name as the store's source
	Src    []byte
}

// New returns a Service for command-line calls over stores with memo's
// typing, the environment's home directory, and date and time injected in
// the local timezone.
func New(stores []string, problems []store.Problem) Service {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return Service{Stores: stores, Problems: problems, Env: ql.NewEnv(ql.DefaultTypes, home),
		Caller: store.Caller{Transport: "cli"}, Injected: Now}
}

// Now injects date and time, in the machine's local timezone, under the
// store label core until a core store injects them.
func Now() []ql.Injected {
	t := time.Now()
	return []ql.Injected{
		{Attr: ql.Attr{Name: "date", Value: t.Format(time.DateOnly)}, Store: "core", Last: true},
		{Attr: ql.Attr{Name: "time", Value: t.Format(time.TimeOnly)}, Store: "core", Last: true},
	}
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

func (s Service) loadWith(overlay map[string][]byte) loaded {
	var stores []*store.Store
	problems := append([]store.Problem(nil), s.Problems...)
	sources := map[*store.Store][]byte{}
	decode := func(src []byte, source string) {
		st, ps := txtar.Decode(src, source)
		problems = append(problems, ps...)
		if st != nil {
			stores = append(stores, st)
			sources[st] = src
		}
	}
	for _, e := range s.Embedded {
		decode(e.Src, e.Source)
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
		if !ok {
			src, err = os.ReadFile(path)
		}
		if err != nil {
			problems = append(problems, store.Problem{Name: PRead, Store: path, Msg: strings.TrimPrefix(err.Error(), "open "+path+": ")})
			continue
		}
		decode(src, path)
	}
	return loaded{store.Load(stores, problems), sources}
}

// Inject returns the attributes a call over set injects: the stores',
// from their static values and, when run is set, their injectors, then
// the Service's own for the names no store claims.
func (s Service) Inject(set *store.Set, run bool) []ql.Injected {
	inj := set.Static()
	if run {
		inj = set.Inject(s.Caller)
	}
	if s.Injected != nil {
		for _, a := range s.Injected() {
			if set.LastClaimant(a.Name) == nil {
				inj = append(inj, a)
			}
		}
	}
	return inj
}

func (s Service) call(written []byte) output.Call {
	set := s.load().set
	env := set.Env(s.Env)
	return output.Call{Set: set, Env: env, Read: env.Read(written, s.Inject(set, true), s.Transmits), Transmits: s.Transmits}
}

// Get answers `memo:get:N` for the written notification N.
func (s Service) Get(written []byte) []byte { return output.Get(s.call(written)) }

// List answers `memo:list` (name "") and `memo:list:N`.
func (s Service) List(name string) []byte { return output.List(s.call(nil), name) }

// Check returns the problems of the stores and their injectors, one per
// line, and whether there are none.
func (s Service) Check(format Format) (report []byte, ok bool) {
	l := s.load()
	l.set.Inject(s.Caller)
	return format.lines("error", l.set.Problems), len(l.set.Problems) == 0
}

// Lint returns the likely mistakes in the stores, one per line, and
// whether there are none.
func (s Service) Lint(format Format) (report []byte, ok bool) {
	ws := s.Warnings()
	return format.lines("warning", ws), len(ws) == 0
}

// Warnings returns the likely mistakes in the stores.
func (s Service) Warnings() []store.Problem { return s.warnings(s.load()) }

func (s Service) warnings(l loaded) []store.Problem {
	ws := l.set.Lint(l.set.Env(s.Env))
	for _, st := range l.set.Stores {
		ws = append(ws, txtar.Lint(l.sources[st], st.Source, st.Label())...)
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
			if p.Line > 0 {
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

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", `\n`) }
