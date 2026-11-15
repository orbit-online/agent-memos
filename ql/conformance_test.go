package ql

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

type qlCase struct {
	Rule         string
	Name         string
	Filter       *string
	Notification *string
	Text         *string
	Types        map[string]string
	Omitted      []string
	Injected     []string
	Shadowed     []string
	Home         *string
	Dir          string
	Covers       *bool
	Overlaps     *bool
	Problem      *bool
	Attrs        []string
	Malformed    []string
	InjectedBad  []string `yaml:"injected_problems"`
	HomeProblem  bool     `yaml:"home_problem"`
	Windows      bool
	Lookups      []string
	Skip         string
}

func loadCases[T any](t testing.TB, path string) []T {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cs []T
	if err := yaml.Unmarshal(src, &cs); err != nil {
		t.Fatal(err)
	}
	return cs
}

func (c qlCase) env() Env {
	home := "/home/u"
	if c.Home != nil {
		home = *c.Home
	}
	e := NewEnv(c.typeOf, home)
	e.Omitted = func(name string) bool { return slices.Contains(c.Omitted, name) }
	return e
}

// typeOf types a case's names by its `types`; no store claims the rest,
// so they are strings (memo.md, Merging stores 3).
func (c qlCase) typeOf(name string) Type {
	t, ok := c.Types[name]
	if !ok {
		return String
	}
	i := slices.Index(typeText[:], t)
	if i < 0 {
		panic("unknown type " + t)
	}
	return Type(i)
}

func (c qlCase) call() Call {
	var inj []Injected
	add := func(store string, last bool, ws []string) {
		for _, w := range ws {
			a, _, ok := NewEnv(func(string) Type { return String }, "").readAttr([]byte(w), nil, new(bool))
			if !ok {
				panic("bad injected attribute " + w)
			}
			inj = append(inj, Injected{Attr: a, Store: store, Last: last})
		}
	}
	add("early", false, c.Shadowed)
	add("inj", true, c.Injected)
	return c.env().Read([]byte(*c.Notification), inj, nil)
}

func TestConformance(t *testing.T) {
	for _, c := range loadCases[qlCase](t, "../conformance/query-language.yaml") {
		t.Run(c.Rule+"/"+c.Name, func(t *testing.T) {
			if c.Skip != "" {
				t.Skip(c.Skip)
			}
			Windows = c.Windows
			defer func() { Windows = runtime.GOOS == "windows" }()
			switch {
			case c.Text != nil:
				got := []string{}
				for _, l := range FindLookups([]byte(*c.Text)) {
					got = append(got, map[LookupKind]string{List: "list", Get: "get"}[l.Kind]+
						map[bool]string{true: ":" + l.Arg}[l.Arg != ""])
				}
				if !slices.Equal(got, c.Lookups) {
					t.Errorf("lookups %q, want %q", got, c.Lookups)
				}
			case c.Filter != nil && c.Notification == nil:
				f, ds := ParseFilter([]byte(*c.Filter))
				if len(ds) == 0 {
					ds = Check(f, c.typeOf)
				}
				if (len(ds) > 0) != *c.Problem {
					t.Errorf("problem %v, want %v (%v)", len(ds) > 0, *c.Problem, ds)
				}
			case c.Filter != nil:
				f, ds := ParseFilter([]byte(*c.Filter))
				ds = append(ds, Check(f, c.typeOf)...)
				if len(ds) > 0 {
					t.Fatalf("filter has problems: %v", ds)
				}
				f.Dir = c.Dir
				call := c.call()
				m := c.env().Compile(f)
				if got := m.Covers(call.Notification); got != *c.Covers {
					t.Errorf("covers %v, want %v", got, *c.Covers)
				}
				if got, decided := m.Overlaps(call.Notification); got != *c.Overlaps || !decided {
					t.Errorf("overlaps %v (decided %v), want %v", got, decided, *c.Overlaps)
				}
			default:
				call := c.call()
				attrs := []string{}
				for _, a := range call.Notification.Attrs() {
					attrs = append(attrs, a.String())
				}
				mal := []string{}
				for _, m := range call.Malformed {
					mal = append(mal, fmt.Sprintf("%s: %s", m.ReasonText(), m.Written))
				}
				if !slices.Equal(attrs, c.Attrs) {
					t.Errorf("attrs %q, want %q", attrs, c.Attrs)
				}
				if !slices.Equal(mal, c.Malformed) {
					t.Errorf("malformed %q, want %q", mal, c.Malformed)
				}
				if c.InjectedBad != nil {
					bad := []string{}
					for _, a := range call.Injected {
						bad = append(bad, a.Store+" "+a.Raw())
					}
					if !slices.Equal(bad, c.InjectedBad) {
						t.Errorf("injected problems %q, want %q", bad, c.InjectedBad)
					}
				}
				if call.Home != c.HomeProblem {
					t.Errorf("home problem %v, want %v", call.Home, c.HomeProblem)
				}
			}
		})
	}
}
