package store

import (
	"slices"
	"strings"
)

// Entry is a memo of a loaded store.
type Entry struct {
	Store *Store
	Memo  *Memo
	Rank  int // place in store order
}

// Set is the loaded stores of a call, in store order, with their problems.
type Set struct {
	Stores   []*Store
	Problems []Problem
	Memos    []*Entry // present memos, in store order
	byName   map[string]*Store
	bySlug   map[*Store]map[string]*Entry
	claims   map[string]claim         // by attribute name, the last claimant's
	nameDocs map[string]Documentation // merged, by attribute name
	valDocs  map[string][]valueDoc    // merged, by attribute name
}

// CheckVersion applies Versions 1 to a store's version: false means the
// store is omitted as a whole, with the problem.
func CheckVersion(s *Store) (Problem, bool) {
	if slices.Contains(Versions, s.Version) {
		return Problem{}, true
	}
	return Problem{Name: PVersion, Source: s.Source, Store: s.Label(), Loc: s.Loc, Msg: "unsupported version " + s.Version.String()}, false
}

// Load checks the stores against each other: duplicate names, imports,
// types, documentation, filters and cycles. stores are the ones their
// encodings didn't reject; problems are the encodings' problems, kept in
// the result. What a problem omits is removed from the stores.
func Load(stores []*Store, problems []Problem) *Set {
	set := &Set{Problems: problems, byName: map[string]*Store{}, bySlug: map[*Store]map[string]*Entry{}}
	last := map[string]*Store{}
	for _, s := range stores {
		last[s.Name] = s
	}
	for _, s := range stores {
		if last[s.Name] != s { // the later store of a name replaces it
			set.problem(Problem{Name: PDuplicateStore, Source: s.Source, Store: s.Source, Loc: s.Loc, Msg: "store " + s.Name + " is loaded again later"})
			continue
		}
		set.byName[s.Name] = s
		set.Stores = append(set.Stores, s)
		set.bySlug[s] = map[string]*Entry{}
		for _, m := range s.Memos {
			if m.Absent() {
				continue
			}
			e := &Entry{Store: s, Memo: m, Rank: len(set.Memos)}
			set.Memos = append(set.Memos, e)
			set.bySlug[s][m.Slug] = e
		}
	}
	for _, s := range set.Stores {
		for _, im := range s.Imports {
			if _, ok := set.byName[im.Name]; !ok {
				set.problem(Problem{Name: PImport, Source: s.Source, Store: s.Label(), Loc: im.Loc, Msg: "imports " + im.Name + ", which isn't loaded"})
			}
		}
	}
	set.merge()
	set.findCycles()
	return set
}

func (set *Set) problem(p Problem) { set.Problems = append(set.Problems, p) }

// Resolve returns the present memo r refers to from store s, or nil.
func (set *Set) Resolve(s *Store, r Ref) *Entry {
	if t := set.Target(s, r); t != nil {
		return set.bySlug[t][r.Slug]
	}
	return nil
}

// Target returns the loaded store r refers into from store s, or nil.
func (set *Set) Target(s *Store, r Ref) *Store {
	if r.Alias == "" {
		return s
	}
	var target *Store
	for _, im := range s.Imports {
		if im.Alias == r.Alias {
			target = set.byName[im.Name]
		}
	}
	return target
}

// Edges returns, for each present memo, the memos its pragmas order after
// it: a before pragma X gives an edge to X, an after pragma X an edge from
// X.
func (set *Set) Edges() map[*Entry][]*Entry {
	out := map[*Entry][]*Entry{}
	for _, e := range set.Memos {
		for _, r := range e.Memo.Before {
			if t := set.Resolve(e.Store, r); t != nil {
				out[e] = append(out[e], t)
			}
		}
		for _, r := range e.Memo.After {
			if t := set.Resolve(e.Store, r); t != nil {
				out[t] = append(out[t], e)
			}
		}
	}
	return out
}

// Components returns the strongly connected component of each present
// memo, numbered in no particular order, and the components that are
// cycles.
func (set *Set) Components() (comp map[*Entry]int, cycles [][]*Entry) {
	edges := set.Edges()
	comp = map[*Entry]int{}
	index := map[*Entry]int{}
	low := map[*Entry]int{}
	onStack := map[*Entry]bool{}
	var stack []*Entry
	n, nc := 0, 0
	var visit func(*Entry)
	visit = func(v *Entry) {
		index[v], low[v] = n, n
		n++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range edges[v] {
			if _, seen := index[w]; !seen {
				visit(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] == index[v] {
			id := nc
			nc++
			var members []*Entry
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp[w] = id
				members = append(members, w)
				if w == v {
					break
				}
			}
			if len(members) > 1 {
				cycles = append(cycles, members)
			}
		}
	}
	for _, e := range set.Memos {
		if _, seen := index[e]; !seen {
			visit(e)
		}
	}
	return comp, cycles
}

func (set *Set) findCycles() {
	_, cycles := set.Components()
	for _, c := range cycles {
		slices.SortFunc(c, func(a, b *Entry) int { return a.Rank - b.Rank })
		parts := make([]string, len(c))
		for i, e := range c {
			parts[i] = e.Store.Label() + " " + e.Memo.Slug
		}
		set.problem(Problem{Name: PCycle, Source: c[0].Store.Source, Store: c[0].Store.Label(), Loc: c[0].Memo.Loc, Msg: strings.Join(parts, ", ")})
	}
}
