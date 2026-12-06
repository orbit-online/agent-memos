package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/orbit-online/agent-memos/internal/txtar"
)

func TestSlugify(t *testing.T) {
	seen := map[string]int{}
	for _, c := range [][2]string{
		{"`memo lint`", "memo-lint"},
		{"`--format`", "-format"},
		{"`store/docs`", "storedocs"},
		{"`$schema`", "schema"},
		{"`agent-memos.path`", "agent-memospath"},
		{"Date and time types", "date-and-time-types"},
		{"`write_memo`", "write_memo"},
		{"Versions", "versions"},
		{"Versions", "versions_1"},
	} {
		if got := unique(slugify(c[0]), seen); got != c[1] {
			t.Errorf("%s: %q, want %q", c[0], got, c[1])
		}
	}
}

func TestMemoSlug(t *testing.T) {
	for _, c := range [][2]string{
		{"cli/memo-lint", "cli-memo-lint"},
		{"cli/-format", "cli-format"},
		{"mcp/write_memo", "mcp-write-memo"},
		{"spec/query-language/versions_1", "spec-query-language-versions-1"},
	} {
		if got := memoSlug(c[0]); got != c[1] {
			t.Errorf("%s: %q, want %q", c[0], got, c[1])
		}
	}
}

var pages = []Page{
	{"cli.md", "# Command line\n\nSee [config](config.md#keys) and [txtar](spec/encodings/txtar.md#storedocs).\n\n" +
		"## `memo lint`\n\nLints.\n\n```\n# not a heading\n-- a/instructions --\n```\n\nRun `memo:list:N` and `memo:get:topic=x`.\n"},
	{"problems.md", "# Problems\n\n## Store problems\n\n### `import`\n\nAn import of a name\nno store has.\n\nMore.\n"},
	{"spec/encodings/txtar.md", "# txtar\n\n## `store/properties`\n\nSee [Key-value](#key-value) and [memo](../memo.md#name).\n\n" +
		"| Key | Repeats | Value |\n|---|---|---|\n| `version` | no | The version ([Versions](../memo.md#versions)). |\n"},
	{"spec/memo.md", "# memo\n\n## Pragmas\n\n| Pragma | Repeats | Value |\n|---|---|---|\n| `filter` | yes | A filter. |\n"},
}

// Generating twice gives the same files; the store decodes without
// problems, instructions with marker lines and headings in code blocks
// included, and holds no lookups.
func TestGenerate(t *testing.T) {
	memo, hover, err := generate(pages)
	if err != nil {
		t.Fatal(err)
	}
	memo2, hover2, err := generate(pages)
	if err != nil || !bytes.Equal(memo, memo2) || !bytes.Equal(hover, hover2) {
		t.Fatalf("a second run differs: %v", err)
	}
	s, problems := txtar.Decode(memo, "docs.memo")
	if len(problems) > 0 {
		t.Fatalf("problems: %v\n%s", problems, memo)
	}
	got := map[string]string{}
	for _, m := range s.Memos {
		got[m.Filters[0].String()] = m.Instructions
	}
	base := Base
	for value, want := range map[string]string{
		"doc=cli/command-line":  "See [config](" + base + "docs/config.md#keys) and [txtar](" + base + "spec/encodings/txtar.md#storedocs).",
		"doc=cli/memo-lint":     "Lints.\n\n```\n# not a heading\n-- a/instructions --\n```\n\nRun memo:list:N and memo:get:topic=x.",
		"doc=problems/import":   "An import of a name\nno store has.\n\nMore.",
		"doc=problems/problems": "- Store problems: memo:get:doc=problems/store-problems",
		"doc=spec/txtar/txtar":  "- `store/properties`: memo:get:doc=spec/txtar/storeproperties",
		"doc=spec/memo/pragmas": "| Pragma | Repeats | Value |\n|---|---|---|\n| `filter` | yes | A filter. |",
		"doc=spec/txtar/storeproperties": "See [Key-value](" + base + "spec/encodings/txtar.md#key-value) and [memo](" + base + "spec/memo.md#name).\n\n" +
			"| Key | Repeats | Value |\n|---|---|---|\n| `version` | no | The version ([Versions](" + base + "spec/memo.md#versions)). |",
	} {
		if got[value] != want {
			t.Errorf("%s: %q, want %q", value, got[value], want)
		}
	}
	if len(got) != 9 {
		t.Errorf("%d memos, want 9: %v", len(got), got)
	}
	for _, want := range []string{
		`"import": "An import of a name\nno store has."`,
		`"store/properties": "See [Key-value](` + base + `spec/encodings/txtar.md#key-value)`,
		`{"store/properties", "version"}: "The version ([Versions](` + base + `spec/memo.md#versions)).",`,
		`{"pragmas", "filter"}: "A filter.",`,
	} {
		if !strings.Contains(strings.Join(strings.Fields(string(hover)), " "), want) {
			t.Errorf("internal/lsp/docs_gen.go has no %s:\n%s", want, hover)
		}
	}
}
