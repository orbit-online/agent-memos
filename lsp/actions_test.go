package lsp

import (
	"context"
	"slices"
	"strings"
	"testing"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/txtar"
)

// actions returns the server's diagnostics of the document at u and the
// code actions for all of them, by title, with the text each action's
// edit gives.
func actions(t interface{ Fatalf(string, ...any) }, s *Server, u uri.URI) ([]protocol.Diagnostic, map[string]string) {
	c := &captureClient{diags: map[uri.URI][]protocol.Diagnostic{}}
	ctx := protocol.WithClient(context.Background(), c)
	if err := s.publish(ctx); err != nil {
		t.Fatalf("publish: %v", err)
	}
	ds := c.diags[u]
	as, err := s.CodeAction(ctx, &protocol.CodeActionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Context: protocol.CodeActionContext{Diagnostics: ds}})
	if err != nil {
		t.Fatalf("code actions: %v", err)
	}
	text := s.docs[u]
	out := map[string]string{}
	for _, a := range as {
		ca := a.(*protocol.CodeAction)
		edits := ca.Edit.Changes[u]
		if len(edits) != 1 {
			t.Fatalf("%s: %d edits", ca.Title, len(edits))
		}
		start, ok1 := offsetOf(text, edits[0].Range.Start, s.utf8.Load())
		end, ok2 := offsetOf(text, edits[0].Range.End, s.utf8.Load())
		if !ok1 || !ok2 || start > end {
			t.Fatalf("%s: edit range %+v off the document", ca.Title, edits[0].Range)
		}
		out[ca.Title+" "+string(ca.Diagnostics[0].Code.(protocol.String))] = text[:start] + edits[0].NewText + text[end:]
	}
	return ds, out
}

// Each lint warning offers the scopes that can cover it; a problem
// offers none.
func TestIgnoreActions(t *testing.T) {
	const text = "-- store/properties --\n" +
		"version=1.0\n" +
		"name=d\n" +
		"colour=x\n" + // a problem
		"-- store/types --\n" +
		"k=string\n" +
		"\n" + // blank-line
		"-- a/annotations --\n" + // no-filter
		"rationale=x\n" +
		"-- a/instructions --\n" +
		"A.\n"
	u := uri.File("/tmp/d.memo")
	_, got := actions(t, newServer(u, text), u)
	want := map[string]string{
		"Ignore blank-line on this line blank-line": strings.Replace(text, "k=string\n", "k=string\n# lint-ignore blank-line\n", 1),
		"Ignore blank-line in this file blank-line": "# lint-ignore-file blank-line\n" + text,
		"Ignore no-filter in this memo no-filter":   strings.Replace(text, "-- a/annotations", "-- a/pragmas --\n# lint-ignore-memo no-filter\n-- a/annotations", 1),
		"Ignore no-filter in this file no-filter":   "# lint-ignore-file no-filter\n" + text,
	}
	for title, w := range want {
		if got[title] != w {
			t.Errorf("%s gives %q, want %q", title, got[title], w)
		}
	}
	for title := range got {
		if _, ok := want[title]; !ok {
			t.Errorf("unexpected action %s", title)
		}
	}
	// unused-ignore is ignored file-wide only, by adding to the
	// directive there, but not a lint-ignore-file's own.
	text2 := "# lint-ignore-file bom\n" + strings.Replace(text, "k=string", "# lint-ignore x\nk=string", 1)
	_, got = actions(t, newServer(u, text2), u)
	if w := strings.Replace(text2, "bom", "bom,unused-ignore", 1); got["Ignore unused-ignore in this file unused-ignore"] != w {
		t.Errorf("actions %q, want one giving %q", got, w)
	}
	n := 0
	for title := range got {
		if strings.HasSuffix(title, " unused-ignore") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("actions %q, want one for unused-ignore", got)
	}
}

// Every action's edit gives what txtar.AddIgnore writes, and ignores at
// least one warning of its name without adding any; ignoring every
// reported name file-wide leaves no warning.
func TestIgnoreActionsIgnore(t *testing.T) {
	u := uri.File("/tmp/d.memo")
	count := func(s *Server, name string) (n int) {
		a, _ := s.analysis()
		for _, w := range a.Warnings {
			if w.Name == name || name == "" {
				n++
			}
		}
		return n
	}
	rapid.Check(t, func(r *rapid.T) {
		lines := strings.Split(headed(rapid.OneOf(genDoc, genCRDoc)).Draw(r, "doc"), "\n")
		for range rapid.IntRange(0, 3).Draw(r, "directives") {
			d := rapid.SampledFrom([]string{"# lint-ignore ", "#lint-ignore-memo ", "# lint-ignore-file "}).Draw(r, "scope") +
				rapid.SampledFrom([]string{"blank-line", "no-filter", "empty", "unused-ignore", "bom", "x", "", "empty, blank-line"}).Draw(r, "names")
			lines = slices.Insert(lines, rapid.IntRange(0, len(lines)).Draw(r, "at"), d)
		}
		text := strings.Join(lines, "\n")
		s := newServer(u, text)
		s.utf8.Store(rapid.Bool().Draw(r, "utf8"))
		ds, got := actions(r, s, u)
		for title, after := range got {
			name := title[strings.LastIndexByte(title, ' ')+1:]
			scope := map[string]string{"line": txtar.IgnoreLine, "memo": txtar.IgnoreMemo, "file": txtar.IgnoreFile}[strings.Fields(title)[4]]
			written := false
			for l := range strings.Count(text, "\n") + 2 {
				to, err := txtar.AddIgnore([]byte(text), scope, name, l)
				written = written || err == nil && string(to) == after
			}
			if !written {
				r.Fatalf("%s gives %q, which AddIgnore doesn't write", title, after)
			}
			s2 := newServer(u, after)
			if n, m := count(s, name), count(s2, name); m >= n {
				r.Fatalf("%s: %d %s warnings, then %d, in %q", title, n, name, m, after)
			}
			if n, m := count(s, ""), count(s2, ""); m >= n {
				r.Fatalf("%s: %d warnings, then %d, in %q", title, n, m, after)
			}
		}
		var names []string
		for _, d := range ds {
			if n := string(d.Code.(protocol.String)); d.Severity == protocol.DiagnosticSeverityWarning && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		for _, n := range names {
			// The one name a file directive can have and still report
			// is unused-ignore, ignoring no other directive's.
			if to, err := txtar.AddIgnore([]byte(text), txtar.IgnoreFile, n, 0); err == nil {
				text = string(to)
			} else if n != txtar.PUnusedIgnore {
				r.Fatalf("ignoring %s: %v", n, err)
			}
		}
		a, _ := newServer(u, text).analysis()
		for _, w := range a.Warnings {
			if w.Msg != "lint-ignore-file unused-ignore ignores no warning" {
				r.Fatalf("%s left in %q", w.Detail(), text)
			}
		}
	})
}
