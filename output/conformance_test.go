package output

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/txtar"
)

type outCase struct {
	Rule     string
	Name     string
	Stores   []string
	Lookup   string
	Injected []string
	Unscoped []string
	Dir      string
	Answer   string
}

// header is the store/properties section prepended to a store without
// one, with the name store-N.
const header = "-- store/properties --\nversion=1.0\nname=store-%d\n"

// load decodes txtar stores.
func load(files []string, env ql.Env, dir ...string) *store.Set {
	var stores []*store.Store
	var problems []store.Problem
	for i, f := range files {
		if !strings.HasPrefix(f, "-- store/properties --") {
			f = fmt.Sprintf(header, i+1) + f
		}
		s, ps := txtar.Decode([]byte(f), fmt.Sprintf("store-%d", i+1))
		problems = append(problems, ps...)
		if s != nil {
			if len(dir) > 0 {
				s.Dir = dir[0]
			}
			stores = append(stores, s)
		}
	}
	return store.Load(stores, problems)
}

// answerLookup carries out a lookup's text.
func answerLookup(set *store.Set, env ql.Env, lookup string, injected, unscoped []string) string {
	env = set.Env(env)
	var inj []ql.Injected
	for _, w := range injected {
		k, v, _ := strings.Cut(w, "=")
		inj = append(inj, ql.Injected{Attr: ql.Attr{Name: k, Value: v}, Last: true, Unscoped: slices.Contains(unscoped, k)})
	}
	switch {
	case strings.HasPrefix(lookup, "memo:get:"):
		read := env.Read([]byte(strings.TrimPrefix(lookup, "memo:get:")), inj, nil)
		return string(Get(Call{Set: set, Env: env, Read: read}))
	case lookup == "memo:list" || strings.HasPrefix(lookup, "memo:list:"):
		read := env.Read(nil, inj, nil)
		return string(List(Call{Set: set, Env: env, Read: read}, strings.TrimPrefix(strings.TrimPrefix(lookup, "memo:list"), ":")))
	}
	panic("unknown lookup " + lookup)
}

func loadOutCases(t testing.TB) []outCase {
	t.Helper()
	src, err := os.ReadFile("../conformance/output.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cases []outCase
	if err := yaml.Unmarshal(src, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestConformance(t *testing.T) {
	cases := loadOutCases(t)
	env := ql.NewEnv(ql.DefaultTypes, "/home/u")
	for _, c := range cases {
		t.Run(c.Rule+"/"+c.Name, func(t *testing.T) {
			got := answerLookup(load(c.Stores, env, c.Dir), env, c.Lookup, c.Injected, c.Unscoped)
			if got != c.Answer {
				t.Errorf("answer:\n%s\nwant:\n%s", got, c.Answer)
			}
		})
	}
}
