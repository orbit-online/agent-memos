// Package transport is what every transport of memo shares: a Service
// that loads the stores of a call, adds the injected attributes and
// answers. A transport (the CLI in cmd/memo, later MCP) only turns its
// requests into calls of a Service and passes the answers on.
package transport

import (
	"os"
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
	Stores   []string        // store files, in store order
	Problems []store.Problem // found before loading, such as the config's
	Env      ql.Env
	// Injected returns the injected attributes of a call.
	Injected func() []ql.Attr
	// Transmits reports which bytes the transport can transmit; nil means
	// every byte.
	Transmits func(byte) bool
}

// New returns a Service over stores with memo's typing, the environment's
// home directory, and date and time injected in the local timezone.
func New(stores []string, problems []store.Problem) Service {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return Service{Stores: stores, Problems: problems, Env: ql.NewEnv(ql.DefaultTypes, home), Injected: Now}
}

// Now injects date and time, in the machine's local timezone.
func Now() []ql.Attr {
	t := time.Now()
	return []ql.Attr{{Name: "date", Value: t.Format(time.DateOnly)}, {Name: "time", Value: t.Format(time.TimeOnly)}}
}

type loaded struct {
	set     *store.Set
	sources map[*store.Store][]byte
}

func (s Service) load() loaded {
	var stores []*store.Store
	problems := append([]store.Problem(nil), s.Problems...)
	sources := map[*store.Store][]byte{}
	for _, path := range s.Stores {
		src, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, store.Problem{Name: PRead, Store: path, Msg: strings.TrimPrefix(err.Error(), "open "+path+": ")})
			continue
		}
		st, ps := txtar.Decode(src, path, s.Env.Types)
		problems = append(problems, ps...)
		if st != nil {
			stores = append(stores, st)
			sources[st] = src
		}
	}
	return loaded{store.Load(stores, problems), sources}
}

func (s Service) call(written []byte) output.Call {
	var inj []ql.Attr
	if s.Injected != nil {
		inj = s.Injected()
	}
	return output.Call{Set: s.load().set, Env: s.Env, Read: s.Env.Read(written, inj, s.Transmits), Transmits: s.Transmits}
}

// Get answers `memo:get:N` for the written notification N.
func (s Service) Get(written []byte) []byte { return output.Get(s.call(written)) }

// List answers `memo:list` (name "") and `memo:list:N`.
func (s Service) List(name string) []byte { return output.List(s.call(nil), name) }

// Check returns the problems of the stores as errors and their likely
// mistakes as warnings, one per line, and whether there are no errors.
func (s Service) Check() (report []byte, ok bool) {
	l := s.load()
	var lines []string
	for _, p := range l.set.Problems {
		lines = append(lines, "error: "+p.Name+": "+oneLine(p.Detail()))
	}
	warnings := l.set.Lint()
	for _, st := range l.set.Stores {
		warnings = append(warnings, txtar.Lint(l.sources[st], st.Label())...)
	}
	for _, p := range warnings {
		lines = append(lines, "warning: "+p.Name+": "+oneLine(p.Detail()))
	}
	if len(lines) == 0 {
		return nil, true
	}
	return []byte(strings.Join(lines, "\n") + "\n"), len(l.set.Problems) == 0
}

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", `\n`) }
