// Command docgen generates what memo takes from its docs and specs, from
// the repository root (go generate in the root package):
//
//   - stores/docs.memo, the store embed:docs: a memo per heading of
//     docs/*.md and the specs, selected by doc=PAGE/ANCHOR.
//   - lsp/docs_gen.go: the hover texts of the txtar sections, their keys
//     and the problems, the first paragraph under their heading or their
//     row of a key table.
//
// It reads the docs as the site has them, filled in by
// nix/docs/generate.py, so it needs python3.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/txtar"
)

// Base is where a link's target is read, followed by its path in the
// repository.
const Base = "https://github.com/orbit-online/agent-memos/blob/main/"

// specs are the specs on the site, in the order of its navigation.
var specs = []string{"spec/memo.md", "spec/encodings/txtar.md"}

// keyTables are the tables that define the keys of a txtar section: the
// page, the heading the table is under, and the section.
var keyTables = [][3]string{
	{"spec/encodings/txtar.md", "`store/properties`", "store/properties"},
	{"spec/encodings/txtar.md", "`store/imports`", "store/imports"},
	{"spec/encodings/txtar.md", "`store/values/dynamic`", "store/values/dynamic"},
	{"spec/memo.md", "Pragmas", "pragmas"},
	{"spec/memo.md", "Annotations", "annotations"},
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("docgen: ")
	tmp, err := os.MkdirTemp("", "docgen")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmp)
	site := filepath.Join(tmp, "docs")
	cmd := exec.Command("python3", "-I", "nix/docs/generate.py", ".", site)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatalf("nix/docs/generate.py: %v", err)
	}
	pages, err := readSite(site)
	if err != nil {
		log.Fatal(err)
	}
	memo, hover, err := generate(pages)
	if err != nil {
		log.Fatal(err)
	}
	for name, b := range map[string][]byte{"stores/docs.memo": memo, "lsp/docs_gen.go": hover} {
		if err := os.WriteFile(name, b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// Page is a page of the site: its path there and its text.
type Page struct {
	Path string
	Text string
}

// readSite reads the pages of the assembled site: index.md, the other
// docs in name order, then the specs.
func readSite(dir string) ([]Page, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, n := range names {
		paths = append(paths, filepath.Base(n))
	}
	slices.SortFunc(paths, func(a, b string) int {
		if (a == "index.md") != (b == "index.md") {
			if a == "index.md" {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	var out []Page
	for _, p := range append(paths, specs...) {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			return nil, err
		}
		out = append(out, Page{p, string(b)})
	}
	return out, nil
}

// section is a heading and the lines up to the next heading.
type section struct {
	level  int
	title  string // as written
	anchor string
	body   []string
}

var (
	headingRE  = regexp.MustCompile(`^(#{1,6}) +(.*?)[ \t]*$`)
	linkRE     = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	codeRE     = regexp.MustCompile("^`([^`]+)`$")
	dashRE     = regexp.MustCompile(`[-\s]+`)
	nonKebabRE = regexp.MustCompile(`[^a-z0-9]+`)
	schemeRE   = regexp.MustCompile(`^[a-z]+:`)
)

// sections splits a page at its headings, outside fenced code blocks.
func sections(text string) []section {
	var out []section
	fence := ""
	seen := map[string]int{}
	for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		t := strings.TrimLeft(l, " ")
		if fence == "" && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
			fence = t[:3]
		} else if fence != "" && strings.HasPrefix(t, fence) {
			fence = ""
		} else if m := headingRE.FindStringSubmatch(l); m != nil && fence == "" {
			out = append(out, section{level: len(m[1]), title: m[2], anchor: unique(slugify(m[2]), seen)})
			continue
		}
		if len(out) > 0 {
			out[len(out)-1].body = append(out[len(out)-1].body, l)
		}
	}
	return out
}

// slugify is the anchor Python-Markdown's toc extension gives a heading
// of ASCII text with no markup but code spans.
func slugify(title string) string {
	var b strings.Builder
	for _, c := range strings.ReplaceAll(title, "`", "") {
		if c == '_' || c == '-' || c == ' ' || c == '\t' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			b.WriteRune(c)
		}
	}
	s := strings.ToLower(strings.TrimSpace(b.String()))
	return dashRE.ReplaceAllString(s, "-")
}

// memoSlug turns a doc value into a kebab-case memo slug: page and anchor
// joined by a hyphen, anything but lowercase letters and digits a hyphen.
func memoSlug(value string) string {
	return strings.Trim(nonKebabRE.ReplaceAllString(strings.ToLower(value), "-"), "-")
}

// unique numbers a repeated anchor of a page as the toc extension does.
func unique(a string, seen map[string]int) string {
	n, ok := seen[a]
	seen[a] = n + 1
	if !ok {
		return a
	}
	for {
		c := fmt.Sprintf("%s_%d", a, n)
		if _, ok := seen[c]; !ok {
			seen[c] = 1
			return c
		}
		n++
	}
}

// repoPath is the path in the repository of a page of the site.
func repoPath(page string) string {
	if strings.HasPrefix(page, "spec/") {
		return page
	}
	return path.Join("docs", page)
}

// docPage is PAGE of doc=PAGE/ANCHOR.
func docPage(page string) string {
	return strings.TrimSuffix(strings.Replace(page, "encodings/", "", 1), ".md")
}

// absolute rewrites the relative links of text on page to Base.
func absolute(text, page string) string {
	return linkRE.ReplaceAllStringFunc(text, func(m string) string {
		href := m[2 : len(m)-1]
		if schemeRE.MatchString(href) {
			return m
		}
		p, frag, _ := strings.Cut(href, "#")
		target := page
		if p != "" {
			target = path.Join(path.Dir(page), p)
		}
		if frag != "" {
			frag = "#" + frag
		}
		return "](" + Base + repoPath(target) + frag + ")"
	})
}

// defuse drops the backticks around the lookups of text, so the docs
// read as the stores write lookups they don't run.
func defuse(text string) string {
	ls := ql.FindLookups([]byte(text))
	for i := len(ls) - 1; i >= 0; i-- {
		sp := ls[i].Span
		text = text[:sp.Start] + text[sp.Start+1:sp.End-1] + text[sp.End:]
	}
	return text
}

// trim drops the leading and trailing blank lines.
func trim(lines []string) []string {
	blank := func(l string) bool { return strings.TrimSpace(l) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// paragraph is the first paragraph of a section.
func paragraph(body []string) string {
	lines := trim(body)
	if i := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "" }); i >= 0 {
		lines = lines[:i]
	}
	return strings.Join(lines, "\n")
}

// keyRows returns the keys of the first table of a section, with their
// last cell.
func keyRows(body []string) map[string]string {
	out := map[string]string{}
	for _, l := range body {
		if !strings.HasPrefix(l, "|") {
			if len(out) > 0 {
				break
			}
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(l), "|"), " | ")
		if m := codeRE.FindStringSubmatch(strings.TrimSpace(cells[0])); m != nil {
			out[m[1]] = strings.TrimSpace(cells[len(cells)-1])
		}
	}
	return out
}

// generate returns stores/docs.memo and lsp/docs_gen.go.
func generate(pages []Page) (memo, hover []byte, err error) {
	s := &store.Store{
		Name:        "memo/docs",
		Description: "The documentation of memo: a memo per section of its docs and specs.",
		Version:     store.Versions[len(store.Versions)-1],
		Types:       []store.Typing{{Name: "doc", Type: "string"}},
		NameDocs:    []store.Documentation{{Name: "doc", Text: "A section of memo's docs or specs: its page without .md and encodings/, and its anchor"}},
	}
	sectionDocs, keyDocs, problemDocs := map[string]string{}, map[[2]string]string{}, map[string]string{}
	for _, p := range pages {
		secs := sections(p.Text)
		var trail []string // titles of the enclosing headings
		for i, sec := range secs {
			trail = append(trail[:min(len(trail), sec.level-1)], strings.ReplaceAll(sec.title, "`", ""))
			value := docPage(p.Path) + "/" + sec.anchor
			text := strings.Join(trim(sec.body), "\n")
			if text == "" {
				// A heading right above its first subheading lists its
				// subsections, so the memo isn't absent.
				var subs []string
				for _, sub := range secs[i+1:] {
					if sub.level <= sec.level {
						break
					}
					if sub.level == sec.level+1 {
						subs = append(subs, "- "+sub.title+": memo:get:doc="+docPage(p.Path)+"/"+sub.anchor)
					}
				}
				text = strings.Join(subs, "\n")
			}
			if text == "" {
				return nil, nil, fmt.Errorf("%s: %s has no text", p.Path, sec.title)
			}
			f := ql.Filter{Constraints: []ql.Constraint{{Name: "doc", Op: ql.Eq, Value: ql.Value{Items: []ql.Item{ql.Lit(value)}}}}}
			s.Memos = append(s.Memos, &store.Memo{
				Slug:         memoSlug(value),
				Filters:      []ql.Filter{f},
				Instructions: defuse(absolute(text, p.Path)),
			})
			s.ValueDocs = append(s.ValueDocs, store.Documentation{Name: "doc", Value: &f.Constraints[0].Value, Text: strings.Join(trail, " > ")})

			name := ""
			if m := codeRE.FindStringSubmatch(sec.title); m != nil {
				name = m[1]
			}
			switch {
			case name != "" && p.Path == "spec/encodings/txtar.md":
				sectionDocs[name] = absolute(paragraph(sec.body), p.Path)
			case name != "" && p.Path == "problems.md":
				problemDocs[name] = absolute(paragraph(sec.body), p.Path)
			}
			for _, kt := range keyTables {
				if kt[0] == p.Path && kt[1] == sec.title {
					for k, v := range keyRows(sec.body) {
						keyDocs[[2]string{kt[2], k}] = absolute(v, p.Path)
					}
				}
			}
		}
	}
	if why := txtar.Writable(s); why != "" {
		return nil, nil, fmt.Errorf("stores/docs.memo: %s", why)
	}
	memo = txtar.Encode(s)

	var b bytes.Buffer
	b.WriteString("// Code generated by internal/docgen from docs/ and spec/; DO NOT EDIT.\n\npackage lsp\n\n")
	b.WriteString("// The hover texts of txtar sections, of their keys, and of problems:\n// the first paragraph under their heading, or their row of a key table.\nvar (\n")
	fmt.Fprintf(&b, "sectionDocs = map[string]string{\n")
	for _, k := range sortedKeys(sectionDocs) {
		fmt.Fprintf(&b, "%q: %q,\n", k, sectionDocs[k])
	}
	fmt.Fprintf(&b, "}\nkeyDocs = map[[2]string]string{\n")
	keys := make([][2]string, 0, len(keyDocs))
	for k := range keyDocs {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [2]string) int { return strings.Compare(a[0]+"\n"+a[1], b[0]+"\n"+b[1]) })
	for _, k := range keys {
		fmt.Fprintf(&b, "{%q, %q}: %q,\n", k[0], k[1], keyDocs[k])
	}
	fmt.Fprintf(&b, "}\nproblemDocs = map[string]string{\n")
	for _, k := range sortedKeys(problemDocs) {
		fmt.Fprintf(&b, "%q: %q,\n", k, problemDocs[k])
	}
	b.WriteString("}\n)\n")
	hover, err = format.Source(b.Bytes())
	return memo, hover, err
}

func sortedKeys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
