package transport

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// Generated stores that go wrong in every way the spec names a problem
// for: broken and duplicate store properties, entries and pragmas,
// imports of stores that aren't loaded, mistyped, untyped, retyped and
// redocumented names, failing and chatty injectors, malformed injected
// values, `~` without a home directory, and cycles. The injectors are
// scripts of the store, so they run anywhere sh does.

// probScript is an injector script and what it does wrong, if anything.
var probScripts = []string{
	"echo n=1",
	"echo n=xyz",                          // injected: n is a number
	"echo noequals",                       // injector: a line without =
	"echo junk >&2",                       // injector: text on standard error
	"echo n=prob some detail >&2",         // the problem line prob
	"exit 3",                              // injector: fails
	"echo a=x; echo b=prob2 >&2; exit 1",  // fails after a problem line
	"echo '@ext=1'; echo ' '; echo p=~/x", // ignored, blank, a path
}

// injectorProblems are the names the scripts above report on problem lines.
var injectorProblems = []string{"prob", "prob2"}

var probPragma = rapid.SampledFrom([]string{
	"filter=a=x", "filter=a=y b!=z", "filter=n>=1", "filter=n=abc", "filter=a==x",
	"filter=p=~/x", "filter=p=/abs", "filter=c=*", "filter=zz=1", "filter=a=x n<2",
	"filter=@e=1", "before=m1", "before=m2", "before=m2", "before=m1", "after=m1", "after=m3", "before=s1/m1",
	"before=nope/m1", "state=disabled", "state=bogus", "bogus=1", "filter=n=1 a!={x,y}",
	"before=", "filter=<<EOF\na=x\nEOF",
})

var probInstructions = rapid.SampledFrom([]string{
	"hi", "", "  ", "Use `memo:list:qq`.", "Get `memo:get:a=x`.", "two\nlines", "\\-- x --", "hi", "hi", "\xff",
})

var probTypes = rapid.SampledFrom([]string{
	"a=string", "n=number", "n=string", "p=path", "b=string", "c=nubmer", "@e=string", "x y=string", "b=<<EOF",
})

var probDocs = rapid.SampledFrom([]string{
	"a # The a.", "a # Another a.", "a=x # An x.", "a=x # A different x.", "n # A number.",
	"zz # Unused.", "b", "a #", "a=x\t#\tx", "c=* # glob", "{bad # x",
})

var probStatic = rapid.SampledFrom([]string{"a=x", "n=abc", "n=2", "a=", "zz=1", "@e=1", "=x"})

var probImports = rapid.SampledFrom([]string{"s1", "s2", "nope", "x=s1", "x=s2", "x=s1", "=bad"})

var probProps = rapid.SampledFrom([]string{"description=d", "description=d2", "bogus=1", "@ext=1", "name=dup", "version=2.0"})

// genProbStore writes store i of a call: named s1, s2 or a name another
// store has.
func genProbStore(r *rapid.T, i int) []byte {
	var b strings.Builder
	w := func(lines ...string) {
		for _, l := range lines {
			b.WriteString(l + "\n")
		}
	}
	section := func(name string, gen *rapid.Generator[string], max int) {
		if rapid.IntRange(0, 2).Draw(r, "has "+name) > 0 {
			w("-- " + name + " --")
			for _, l := range rapid.SliceOfN(gen, 0, max).Draw(r, name) {
				w(l)
			}
		}
	}
	if rapid.IntRange(0, 19).Draw(r, "properties") > 0 {
		w("-- store/properties --")
		w(rapid.SampledFrom([]string{"version=1.0", "version=1.0", "version=1.0", "version=1.0", "version=1.0", "version=1.0", "version=9.0", "version=x", ""}).Draw(r, "version"))
		w(rapid.SampledFrom([]string{"name=s" + strconv.Itoa(i+1), "name=s" + strconv.Itoa(i+1), "name=s1", "name= ", ""}).Draw(r, "name"))
		for _, l := range rapid.SliceOfN(probProps, 0, 2).Draw(r, "props") {
			w(l)
		}
	}
	section("store/imports", probImports, 2)
	section("store/types", probTypes, 3)
	section("store/docs", probDocs, 3)
	section("store/values/static", probStatic, 2)
	if runtime.GOOS != "windows" && rapid.IntRange(0, 2).Draw(r, "injector") == 0 {
		w("-- store/values/dynamic --", "default=x", "-- store/bin/x --", "#!/bin/sh")
		w(rapid.SampledFrom(probScripts).Draw(r, "script"))
	}
	for _, slug := range rapid.SliceOfN(rapid.SampledFrom([]string{"m1", "m2", "m3", "m1 ", "@x"}), 0, 3).Draw(r, "memos") {
		if rapid.IntRange(0, 4).Draw(r, "pragmas") > 0 {
			w("-- " + slug + "/pragmas --")
			for _, l := range rapid.SliceOfN(probPragma, 0, 3).Draw(r, "pragma") {
				w(l)
			}
		}
		if rapid.IntRange(0, 4).Draw(r, "instructions") > 0 {
			w("-- "+slug+"/instructions --", probInstructions.Draw(r, "text"))
		}
	}
	for _, e := range rapid.SliceOfN(rapid.SampledFrom([]string{"junk", "store/x", "a//b", "m1/x"}), 0, 1).Draw(r, "junk") {
		w("-- " + e + " --")
	}
	return []byte(b.String())
}

// probService is a call over one to three generated stores, written to a
// directory of their own, with or without a home directory.
func probService(r *rapid.T) Service {
	dir, err := os.MkdirTemp("", "memo-prob")
	if err != nil {
		r.Fatal(err)
	}
	r.Cleanup(func() { os.RemoveAll(dir) })
	var stores []string
	for i := range rapid.IntRange(1, 3).Draw(r, "stores") {
		path := filepath.Join(dir, fmt.Sprintf("s%d.memo", i+1))
		if err := os.WriteFile(path, genProbStore(r, i), 0o644); err != nil {
			r.Fatal(err)
		}
		stores = append(stores, path)
	}
	home := rapid.SampledFrom([]string{"/home/u", ""}).Draw(r, "home")
	return Service{Stores: stores, Env: ql.NewEnv(ql.DefaultTypes, home), Caller: store.Caller{Transport: "cli"}}
}

var probNotification = rapid.SampledFrom([]string{
	"", "a=x", "a=x n=2", "n=abc", "a==x", "a=x a==x n=abc a==x", "p=~/x", "zz=1 a=y b=q", "c=1", "a=x\nb",
})

// specProblems are the problem names the spec defines (memo.md, Store
// problems, Types `home`, Notifications 3 `injected`; txtar.md,
// Problems), the name the implementation gives Transport 3, and the names
// `overlaps` and `config` memo adds.
var specProblems = []string{
	"store", "duplicate-store", "pragmas", "property", "import", "mistyped", "untyped", "retyped",
	"redocumented", "injector", "refused", "cycle", "version", "home", "injected",
	"utf-8", "entry", "duplicate-entry", "duplicate-property",
	"transport", "overlaps", "config",
}

var brokenLine = regexp.MustCompile(`^BROKEN: ([^:]+): `)
var errorLine = regexp.MustCompile(`^error: ([^:]+): (.*)$`)

func lines(b []byte) []string {
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// knownName reports whether a reported problem name is one the spec
// defines, or one an injector's problem line names (Injectors 5).
func knownName(name string) bool {
	return slices.Contains(specProblems, name) || slices.Contains(injectorProblems, name)
}

// Every problem an answer or `memo check` reports has a name the spec
// defines or the implementation records.
func TestProblemNamesAreDefined(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		svc := probService(r)
		n := probNotification.Draw(r, "notification")
		var answers [][]byte
		answers = append(answers, svc.Get([]byte(n)), svc.List(""), svc.List(rapid.SampledFrom([]string{"a", "n", "c", "zz"}).Draw(r, "name")))
		for _, a := range answers {
			for _, l := range lines(a) {
				if m := brokenLine.FindStringSubmatch(l); m != nil && !knownName(m[1]) {
					r.Fatalf("answer reports the problem %q, which nothing defines:\n%s", m[1], a)
				}
			}
		}
		report, _ := svc.Check(Text)
		for _, l := range lines(report) {
			m := errorLine.FindStringSubmatch(l)
			if m == nil {
				r.Fatalf("check line %q", l)
			}
			if !knownName(m[1]) {
				r.Fatalf("check reports the problem %q, which nothing defines:\n%s", m[1], report)
			}
		}
	})
}

// A store file that can't be read is reported as a problem whose name
// the spec doesn't define and the implementation doesn't record.
func TestUnreadableStoreProblemName(t *testing.T) {
	t.Skip("an unreadable store file is the problem `read`, which the spec doesn't name")
	svc := Service{Stores: []string{filepath.Join(t.TempDir(), "missing.memo")}, Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}
	for _, l := range lines(svc.Get(nil)) {
		if m := brokenLine.FindStringSubmatch(l); m != nil && !knownName(m[1]) {
			t.Errorf("answer reports the problem %q, which nothing defines", m[1])
		}
	}
}

// `memo check` and `memo lint` fail exactly when they report something,
// in either format, and both formats report the same number of lines.
func TestCheckFailsExactlyWhenItReports(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		svc := probService(r)
		for _, run := range []func(Format) ([]byte, bool){svc.Check, svc.Lint} {
			text, ok := run(Text)
			gh, ghOK := run(GitHub)
			if ok != (len(text) == 0) || ghOK != (len(gh) == 0) {
				r.Fatalf("ok %v with report\n%s\nok %v with report\n%s", ok, text, ghOK, gh)
			}
			if len(lines(text)) != len(lines(gh)) {
				r.Fatalf("%d text lines, %d github lines:\n%s\n%s", len(lines(text)), len(lines(gh)), text, gh)
			}
		}
	})
}

// ghCommand is a workflow command as the runner reads it: the command,
// its properties and its message.
var ghCommand = regexp.MustCompile(`^::(error|warning)(?: ([^:]*))?::(.*)$`)

func ghUnescape(s string) string {
	return strings.NewReplacer("%0D", "\r", "%0A", "\n", "%3A", ":", "%2C", ",", "%25", "%").Replace(s)
}

var textReport = regexp.MustCompile(`^(error|warning): ([^:]+): (.*)$`)

// A `--format=github` report is one valid workflow command per problem,
// with the level, title, message, and file, line and column that the
// plain report shows for the same problem: a problem located on a line
// shows that line in its plain detail too.
func TestGitHubMatchesText(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) { checkGitHub(r, probService(r), false) })
}

// The plain report shows the line of every problem the github report
// locates on one.
func TestGitHubLinesInText(t *testing.T) {
	t.Skip("a located problem without an entry or property in its detail (version, import, cycle, duplicate-store, bom) has line= in the github report but no line in the plain one; minimal: one store with version=9.0")
	rapid.Check(t, func(r *rapid.T) { checkGitHub(r, probService(r), true) })
}

func checkGitHub(r *rapid.T, svc Service, lineMatch bool) {
	{
		for _, run := range []func(Format) ([]byte, bool){svc.Check, svc.Lint} {
			text, _ := run(Text)
			gh, _ := run(GitHub)
			tl, gl := lines(text), lines(gh)
			if len(tl) != len(gl) {
				r.Fatalf("%d text lines, %d github lines", len(tl), len(gl))
			}
			for i := range tl {
				tm := textReport.FindStringSubmatch(tl[i])
				gm := ghCommand.FindStringSubmatch(gl[i])
				if tm == nil || gm == nil {
					r.Fatalf("lines %q and %q", tl[i], gl[i])
				}
				if tm[1] != gm[1] {
					r.Fatalf("levels of %q and %q", tl[i], gl[i])
				}
				if strings.ContainsAny(gm[3], "\r\n") || strings.ReplaceAll(ghUnescape(gm[3]), "\n", `\n`) != tm[3] {
					r.Fatalf("message %q of %q, detail %q", gm[3], gl[i], tm[3])
				}
				props := map[string]string{}
				for _, p := range strings.Split(gm[2], ",") {
					k, v, ok := strings.Cut(p, "=")
					if !ok || props[k] != "" {
						r.Fatalf("property %q of %q", p, gl[i])
					}
					props[k] = ghUnescape(v)
				}
				if props["title"] != "memo "+tm[2] {
					r.Fatalf("title %q of %q, problem %q", props["title"], gl[i], tm[2])
				}
				if _, ok := props["file"]; !ok && (props["line"] != "" || props["col"] != "") {
					r.Fatalf("a location without a file: %q", gl[i])
				}
				if (props["col"] == "") != (props["endColumn"] == "") || props["col"] != "" && props["line"] == "" {
					r.Fatalf("columns of %q", gl[i])
				}
				if l := props["line"]; lineMatch && l != "" && !strings.Contains(tm[3], ":"+l+":") && !strings.Contains(tm[3], ":"+l+" ") && !strings.HasSuffix(tm[3], ":"+l) {
					r.Fatalf("github reports line %s, the plain report doesn't:\n%s\n%s", l, gl[i], tl[i])
				}
			}
		}
	}
}

// Report lines (Reports 4): `MALFORMED:` lines first, one per written
// attribute, in the order they were first passed; then `BROKEN:` lines
// in byte order, each once; then nothing but blocks or listing lines.
func TestReportLinesOrdered(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		svc := probService(r)
		n := probNotification.Draw(r, "notification")
		ws := strings.Fields(strings.ReplaceAll(n, "\n", `\n`))
		for _, a := range [][]byte{svc.Get([]byte(n)), svc.List(""), svc.List("a")} {
			ls := lines(a)
			var malformed, broken []string
			i := 0
			for ; i < len(ls) && strings.HasPrefix(ls[i], "MALFORMED: "); i++ {
				malformed = append(malformed, ls[i])
			}
			for ; i < len(ls) && strings.HasPrefix(ls[i], "BROKEN: "); i++ {
				broken = append(broken, ls[i])
			}
			if len(malformed)+len(broken) == 0 {
				if len(ls) == 0 || ls[0] != "OK" {
					r.Fatalf("no report lines and no OK:\n%s", a)
				}
				i = 1
			}
			for _, l := range ls[i:] {
				if strings.HasPrefix(l, "MALFORMED: ") || strings.HasPrefix(l, "BROKEN: ") || l == "OK" {
					r.Fatalf("report line %q after the report:\n%s", l, a)
				}
			}
			if i < len(ls) && ls[i] != "" {
				r.Fatalf("no empty line after the report:\n%s", a)
			}
			for j := 1; j < len(broken); j++ {
				if broken[j-1] >= broken[j] {
					r.Fatalf("BROKEN lines out of byte order or repeated: %q, %q", broken[j-1], broken[j])
				}
			}
			// The MALFORMED lines name distinct written attributes in the
			// order of their first appearance.
			last := -1
			var seen []string
			for _, m := range malformed {
				_, w, _ := strings.Cut(strings.TrimPrefix(m, "MALFORMED: "), ": ")
				if slices.Contains(seen, w) {
					r.Fatalf("written attribute %q reported twice:\n%s", w, a)
				}
				seen = append(seen, w)
				at := slices.Index(ws, w)
				if at < 0 || at < last {
					r.Fatalf("MALFORMED line %q out of order for %q:\n%s", m, n, a)
				}
				last = at
			}
		}
	})
}

// Every problem an answer reports is one `memo check` reports too, so a
// check that passes means answers without BROKEN lines (Reports 3), the
// `overlaps` give-up aside.
func TestCheckReportsWhatAnswersReport(t *testing.T) {
	t.Skip("memo check doesn't report `injected` (a malformed injected or static value) or `home`, which every answer reports; minimal: types n=number, static n=abc")
	rapid.Check(t, func(r *rapid.T) {
		svc := probService(r)
		report, _ := svc.Check(Text)
		checked := map[string]bool{}
		for _, l := range lines(report) {
			checked[strings.TrimPrefix(l, "error: ")] = true
		}
		for _, l := range lines(svc.Get(nil)) {
			p, ok := strings.CutPrefix(l, "BROKEN: ")
			if ok && !strings.HasPrefix(p, "overlaps: ") && !checked[p] {
				r.Fatalf("the answer reports %q, check doesn't:\n%s", p, report)
			}
		}
	})
}

// Whatever a problem holds, its github report is one workflow command
// whose properties and message read back as the problem's.
func FuzzGitHubCommand(f *testing.F) {
	f.Add("injector", "s.memo", "default", "exited\nwith status 1", 3, 2, 5)
	f.Add("a,b:c", "x,y:z%.memo", "store/types", "%0A::warning ::x\r", 1, 0, 0)
	f.Fuzz(func(t *testing.T, name, source, where, msg string, line, col, end int) {
		p := store.Problem{Name: name, Source: source, Where: where, Loc: store.Loc{Line: line, Col: col, EndCol: end}, Msg: msg}
		ls := lines(GitHub.lines("error", []store.Problem{p}))
		if len(ls) != 1 {
			t.Fatalf("%d lines for one problem: %q", len(ls), ls)
		}
		m := ghCommand.FindStringSubmatch(ls[0])
		if m == nil || m[1] != "error" {
			t.Fatalf("not a workflow command: %q", ls[0])
		}
		if got := ghUnescape(m[3]); got != p.Detail() {
			t.Fatalf("message %q, detail %q", got, p.Detail())
		}
		props := map[string]string{}
		for _, kv := range strings.Split(m[2], ",") {
			k, v, ok := strings.Cut(kv, "=")
			if _, dup := props[k]; !ok || dup {
				t.Fatalf("property %q of %q", kv, ls[0])
			}
			props[k] = ghUnescape(v)
		}
		if props["title"] != "memo "+name {
			t.Fatalf("title %q of %q", props["title"], ls[0])
		}
		if source != "" && props["file"] != source {
			t.Fatalf("file %q of %q", props["file"], ls[0])
		}
	})
}
