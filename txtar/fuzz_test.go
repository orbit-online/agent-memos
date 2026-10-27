package txtar

import (
	"encoding/base64"
	"os"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// Go native fuzzing, seeded from conformance/txtar.yaml: decoding never
// panics, is a fixpoint, and locates every problem inside the file.
func FuzzDecode(f *testing.F) {
	src, err := os.ReadFile("../conformance/txtar.yaml")
	if err != nil {
		f.Fatal(err)
	}
	var cases []txtarCase
	if err := yaml.Unmarshal(src, &cases); err != nil {
		f.Fatal(err)
	}
	for _, c := range cases {
		file := []byte(c.Store)
		if c.Base64 != "" {
			file, _ = base64.StdEncoding.DecodeString(c.Base64)
		}
		f.Add(file)
	}
	env := ql.NewEnv(ql.DefaultTypes, "/home/u")
	f.Fuzz(func(t *testing.T, file []byte) {
		s, ps := Decode(file, "fuzz")
		ps = append(ps, Lint(file, "fuzz", "fuzz")...)
		if s != nil {
			set := store.Load([]*store.Store{s}, nil)
			ps = append(ps, set.Lint(env)...)
		}
		if s != nil && Writable(s) == "" {
			again := Encode(s)
			s2, ps2 := Decode(again, "fuzz")
			if s2 == nil || len(ps2) > 0 || canon(s) != canon(s2) {
				t.Fatalf("not a fixpoint: %v\n%s\nre-decoded\n%s\nfrom\n%s", ps2, canon(s), canonOrNil(s2), again)
			}
		}
		lines := Lines(file)
		for _, p := range ps {
			if p.Line < 0 || p.Line > len(lines) || p.Col > 0 && (p.Line == 0 || p.Col < 1 || p.EndCol < p.Col || p.EndCol > len(lines[p.Line-1].Text)+1) {
				t.Fatalf("%s: location %+v outside the file", p.Detail(), p.Loc)
			}
		}
	})
}

func canonOrNil(s *store.Store) string {
	if s == nil {
		return "(omitted)"
	}
	return canon(s)
}

// The syntax tree of any file prints back as the file.
func FuzzParse(f *testing.F) {
	src, err := os.ReadFile("../conformance/txtar.yaml")
	if err != nil {
		f.Fatal(err)
	}
	var cases []txtarCase
	if err := yaml.Unmarshal(src, &cases); err != nil {
		f.Fatal(err)
	}
	for _, c := range cases {
		f.Add([]byte(c.Store))
	}
	f.Fuzz(func(t *testing.T, file []byte) {
		if n := Parse(file); n.String() != string(file) || len(n.Diags()) > 0 && n.Diags()[len(n.Diags())-1].Msg == parse.Unread {
			t.Fatalf("%q prints as %q, diagnostics %v", file, n.String(), n.Diags())
		}
	})
}
