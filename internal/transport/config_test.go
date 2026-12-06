package transport

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/orbit-online/agent-memos/internal/store"
)

// The schema has a property per field of Config and per field of StoreEntry in
// its object entry, its embed: pattern names exactly the stores of Shipped,
// and Builtin loads every store memo ships.
func TestConfigSchema(t *testing.T) {
	src, err := os.ReadFile("config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Items struct {
				AnyOf []struct {
					Pattern    string                     `json:"pattern"`
					Properties map[string]json.RawMessage `json:"properties"`
				} `json:"anyOf"`
			} `json:"items"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(src, &schema); err != nil {
		t.Fatal(err)
	}
	same := func(typ reflect.Type, props []string) {
		var fields []string
		for f := range typ.Fields() {
			fields = append(fields, strings.Split(f.Tag.Get("yaml"), ",")[0])
		}
		slices.Sort(fields)
		slices.Sort(props)
		if !slices.Equal(fields, props) {
			t.Errorf("schema properties %v, %s fields %v", props, typ.Name(), fields)
		}
	}
	same(reflect.TypeFor[Config](), slices.Collect(maps.Keys(schema.Properties)))
	same(reflect.TypeFor[StoreEntry](), slices.Collect(maps.Keys(schema.Properties["stores"].Items.AnyOf[2].Properties)))
	m := regexp.MustCompile(`^\^embed:\((.*)\)\$$`).FindStringSubmatch(schema.Properties["stores"].Items.AnyOf[0].Pattern)
	if m == nil {
		t.Fatal("no embed: pattern")
	}
	trim := func(stores []string) []string {
		var names []string
		for _, s := range stores {
			names = append(names, strings.TrimPrefix(s, Embed))
		}
		return slices.Sorted(slices.Values(names))
	}
	got := strings.Split(m[1], "|")
	slices.Sort(got)
	if shipped := trim(Shipped); !slices.Equal(got, shipped) {
		t.Errorf("schema names %v, Shipped %v", got, shipped)
	}
	names := []string{"base"}
	files, _ := filepath.Glob("../../stores/*.memo")
	for _, f := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(f), ".memo"))
	}
	slices.Sort(names)
	if builtin := trim(Builtin); !slices.Equal(builtin, names) {
		t.Errorf("Builtin %v, memo ships %v", builtin, names)
	}
}

// The default embeds of the Home Manager module are the stores of Shipped,
// in the same order, since the module loads them in list order.
func TestHomeModuleEmbeds(t *testing.T) {
	src, err := os.ReadFile("../../nix/home/default.nix")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)embeds = lib\.mkOption \{.*?default = \[(.*?)\];`).FindSubmatch(src)
	if m == nil {
		t.Fatal("no default list of embeds in nix/home/default.nix")
	}
	var got []string
	for _, s := range regexp.MustCompile(`"([^"]*)"`).FindAllSubmatch(m[1], -1) {
		got = append(got, Embed+string(s[1]))
	}
	if slices.Equal(got, Shipped) {
		return
	}
	var missing, extra []string
	for _, s := range Shipped {
		if !slices.Contains(got, s) {
			missing = append(missing, s)
		}
	}
	for _, s := range got {
		if !slices.Contains(Shipped, s) {
			extra = append(extra, s)
		}
	}
	t.Errorf("nix/home/default.nix embeds %v, Shipped %v: missing %v, extra %v", got, Shipped, missing, extra)
}

// An embed: entry passes through as written, not as a path, and $schema
// is read and ignored.
func TestLoadConfigEmbed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("$schema: https://example.com/config.schema.json\nstores:\n- embed:base\n- a.memo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(path)
	want := []string{"embed:base", filepath.Join(filepath.Dir(path), "a.memo")}
	if err != nil || !slices.Equal(got.Stores, want) || got.Exclude != nil {
		t.Errorf("LoadConfig %v, %v, want %v", got, err, want)
	}
}

// A mapping entry excludes memos by slug glob in its store, and in each
// store its glob matches.
func TestLoadConfigExclude(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	for _, f := range []string{"a.memo", "b.memo"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := "stores:\n- store: embed:memos\n  exclude: [writing-*, x]\n- store: '*.memo'\n  exclude: [y]\n- embed:base\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(path)
	a, b := filepath.Join(dir, "a.memo"), filepath.Join(dir, "b.memo")
	want := Setup{Stores: []string{"embed:memos", a, b, "embed:base"},
		Exclude: map[string][]string{"embed:memos": {"writing-*", "x"}, a: {"y"}, b: {"y"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadConfig %#v, %v, want %#v", got, err, want)
	}
	for _, c := range []struct {
		store, slug string
		want        bool
	}{{"embed:memos", "writing-general", true}, {"embed:memos", "x", true}, {"embed:memos", "y", false},
		{a, "y", true}, {"embed:base", "y", false}} {
		if got.Excludes(c.store, c.slug) != c.want {
			t.Errorf("Excludes(%s, %s) is %v", c.store, c.slug, !c.want)
		}
	}
}

// A ~ entry is a file path from the home directory, a root or a UNC path
// included, and a glob in it stays a glob. A case runs on Windows only if
// it is marked so, since filepath follows the OS.
func TestExpandHome(t *testing.T) {
	for _, c := range []struct {
		windows       bool
		home, p, want string
		err           string
	}{
		{home: "/home/u", p: "~/s.memo", want: "/home/u/s.memo"},
		{home: "/home/u//", p: "~/s.memo", want: "/home/u/s.memo"},
		{home: "/", p: "~/s.memo", want: "/s.memo"},
		{home: "/", p: "~", want: "/"},
		{home: "/", p: "~/*/[ab].memo", want: "/*/[ab].memo"},
		{home: "/", p: "/x/s.memo", want: "/x/s.memo"},
		{home: "", p: "~/s.memo", err: "Can't expand ~/s.memo: no home directory"},
		{home: "//", p: "~/s.memo", want: "/s.memo"},
		{windows: true, home: `C:\`, p: "~/s.memo", want: `C:\s.memo`},
		{windows: true, home: `C:\Users\u\`, p: "~/*.memo", want: `C:\Users\u\*.memo`},
		{windows: true, home: `\\server\share\u`, p: "~/s.memo", want: `\\server\share\u\s.memo`},
		{windows: true, home: "", p: "~/s.memo", err: "Can't expand ~/s.memo: no home directory"},
	} {
		if c.windows != (runtime.GOOS == "windows") {
			continue
		}
		got, err := expandHome(c.p, c.home)
		if got != c.want || fmt.Sprint(err) != cmp.Or(c.err, "<nil>") {
			t.Errorf("%s with home %q is %q, %v; want %q, %s", c.p, c.home, got, err, c.want, c.err)
		}
	}
}

// An entry that isn't a store, an unknown key such as disable, or an
// exclude that isn't a list of globs, makes the config unusable.
func TestLoadConfigBadEntry(t *testing.T) {
	for _, src := range []string{
		"stores:\n- exclude: [x]\n",
		"stores:\n- store: embed:base\n  disable: [x]\n",
		"stores:\n- store: embed:base\n  exclude: x\n",
		"stores:\n- store: embed:base\n  exclude: ['[']\n",
		"stores:\n- [embed:base]\n",
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadConfig(path); err == nil {
			t.Errorf("LoadConfig of %q is %v", src, got)
		}
	}
}

// excludeSvc loads src as a.memo of a directory of its own, through a
// config entry for it that goes on with keys.
func excludeSvc(t *testing.T, src, keys string) Service {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.memo"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("stores:\n- store: a.memo\n  "+keys+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return New(Stores(nil, path))
}

// findingLines are the lines of memo check, then those of memo lint, with
// the directory of the store as DIR.
func findingLines(s Service) []string {
	ps, _ := s.Findings(context.Background(), false, "")
	ws, _ := s.Findings(context.Background(), true, "")
	out := append(TextLines(false, ps), TextLines(true, ws)...)
	for i := range out {
		out[i] = strings.ReplaceAll(out[i], filepath.Dir(s.Stores[0]), "DIR")
	}
	return out
}

// With memos excluded, get and list answer as for a copy of the store
// with their entries deleted, line numbers aside. Check and lint report
// what they report without exclude, less what lies in an excluded memo
// and the dangling-reference to one: lint judges the rest of the store
// with them, so area, which only gone uses, is neither unused nor an
// unknown lookup, and the lint-ignore that covers the reference to off
// is used. A slug that matches no memo, or that names the store entries,
// excludes nothing; --store excludes nothing. The store is loaded through
// two config entries.
func TestExcludeYardstick(t *testing.T) {
	head := "-- store/properties --\nversion=1.0\nname=a\n" +
		"-- store/types --\ntopic=string\narea=string\n-- store/docs --\ntopic # the topic\narea # the area\n" +
		"-- store/pragmas --\nx=1\n" +
		"-- kept/pragmas --\nfilter=topic=x\nbefore=gone\nafter=nothere\n# lint-ignore dangling-reference\nafter=off\n"
	gone := "-- gone/pragmas --\n# lint-ignore-memo no-filter\nfilter=area=y\nfilter=topic<>x\n\n-- gone/note --\nx\n"
	kept := "-- kept/instructions --\nKept, see `memo:list:area`.\n-- other/pragmas --\nfilter=topic=x\nafter=off\n-- other/instructions --\nOther.\n"
	tail := "-- gone/instructions --\nGone.\n-- broken/pragmas --\nfilter=topic=x\nbogus=1\n-- broken/instructions --\nBroken.\n" +
		"-- off/pragmas --\nstate=disabled\nfilter=topic=x\n-- off/instructions --\nOff.\n"
	keys := "exclude: [gone, broken, off, store, nothere]\n- store: '*.memo'"
	excl := excludeSvc(t, head+gone+kept+tail, keys)
	base := excludeSvc(t, head+gone+kept+tail, "exclude: []\n- store: '*.memo'")
	cp := excludeSvc(t, head+kept, keys)

	lines := regexp.MustCompile(`:\d+`)
	answers := func(s Service) string {
		all := string(s.Get(context.Background(), []byte("topic=x area=y"))) + string(s.List(context.Background(), ""))
		return lines.ReplaceAllString(strings.ReplaceAll(all, filepath.Dir(s.Stores[0]), "DIR"), "")
	}
	if got, want := answers(excl), answers(cp); got != want {
		t.Errorf("get and list with exclude:\n%s\nfor the copy:\n%s", got, want)
	}
	if got := answers(base); !strings.Contains(got, "Gone.") {
		t.Errorf("get without exclude lacks Gone.:\n%s", got)
	}
	if got := string(New(Stores([]string{base.Stores[0]}, "")).Get(context.Background(), []byte("area=y"))); !strings.Contains(got, "Gone.") {
		t.Errorf("get with --store lacks Gone.:\n%s", got)
	}

	in := regexp.MustCompile(`^\w+: [\w-]+: a (gone|broken|off)[/:]|^warning: dangling-reference: .*: (gone|broken|off) resolves to no memo$`)
	baseLines := findingLines(base)
	want := slices.DeleteFunc(slices.Clone(baseLines), in.MatchString)
	if len(want) == len(baseLines) || len(want) == 0 {
		t.Fatalf("the fixture has no finding in or about an excluded memo, or no other:\n%s", strings.Join(baseLines, "\n"))
	}
	got := findingLines(excl)
	if !slices.Equal(got, want) {
		t.Errorf("findings with exclude:\n%s\nwithout, less those in or about an excluded memo:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, w := range []string{"store/pragmas", "nothere resolves to no memo"} {
		if !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, w) }) {
			t.Errorf("findings with exclude lack %q:\n%s", w, strings.Join(got, "\n"))
		}
	}
	for _, w := range []string{"unused-ignore", "unused-documentation", "unknown-lookup"} {
		if slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, w) }) {
			t.Errorf("findings have %s:\n%s", w, strings.Join(got, "\n"))
		}
	}

	// The language server diagnoses as check and lint do, and answers a
	// hover as get does.
	a := excl.Analyze(nil)
	ws, _ := excl.Findings(context.Background(), true, "")
	if !reflect.DeepEqual(a.Warnings, ws) {
		t.Errorf("Analyze warnings %v, lint %v", a.Warnings, ws)
	}
	for _, st := range a.Set.Stores {
		if slices.ContainsFunc(st.Memos, func(m *store.Memo) bool { return m.Slug == "gone" }) {
			t.Errorf("Analyze loads gone")
		}
	}

	st := filepath.Join(filepath.Dir(excl.Stores[0]), "a.memo")
	wantShown := []ExcludedMemo{{Source: st, Slug: "gone", Notes: []string{"kept orders before it"}}, {Source: st, Slug: "broken"},
		{Source: st, Slug: "off", Notes: []string{"kept orders after it", "other orders after it"}}}
	if got, _ := excl.Excluded(); !reflect.DeepEqual(got, wantShown) {
		t.Errorf("Excluded %+v, want %+v", got, wantShown)
	}
}

// exclude: ['*'] on any embedded store leaves lint clean and check as it
// is without exclude.
func TestExcludeAllEmbedded(t *testing.T) {
	config := func(excluded string) Service {
		var b strings.Builder
		b.WriteString("stores:\n")
		for _, name := range Builtin {
			fmt.Fprintf(&b, "- store: %s\n", name)
			if name == excluded {
				b.WriteString("  exclude: ['*']\n")
			}
		}
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return New(Stores(nil, path))
	}
	check := func(s Service) []string {
		ps, _ := s.Findings(context.Background(), false, "")
		return TextLines(false, ps)
	}
	want := check(config(""))
	for _, name := range Builtin {
		svc := config(name)
		if ws, _ := svc.Findings(context.Background(), true, ""); len(ws) > 0 {
			t.Errorf("%s: lint %q", name, TextLines(true, ws))
		}
		if got := check(svc); !slices.Equal(got, want) {
			t.Errorf("%s: check %q, want %q", name, got, want)
		}
	}
}

// A filter of an excluded memo that doesn't parse is no filter, so it
// counts as using no attribute name: the unknown-lookup of a name only it
// would constrain stays, as without exclude, while its problem goes.
func TestExcludeUnparsedFilter(t *testing.T) {
	src := "-- store/properties --\nversion=1.0\nname=a\n-- store/types --\ntopic=string\narea=string\n" +
		"-- store/docs --\ntopic # the topic\narea # the area\n" +
		"-- gone/pragmas --\nfilter=area<>y\n-- gone/instructions --\nGone.\n" +
		"-- kept/pragmas --\nfilter=topic=x\n-- kept/instructions --\nKept, see `memo:list:area`.\n"
	unknown := "warning: unknown-lookup: a kept:17: no loaded filter constrains area"
	for _, c := range []struct {
		keys string
		want []string
	}{
		{"exclude: []", []string{"error: pragmas: a gone/pragmas:11: filter: unknown operator <> at byte 5",
			"warning: no-filter: a gone/pragmas:10 gone: the memo has no filter, so it never matches", unknown}},
		{"exclude: [gone]", []string{unknown}},
	} {
		if got := findingLines(excludeSvc(t, src, c.keys)); !slices.Equal(got, c.want) {
			t.Errorf("%s: findings %q, want %q", c.keys, got, c.want)
		}
	}
}

// A slug that matches no memo leaves a reference to it dangling, and show
// lists the excluded memos in memo order, with the references to them.
func TestExcludedReferences(t *testing.T) {
	src := "-- store/properties --\nversion=1.0\nname=a\n" +
		"-- kept/pragmas --\nfilter=topic=x\nafter=one\n" +
		"-- kept/instructions --\nKept.\n" +
		"-- other/pragmas --\nfilter=topic=x\nafter=nothere\n-- other/instructions --\nOther.\n" +
		"-- one/pragmas --\nfilter=area=y\n-- two/pragmas --\nfilter=topic=y\n" +
		"-- two/instructions --\nTwo.\n-- one/instructions --\nOne.\n"
	svc := excludeSvc(t, src, "exclude: [one, two, nothere]")
	var got []string
	ws, _ := svc.Findings(context.Background(), true, "")
	for _, w := range ws {
		got = append(got, w.Name+" "+w.Where)
	}
	if want := []string{"dangling-reference other", "undocumented kept"}; !slices.Equal(got, want) {
		t.Errorf("lint %q, want %q", got, want)
	}
	st := filepath.Join(filepath.Dir(svc.Stores[0]), "a.memo")
	ms, _ := svc.Excluded()
	if want := []ExcludedMemo{{Source: st, Slug: "two"}, {Source: st, Slug: "one", Notes: []string{"kept orders after it"}}}; !reflect.DeepEqual(ms, want) {
		t.Errorf("Excluded %+v, want %+v", ms, want)
	}
}

// undocumented, reported once per name, lands on the first memo that
// isn't excluded, as in a copy without the excluded memo, and on none when
// only excluded memos use the name.
func TestExcludeUndocumented(t *testing.T) {
	src := "-- store/properties --\nversion=1.0\nname=t\n-- ex/pragmas --\nfilter=undoc=1 only=1\n-- ex/instructions --\nEx.\n" +
		"-- k/pragmas --\nfilter=undoc=2\n-- k/instructions --\nK.\n"
	for keys, want := range map[string][]string{
		"exclude: []":   {"warning: undocumented: t ex:5: no loaded store documents undoc", "warning: undocumented: t ex:5: no loaded store documents only"},
		"exclude: [ex]": {"warning: undocumented: t k:9: no loaded store documents undoc"},
	} {
		if got := findingLines(excludeSvc(t, src, keys)); !slices.Equal(got, want) {
			t.Errorf("%s: findings %q, want %q", keys, got, want)
		}
	}
}

// check reports a cycle as get orders memos, without the excluded ones,
// whatever the place of the excluded memo in store order.
func TestExcludeCycle(t *testing.T) {
	memo := map[string]string{
		"a":  "-- a/pragmas --\nfilter=topic=x\nafter=ex\n-- a/instructions --\nA.\n",
		"ex": "-- ex/pragmas --\nfilter=topic=x\nafter=b\n-- ex/instructions --\nEx.\n",
		"b":  "-- b/pragmas --\nfilter=topic=x\nafter=a\n-- b/instructions --\nB.\n",
	}
	head := "-- store/properties --\nversion=1.0\nname=t\n-- store/types --\ntopic=string\n-- store/docs --\ntopic # the topic\n"
	for _, order := range [][]string{{"a", "ex", "b"}, {"ex", "a", "b"}} {
		src := head
		for _, m := range order {
			src += memo[m]
		}
		if got := findingLines(excludeSvc(t, src, "exclude: []")); !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, "error: cycle:") }) {
			t.Errorf("%v: without exclude, findings %q lack the cycle", order, got)
		}
		svc := excludeSvc(t, src, "exclude: [ex]")
		if got := findingLines(svc); len(got) > 0 {
			t.Errorf("%v: findings %q", order, got)
		}
		if got := string(svc.Get(context.Background(), []byte("topic=x"))); !strings.HasPrefix(got, "OK\n") {
			t.Errorf("%v: get %q", order, got)
		}
	}
}
