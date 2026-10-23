package ql

import (
	"fmt"
	"os"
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
	Injected     []string
	Home         *string
	Covers       *bool
	Overlaps     *bool
	Problem      *bool
	Attrs        []string
	Malformed    []string
	HomeProblem  bool `yaml:"home_problem"`
	Lookups      []string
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
	return NewEnv(DefaultTypes, home)
}

func (c qlCase) call() Call {
	var inj []Attr
	for _, w := range c.Injected {
		a, _, ok := NewEnv(func(string) Type { return String }, "").readAttr([]byte(w), nil, new(bool))
		if !ok {
			panic("bad injected attribute " + w)
		}
		inj = append(inj, a)
	}
	return c.env().Read([]byte(*c.Notification), inj, nil)
}

func TestConformance(t *testing.T) {
	for _, c := range loadCases[qlCase](t, "../conformance/query-language.yaml") {
		t.Run(c.Rule+"/"+c.Name, func(t *testing.T) {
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
					ds = Check(f, DefaultTypes)
				}
				if (len(ds) > 0) != *c.Problem {
					t.Errorf("problem %v, want %v (%v)", len(ds) > 0, *c.Problem, ds)
				}
			case c.Filter != nil:
				f, ds := ParseFilter([]byte(*c.Filter))
				ds = append(ds, Check(f, DefaultTypes)...)
				if len(ds) > 0 {
					t.Fatalf("filter has problems: %v", ds)
				}
				call := c.call()
				m := c.env().Compile(f)
				if got := m.Covers(call.Notification); got != *c.Covers {
					t.Errorf("covers %v, want %v", got, *c.Covers)
				}
				if got := m.Overlaps(call.Notification); got != *c.Overlaps {
					t.Errorf("overlaps %v, want %v", got, *c.Overlaps)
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
				if call.Home != c.HomeProblem {
					t.Errorf("home problem %v, want %v", call.Home, c.HomeProblem)
				}
			}
		})
	}
}
