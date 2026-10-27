package store_test

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/txtar"
)

type setCase struct {
	Rule     string
	Name     string
	Stores   []string
	Memos    []string
	Edges    []string
	Problems []string
	Injected []string
	Types    map[string]string
	Skip     string
}

func TestConformance(t *testing.T) {
	src, err := os.ReadFile("../conformance/store-model.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cases []setCase
	if err := yaml.Unmarshal(src, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Rule+"/"+c.Name, func(t *testing.T) {
			if c.Skip != "" {
				t.Skip(c.Skip)
			}
			var stores []*store.Store
			var problems []store.Problem
			for i, file := range c.Stores {
				s, ps := txtar.Decode([]byte(file), fmt.Sprintf("store-%d", i+1))
				problems = append(problems, ps...)
				if s != nil {
					stores = append(stores, s)
					if len(s.Injectors) > 0 && runtime.GOOS == "windows" {
						t.Skip("scripts are shell scripts")
					}
				}
			}
			set := store.Load(stores, problems)
			if c.Injected != nil {
				env := set.Env(ql.NewEnv(ql.DefaultTypes, "/home/u"))
				call := env.Read(nil, set.Inject(store.Caller{Transport: "cli"}), nil)
				got := []string{}
				for _, a := range call.Notification.Attrs() {
					got = append(got, a.String())
				}
				if !slices.Equal(got, c.Injected) {
					t.Errorf("injected %q, want %q", got, c.Injected)
				}
			}
			for name, want := range c.Types {
				if got := set.Types(name).String(); got != want {
					t.Errorf("type of %s %s, want %s", name, got, want)
				}
			}
			label := func(e *store.Entry) string { return e.Store.Label() + " " + e.Memo.Slug }
			var memos, edges, names []string
			for _, e := range set.Memos {
				memos = append(memos, label(e))
			}
			for _, from := range set.Memos {
				for _, to := range set.Edges()[from] {
					edges = append(edges, label(from)+" -> "+label(to))
				}
			}
			for _, p := range set.Problems {
				names = append(names, p.Name)
			}
			slices.Sort(names)
			slices.Sort(c.Problems)
			slices.Sort(edges)
			slices.Sort(c.Edges)
			for _, chk := range []struct {
				what      string
				got, want []string
			}{{"memos", memos, c.Memos}, {"edges", edges, c.Edges}, {"problems", names, c.Problems}} {
				if chk.want != nil && !slices.Equal(chk.got, chk.want) && len(chk.got)+len(chk.want) > 0 {
					t.Errorf("%s %q, want %q", chk.what, chk.got, chk.want)
				}
			}
		})
	}
}
