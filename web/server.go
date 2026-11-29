// Package web is the browser transport of memo: `memo serve` serves a
// page on the loopback interface to browse the stores, see what a call
// answers and why, and edit memos through the same edits as MCP.
package web

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/orbit-online/agent-memos/output"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/transport"
)

//go:embed static
var static embed.FS

// TokenHeader carries the token of a server on every API request.
const TokenHeader = "X-Memo-Token"

// NewToken returns a random token for a server.
func NewToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Handler serves the page and its API over svc. Every API request must
// carry token in TokenHeader and name the server by its loopback address
// on port in Host, which keeps out other pages a browser has open and
// DNS rebinding; requests that change files must also be same-origin.
func Handler(svc transport.Service, token string, port int) http.Handler {
	s := &server{svc: svc}
	api := http.NewServeMux()
	api.HandleFunc("GET /api/state", s.state)
	api.HandleFunc("GET /api/get", s.get)
	api.HandleFunc("GET /api/explain", s.explain)
	api.HandleFunc("GET /api/hashes", s.hashes)
	api.HandleFunc("GET /api/memo", s.show)
	api.HandleFunc("POST /api/memo", s.writeMemo)
	api.HandleFunc("POST /api/delete", s.deleteMemo)
	files, _ := fs.Sub(static, "static")
	mux := http.NewServeMux()
	mux.Handle("/api/", (&http.CrossOriginProtection{}).Handler(api))
	mux.Handle("/", http.FileServerFS(files))
	hosts := []string{}
	for _, h := range []string{"127.0.0.1", "localhost", "[::1]"} {
		hosts = append(hosts, h+":"+strconv.Itoa(port))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(hosts, r.Host) {
			http.Error(w, "Unknown host", http.StatusMisdirectedRequest)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") &&
			subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(token)) != 1 {
			http.Error(w, "Missing or wrong token: open the address memo serve printed", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// Listen listens on the loopback interface, on port or, when it is 0,
// one the system picks.
func Listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

type server struct{ svc transport.Service }

// call is the service as a call through the transport the page asks
// for: the transport of the agent it previews.
func (s *server) call(r *http.Request) transport.Service {
	svc := s.svc
	if t := r.URL.Query().Get("transport"); t == "mcp" {
		svc.Caller.Transport = t
	}
	return svc
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// ID names a memo across stores: its store as loaded and its slug.
type ID struct {
	Store string `json:"store"`
	Slug  string `json:"slug"`
}

func id(e *store.Entry) ID { return ID{e.Store.Source, e.Memo.Slug} }

// Constraint is a filter's constraint, split for highlighting.
type Constraint struct {
	Name  string `json:"name"`
	Op    string `json:"op"`
	Value string `json:"value"`
	// Values are the values of an = constraint, a set's one by one.
	Values []string `json:"values,omitempty"`
}

func constraint(c ql.Constraint) Constraint {
	k := Constraint{Name: c.Name, Op: c.Op.String(), Value: c.Value.String()}
	if c.Op == ql.Eq {
		for _, it := range c.Value.Items {
			k.Values = append(k.Values, it.Bytes)
		}
	}
	return k
}

// Lookup is a lookup in a memo's instructions, with the memos a get
// lookup's notification covers.
type Lookup struct {
	Kind    string `json:"kind"`
	Arg     string `json:"arg"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Targets []ID   `json:"targets"`
}

// Memo is a memo of a loaded store, absent ones included.
type Memo struct {
	Slug           string         `json:"slug"`
	Line           int            `json:"line"`
	Filters        [][]Constraint `json:"filters"`
	Before         []string       `json:"before,omitempty"`
	After          []string       `json:"after,omitempty"`
	Absent         bool           `json:"absent,omitempty"`
	Disabled       bool           `json:"disabled,omitempty"`
	ConfigDisabled bool           `json:"config_disabled,omitempty"`
	Rationale      []string       `json:"rationale,omitempty"`
	Ext            []Item         `json:"ext,omitempty"`
	Instructions   string         `json:"instructions"`
	Lookups        []Lookup       `json:"lookups,omitempty"`
}

// Item is a key and its value.
type Item struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Store is a loaded store.
type Store struct {
	Source      string `json:"source"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Embedded    bool   `json:"embedded,omitempty"`
	Memos       []Memo `json:"memos"`
}

// Problem is a problem or a likely mistake.
type Problem struct {
	Name   string `json:"name"`
	Store  string `json:"store,omitempty"`
	Slug   string `json:"slug,omitempty"`
	Line   int    `json:"line,omitempty"`
	Detail string `json:"detail"`
}

// Value is a value of an attribute name that filters use or the stores
// document.
type Value struct {
	Value string `json:"value"`
	Doc   string `json:"doc,omitempty"`
	Uses  int    `json:"uses"`
}

// Name is an attribute name with its type, documentation and values.
type Name struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Doc      string  `json:"doc,omitempty"`
	Injected bool    `json:"injected,omitempty"`
	Values   []Value `json:"values"`
}

// Injected is an attribute a store injects into every call.
type Injected struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Store string `json:"store"`
	Last  bool   `json:"last"`
}

// State is everything the page shows before a notification is given.
type State struct {
	Stores   []Store    `json:"stores"`
	Problems []Problem  `json:"problems"`
	Warnings []Problem  `json:"warnings"`
	Names    []Name     `json:"names"`
	Injected []Injected `json:"injected"`
}

// problems names the memo a problem is in, when its Where, or the part
// before a slash, is the slug of a memo of its store.
func problems(set *store.Set, ps []store.Problem) []Problem {
	out := []Problem{}
	for _, p := range ps {
		slug, _, _ := strings.Cut(p.Where, "/")
		if !slices.ContainsFunc(set.Stores, func(s *store.Store) bool {
			return s.Source == p.Source && slices.ContainsFunc(s.Memos, func(m *store.Memo) bool { return m.Slug == slug })
		}) {
			slug = ""
		}
		out = append(out, Problem{Name: p.Name, Store: p.Source, Slug: slug, Line: p.Line, Detail: p.Detail()})
	}
	return out
}

// lookups returns the lookups in text, each get lookup with the memos
// that its notification, with the call's injected attributes, covers.
func lookups(set *store.Set, env ql.Env, inj []ql.Injected, text string) []Lookup {
	var out []Lookup
	for _, l := range ql.FindLookups([]byte(text)) {
		lk := Lookup{Kind: "list", Arg: l.Arg, Start: l.Span.Start, End: l.Span.End, Targets: []ID{}}
		if l.Kind == ql.Get {
			lk.Kind = "get"
			n := env.Read([]byte(l.Arg), inj, nil).Notification
			for _, e := range set.Memos {
				if slices.ContainsFunc(e.Memo.Filters, func(f ql.Filter) bool { return env.Compile(f).Covers(n) }) {
					lk.Targets = append(lk.Targets, id(e))
				}
			}
		}
		out = append(out, lk)
	}
	return out
}

func (s *server) state(w http.ResponseWriter, r *http.Request) {
	svc := s.call(r).Current()
	a := svc.Analyze(nil)
	set := a.Set
	env := set.Env(svc.Env)
	inj := svc.Inject(set, true)
	st := State{Problems: problems(set, a.Problems), Warnings: problems(set, a.Warnings), Stores: []Store{}, Injected: []Injected{}}
	names := map[string]*Name{}
	var order []string
	name := func(n string) *Name {
		if names[n] == nil {
			names[n] = &Name{Name: n, Type: set.Types(n).String(), Values: []Value{}}
			if d, ok := set.NameDoc(n); ok {
				names[n].Doc = d.Text
			}
			order = append(order, n)
		}
		return names[n]
	}
	value := func(nm *Name, v string) *Value {
		for i := range nm.Values {
			if nm.Values[i].Value == v {
				return &nm.Values[i]
			}
		}
		nm.Values = append(nm.Values, Value{Value: v})
		return &nm.Values[len(nm.Values)-1]
	}
	for _, x := range inj {
		st.Injected = append(st.Injected, Injected{x.Name, x.Value, x.Store, x.Last})
		if x.Last {
			name(x.Name).Injected = true
		}
	}
	for _, sto := range set.Stores {
		_, embedded := strings.CutPrefix(sto.Source, transport.Embed)
		out := Store{Source: sto.Source, Name: sto.Name, Description: sto.Description, Embedded: embedded, Memos: []Memo{}}
		for _, t := range sto.Types {
			name(t.Name)
		}
		for _, m := range sto.Memos {
			mm := Memo{Slug: m.Slug, Line: m.Loc.Line, Filters: [][]Constraint{}, Absent: m.Absent(), Disabled: m.Disabled,
				ConfigDisabled: svc.Disables(sto.Source, m.Slug), Rationale: m.Rationale, Instructions: m.Instructions}
			for _, f := range m.Filters {
				cs := []Constraint{}
				for _, c := range f.Constraints {
					k := constraint(c)
					cs = append(cs, k)
					nm := name(c.Name)
					for _, v := range k.Values {
						value(nm, v).Uses++
					}
				}
				mm.Filters = append(mm.Filters, cs)
			}
			for _, b := range m.Before {
				mm.Before = append(mm.Before, b.String())
			}
			for _, b := range m.After {
				mm.After = append(mm.After, b.String())
			}
			for _, p := range m.Ext {
				mm.Ext = append(mm.Ext, Item{p.Key, p.Value})
			}
			mm.Lookups = lookups(set, env, inj, m.Instructions)
			out.Memos = append(out.Memos, mm)
		}
		st.Stores = append(st.Stores, out)
	}
	for _, n := range order {
		nm := names[n]
		for _, d := range set.ValueDocs(n) {
			if d.Value != nil && !d.Value.Set && len(d.Value.Items) == 1 {
				value(nm, d.Value.Items[0].Bytes).Doc = d.Text
			}
		}
		st.Names = append(st.Names, *nm)
	}
	reply(w, st)
}

// Block is a block of an answer: the memo, its scope line and its text.
type Block struct {
	ID
	Scope   string   `json:"scope"`
	Text    string   `json:"text"`
	Lookups []Lookup `json:"lookups,omitempty"`
}

// Answer is a get answer with its blocks.
type Answer struct {
	Answer string  `json:"answer"`
	Blocks []Block `json:"blocks"`
}

func (s *server) read(svc transport.Service, written string) (output.Call, []ql.Injected) {
	set := svc.Analyze(nil).Set
	env := set.Env(svc.Env)
	inj := svc.Inject(set, true)
	return output.Call{Set: set, Env: env, Read: env.Read([]byte(written), inj, svc.Transmits), Transmits: svc.Transmits}, inj
}

func (s *server) get(w http.ResponseWriter, r *http.Request) {
	c, inj := s.read(s.call(r), r.URL.Query().Get("n"))
	bs, text := output.Answer(c)
	out := Answer{Answer: string(text), Blocks: []Block{}}
	for _, b := range bs {
		out.Blocks = append(out.Blocks, Block{id(b.Entry), b.Scope, b.Text, lookups(c.Set, c.Env, inj, b.Text)})
	}
	reply(w, out)
}

// Check is a constraint of a filter, checked against a notification.
type Check struct {
	Constraint
	Holds bool     `json:"holds"`
	Have  []string `json:"have"` // the notification's values for its name
}

// Explanation says why a memo is or isn't in the answer to a
// notification: each filter, and each of its constraints.
type Explanation struct {
	Absent  bool     `json:"absent"`
	Present bool     `json:"present"` // in the answer
	Filters []Filter `json:"filters"`
}

// Filter is a filter of a memo, checked against a notification.
type Filter struct {
	Covers bool    `json:"covers"`
	Checks []Check `json:"checks"`
}

func (s *server) explain(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, _ := s.read(s.call(r), q.Get("n"))
	var memo *store.Memo
	for _, st := range c.Set.Stores {
		if st.Source == q.Get("store") {
			for _, m := range st.Memos {
				if m.Slug == q.Get("slug") {
					memo = m
				}
			}
		}
	}
	if memo == nil {
		fail(w, errors.New("No such memo"), http.StatusNotFound)
		return
	}
	n := c.Read.Notification
	out := Explanation{Absent: memo.Absent(), Filters: []Filter{}}
	for _, f := range memo.Filters {
		ff := Filter{Covers: c.Env.Compile(f).Covers(n), Checks: []Check{}}
		for _, k := range f.Constraints {
			// One constraint at a time: a filter with several of a name
			// can fail where each holds on its own, which Covers shows.
			holds := c.Env.Compile(ql.Filter{Constraints: []ql.Constraint{k}}).Covers(n)
			have := n.Values(k.Name)
			if have == nil {
				have = []string{}
			}
			ff.Checks = append(ff.Checks, Check{constraint(k), holds, have})
		}
		out.Present = out.Present || ff.Covers
		out.Filters = append(out.Filters, ff)
	}
	out.Present = out.Present && !out.Absent
	reply(w, out)
}

// hashes returns the hash of each store file, so the page notices when
// one changes.
func (s *server) hashes(w http.ResponseWriter, _ *http.Request) {
	out := map[string]string{}
	for _, p := range s.svc.Current().Stores {
		if strings.HasPrefix(p, transport.Embed) {
			continue
		}
		if src, err := os.ReadFile(p); err == nil {
			out[p] = transport.Hash(src)
		}
	}
	reply(w, out)
}

func (s *server) show(w http.ResponseWriter, r *http.Request) {
	sh, err := s.svc.Show(r.URL.Query().Get("store"), r.URL.Query().Get("slug"))
	if err != nil {
		fail(w, err, http.StatusBadRequest)
		return
	}
	reply(w, sh)
}

type memoEdit struct {
	Store        string           `json:"store"`
	Hash         string           `json:"hash"`
	Memo         string           `json:"memo"`
	Pragmas      []transport.Item `json:"pragmas"`
	Annotations  []transport.Item `json:"annotations"`
	Instructions string           `json:"instructions"`
	BeforeMemo   string           `json:"before_memo"`
	AfterMemo    string           `json:"after_memo"`
}

var errNoHash = errors.New("An edit needs the hash of the file it was made on")

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Header.Get("Content-Type") != "application/json" {
		fail(w, errors.New("Expected application/json"), http.StatusUnsupportedMediaType)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		fail(w, err, http.StatusBadRequest)
		return false
	}
	return true
}

func (s *server) writeMemo(w http.ResponseWriter, r *http.Request) {
	var in memoEdit
	if !decode(w, r, &in) {
		return
	}
	if in.Hash == "" {
		fail(w, errNoHash, http.StatusBadRequest)
		return
	}
	h, err := s.svc.WriteMemo(in.Store, in.Hash, transport.MemoEdit{Slug: in.Memo, Pragmas: in.Pragmas, Annotations: in.Annotations,
		Instructions: in.Instructions, BeforeMemo: in.BeforeMemo, AfterMemo: in.AfterMemo})
	edited(w, h, err)
}

func (s *server) deleteMemo(w http.ResponseWriter, r *http.Request) {
	var in memoEdit
	if !decode(w, r, &in) {
		return
	}
	if in.Hash == "" {
		fail(w, errNoHash, http.StatusBadRequest)
		return
	}
	h, err := s.svc.DeleteMemo(in.Store, in.Hash, in.Memo)
	edited(w, h, err)
}

func edited(w http.ResponseWriter, hash string, err error) {
	switch {
	case errors.Is(err, transport.ErrChanged):
		fail(w, err, http.StatusConflict)
	case err != nil:
		fail(w, err, http.StatusUnprocessableEntity)
	default:
		reply(w, map[string]string{"hash": hash})
	}
}
