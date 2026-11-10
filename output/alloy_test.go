package output

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/orbit-online/agent-memos/ql"
)

// Differential tests against models/output.als and models/order.als:
// instances the models generated (models/instances/export) with the
// models' answers.

func readInstances[T any](t *testing.T, name string) []T {
	t.Helper()
	src, err := os.ReadFile("../conformance/alloy/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var out []T
	if err := json.Unmarshal(src, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

type alloyConstraint struct {
	Name, Op, Shape string
	Vals            []string
}

var alloyOps = map[string]ql.Op{"Eq": ql.Eq, "Ne": ql.Ne, "Lt": ql.Lt, "Le": ql.Le, "Gt": ql.Gt, "Ge": ql.Ge}

// Narrower is checked on constraints and never reads values, so each
// value atom is a literal of its own and each glob atom a glob of its
// own: sameness of patterns is all that maps.
func TestAlloyNarrower(t *testing.T) {
	type instance struct {
		Globs    []string
		Scopes   [][][]alloyConstraint
		Narrower [][2]int
	}
	pairs := 0
	for i, in := range readInstances[instance](t, "output") {
		item := func(p string) ql.Item {
			id := strings.ReplaceAll(p, "$", "")
			if slices.Contains(in.Globs, p) {
				return ql.Item{Bytes: id + "*", Special: append(make([]bool, len(id)), true)}
			}
			return ql.Lit(id)
		}
		scopes := make([]Scope, len(in.Scopes))
		for si, clauses := range in.Scopes {
			for _, cs := range clauses {
				var c Clause
				for _, k := range cs {
					v := ql.Value{Set: k.Shape == "SetOf"}
					for _, p := range k.Vals {
						v.Items = append(v.Items, item(p))
					}
					c = append(c, ql.Constraint{Name: k.Name, Op: alloyOps[k.Op], Value: v})
				}
				scopes[si] = append(scopes[si], c)
			}
		}
		for a := range scopes {
			for b := range scopes {
				pairs++
				if got, want := Narrower(scopes[a], scopes[b]), slices.Contains(in.Narrower, [2]int{a, b}); got != want {
					t.Errorf("instance %d: %s narrower than %s: %v, the model says %v", i, scopes[a], scopes[b], got, want)
				}
			}
		}
	}
	t.Logf("%d pairs of scopes", pairs)
}

// Each model scope becomes one clause with a constraint sK=x for itself
// and every scope broader than it, so narrower in Go is the model's
// broader. Blocks are memos that cover the call, in store order; hidden
// memos have a filter the call never matches and only carry pragmas.
func TestAlloyOrder(t *testing.T) {
	type instance struct {
		Scopes  []string
		Broader [][2]string
		Blocks  []struct{ ID, Scope string }
		Hidden  []string
		After   [][2]string
		Before  [][2]string
		Final   []string
	}
	slug := func(id string) string { return strings.ReplaceAll(id, "$", "") }
	all := readInstances[instance](t, "order")
	for i, in := range all {
		var call []string
		for _, s := range in.Scopes {
			call = append(call, slug(s)+"=x")
		}
		clause := func(s string) string {
			cs := []string{slug(s) + "=x"}
			for _, b := range in.Broader {
				if b[0] == s {
					cs = append(cs, slug(b[1])+"=x")
				}
			}
			return strings.Join(cs, " ")
		}
		var store strings.Builder
		memo := func(id, filter string) {
			fmt.Fprintf(&store, "-- %s/pragmas --\nfilter=%s\n", slug(id), filter)
			for _, a := range in.After {
				if a[0] == id {
					fmt.Fprintf(&store, "after=%s\n", slug(a[1]))
				}
			}
			for _, b := range in.Before {
				if b[0] == id {
					fmt.Fprintf(&store, "before=%s\n", slug(b[1]))
				}
			}
			fmt.Fprintf(&store, "-- %s/instructions --\n%s\n", slug(id), slug(id))
		}
		for _, b := range in.Blocks {
			memo(b.ID, clause(b.Scope))
		}
		for _, h := range in.Hidden {
			memo(h, "hidden=x")
		}
		answer := answerLookup(load([]string{store.String()}, env), env, "memo:get:"+strings.Join(call, " "), nil, nil)
		var got, want []string
		for _, l := range strings.Split(answer, "\n") {
			if strings.HasPrefix(l, "Block") {
				got = append(got, l)
			}
		}
		for _, b := range in.Final {
			want = append(want, slug(b))
		}
		if !slices.Equal(got, want) {
			t.Errorf("instance %d: order %v, the model says %v\nstore:\n%s\nanswer:\n%s", i, got, want, store.String(), answer)
		}
	}
	t.Logf("%d orders", len(all))
}
