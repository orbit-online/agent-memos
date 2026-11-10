package txtar

import (
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

type memoCase struct {
	Filters      []string
	Before       []string
	After        []string
	Disabled     *bool
	Rationale    []string
	Instructions *string
	Ext          []string
}

type txtarCase struct {
	Rule      string
	Name      string
	Store     string
	Base64    string `yaml:"store_base64"`
	Omitted   bool
	StoreName *string `yaml:"store_name"`
	Desc      *string `yaml:"description"`
	Ext       []string
	Imports   []string
	Types     []string
	Docs      []string
	Static    []string
	Dynamic   map[string][]string
	Programs  map[string]string
	Memos     []string
	Memo      map[string]memoCase
	Problems  []string
}

func problemKeys(ps []store.Problem) []string {
	out := []string{}
	for _, p := range ps {
		k := p.Name
		if p.Where != "" {
			k += " " + p.Where
			if p.Line > 0 {
				k += fmt.Sprintf(":%d", p.Line)
			}
		}
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func strs[T any](xs []T, f func(T) string) []string {
	out := []string{}
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func TestConformance(t *testing.T) {
	src, err := os.ReadFile("../conformance/txtar.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cases []txtarCase
	if err := yaml.Unmarshal(src, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Rule+"/"+c.Name, func(t *testing.T) {
			file := []byte(c.Store)
			if c.Base64 != "" {
				file, _ = base64.StdEncoding.DecodeString(c.Base64)
			}
			s, ps := Decode(file, "test.memo")
			check := func(what string, got, want []string) {
				t.Helper()
				if want != nil && !slices.Equal(got, want) {
					t.Errorf("%s %q, want %q", what, got, want)
				}
			}
			slices.Sort(c.Problems)
			check("problems", problemKeys(ps), c.Problems)
			if (s == nil) != c.Omitted {
				t.Fatalf("omitted %v, want %v", s == nil, c.Omitted)
			}
			if s == nil {
				return
			}
			if c.StoreName != nil && s.Name != *c.StoreName {
				t.Errorf("name %q, want %q", s.Name, *c.StoreName)
			}
			if c.Desc != nil && s.Description != *c.Desc {
				t.Errorf("description %q, want %q", s.Description, *c.Desc)
			}
			check("imports", strs(s.Imports, func(i store.Import) string { return i.Alias + "=" + i.Name }), c.Imports)
			prop := func(p store.Property) string { return p.Key + "=" + p.Value }
			check("ext", strs(s.Ext, prop), c.Ext)
			check("types", strs(s.Types, func(t store.Typing) string { return t.Name + "=" + t.Type }), c.Types)
			doc := func(d store.Documentation) string {
				v := d.Name
				if d.Value != nil {
					v += "=" + d.Value.String()
				}
				if d.Text != "" {
					v += " # " + d.Text
				}
				return v
			}
			check("docs", append(strs(s.NameDocs, doc), strs(s.ValueDocs, doc)...), c.Docs)
			check("static", strs(s.Static, func(a store.Static) string { return a.Raw() }), c.Static)
			if c.Dynamic != nil {
				got := map[string][]string{}
				for name, inj := range s.Injectors {
					got[name] = inj.Argv
				}
				if !reflect.DeepEqual(got, c.Dynamic) {
					t.Errorf("dynamic %q, want %q", got, c.Dynamic)
				}
			}
			if c.Programs != nil && !maps.Equal(s.Programs, c.Programs) {
				t.Errorf("scripts %q, want %q", s.Programs, c.Programs)
			}
			check("memos", strs(s.Memos, func(m *store.Memo) string { return m.Slug }), c.Memos)
			for slug, want := range c.Memo {
				i := slices.IndexFunc(s.Memos, func(m *store.Memo) bool { return m.Slug == slug })
				if i < 0 {
					t.Errorf("no memo %s", slug)
					continue
				}
				m := s.Memos[i]
				check(slug+" filters", strs(m.Filters, ql.Filter.String), want.Filters)
				check(slug+" before", strs(m.Before, store.Ref.String), want.Before)
				check(slug+" after", strs(m.After, store.Ref.String), want.After)
				check(slug+" rationale", m.Rationale, want.Rationale)
				check(slug+" ext", strs(m.Ext, prop), want.Ext)
				if want.Disabled != nil && m.Disabled != *want.Disabled {
					t.Errorf("%s disabled %v", slug, m.Disabled)
				}
				if want.Instructions != nil && m.Instructions != *want.Instructions {
					t.Errorf("%s instructions %q, want %q", slug, m.Instructions, *want.Instructions)
				}
			}
		})
	}
}
