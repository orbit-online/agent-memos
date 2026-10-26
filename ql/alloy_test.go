package ql

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

// Differential tests against models/query_language.als: instances the
// model generated (models/instances/export) with the model's answers.
//
// The mapping: each value atom is a full-date, numbered in the model's
// order, so ordering and equality agree for ordered names and equality
// for string ones. A glob atom matches an arbitrary set of values, which
// is what a set constraint of those values matches. Covers is compared
// everywhere. Overlaps only where every attribute name the notification
// lacks has an `=` constraint: the model completes with its value atoms
// only, the implementation with every value of the type.

type alloyConstraint struct {
	Name, Op, Shape string
	Vals            []string
}

type alloyInstance struct {
	Names []struct {
		ID      string
		Ordered bool
	}
	Values        []string
	Globs         map[string][]string
	Filters       [][]alloyConstraint
	Notifications [][][2]string
	Covers        [][2]int
	Overlaps      [][2]int
}

func TestAlloyInstances(t *testing.T) {
	src, err := os.ReadFile("../conformance/alloy/query-language.json")
	if err != nil {
		t.Fatal(err)
	}
	var instances []alloyInstance
	if err := json.Unmarshal(src, &instances); err != nil {
		t.Fatal(err)
	}
	ops := map[string]Op{"Eq": Eq, "Ne": Ne, "Lt": Lt, "Le": Le, "Gt": Gt, "Ge": Ge}
	compared := 0
	for i, in := range instances {
		date := map[string]string{}
		for j, v := range in.Values {
			date[v] = fmt.Sprintf("2026-01-%02d", j+1)
		}
		ordered := map[string]bool{}
		for _, n := range in.Names {
			ordered[n.ID] = n.Ordered
		}
		env := NewEnv(func(name string) Type {
			if ordered[name] {
				return FullDate
			}
			return String
		}, "/home/u")
		for fi, cs := range in.Filters {
			var f Filter
			eq := map[string]bool{}
			for _, c := range cs {
				k := Constraint{Name: c.Name, Op: ops[c.Op], Value: Value{Set: c.Shape == "SetOf"}}
				for _, p := range c.Vals {
					if v, ok := date[p]; ok {
						k.Value.Items = append(k.Value.Items, Lit(v))
						continue
					}
					k.Value.Set = true // a glob: the set of what it matches
					for _, v := range in.Globs[p] {
						k.Value.Items = append(k.Value.Items, Lit(date[v]))
					}
				}
				eq[c.Name] = eq[c.Name] || k.Op == Eq
				f.Constraints = append(f.Constraints, k)
			}
			m := env.Compile(f)
			for ni, attrs := range in.Notifications {
				var as []Attr
				has := map[string]bool{}
				for _, a := range attrs {
					as = append(as, Attr{a[0], date[a[1]]})
					has[a[0]] = true
				}
				n := NewNotification(as...)
				pair := [2]int{fi, ni}
				what := fmt.Sprintf("instance %d, filter %s, notification %v", i, f, as)
				if got, want := m.Covers(n), slices.Contains(in.Covers, pair); got != want {
					t.Errorf("%s: covers %v, the model says %v", what, got, want)
				}
				comparable := true
				for _, c := range f.Constraints {
					comparable = comparable && (has[c.Name] || eq[c.Name])
				}
				if comparable {
					compared++
					if got, want := overlaps(m, n), slices.Contains(in.Overlaps, pair); got != want {
						t.Errorf("%s: overlaps %v, the model says %v", what, got, want)
					}
				}
			}
		}
	}
	t.Logf("%d instances; overlaps compared on %d pairs", len(instances), compared)
}
