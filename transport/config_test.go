package transport

import (
	"cmp"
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

	"github.com/orbit-online/agent-memos/store"
)

// The schema has a property per field of Config and per field of Entry in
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
	same(reflect.TypeFor[Entry](), slices.Collect(maps.Keys(schema.Properties["stores"].Items.AnyOf[2].Properties)))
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
	files, _ := filepath.Glob("../stores/*.memo")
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
	src, err := os.ReadFile("../nix/home/default.nix")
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
	if err != nil || !slices.Equal(got.Stores, want) || got.Disable != nil {
		t.Errorf("LoadConfig %v, %v, want %v", got, err, want)
	}
}

// A mapping entry disables memos by slug glob in its store, and in each
// store its glob matches.
func TestLoadConfigDisable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	for _, f := range []string{"a.memo", "b.memo"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := "stores:\n- store: embed:memos\n  disable: [writing-*, x]\n- store: '*.memo'\n  disable: [y]\n- embed:base\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(path)
	a, b := filepath.Join(dir, "a.memo"), filepath.Join(dir, "b.memo")
	want := Setup{Stores: []string{"embed:memos", a, b, "embed:base"},
		Disable: map[string][]string{"embed:memos": {"writing-*", "x"}, a: {"y"}, b: {"y"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadConfig %#v, %v, want %#v", got, err, want)
	}
	for _, c := range []struct {
		store, slug string
		want        bool
	}{{"embed:memos", "writing-general", true}, {"embed:memos", "x", true}, {"embed:memos", "y", false},
		{a, "y", true}, {"embed:base", "y", false}} {
		if got.Disables(c.store, c.slug) != c.want {
			t.Errorf("Disables(%s, %s) is %v", c.store, c.slug, !c.want)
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

// An entry that isn't a store, or a disable that isn't a glob, makes the
// config unusable.
func TestLoadConfigBadEntry(t *testing.T) {
	for _, src := range []string{
		"stores:\n- disable: [x]\n",
		"stores:\n- store: embed:base\n  disabled: [x]\n",
		"stores:\n- store: embed:base\n  disable: x\n",
		"stores:\n- store: embed:base\n  disable: ['[']\n",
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

// A memo the config disables is absent from answers; --store loads the
// stores with nothing disabled.
func TestConfigDisables(t *testing.T) {
	dir := t.TempDir()
	st := filepath.Join(dir, "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a\n-- one/pragmas --\nfilter=topic=x\n-- one/instructions --\nOne.\n" +
		"-- two/pragmas --\nfilter=topic=x\n-- two/instructions --\nTwo.\n" +
		"-- three/pragmas --\nfilter=topic=y\nafter=one\nbefore=gone\n-- three/instructions --\nThree.\n" +
		"-- four/pragmas --\nfilter=topic=y\nafter=nothing\n-- four/instructions --\nFour.\n"
	if err := os.WriteFile(st, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(config, []byte("stores:\n- store: a.memo\n  disable: [one, four]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := New(Stores(nil, config))
	if got, want := string(svc.Get([]byte("topic=x"))), "OK\n\nSCOPE: topic=x\nTwo.\n"; got != want {
		t.Errorf("Get %q, want %q", got, want)
	}
	want := []ChosenMemo{{Store: st, Slug: "one", Notes: []string{"three orders after it"}}, {Store: st, Slug: "four"}}
	if got, ps := svc.Disabled(); !reflect.DeepEqual(got, want) || len(ps) > 0 {
		t.Errorf("Disabled %+v, %v", got, ps)
	}
	// Lint keeps the dangling reference to a memo that doesn't exist, and
	// drops the one to a memo the config disables.
	var dangling []string
	ws, _ := svc.Findings(true, "")
	for _, w := range ws {
		if w.Name == "dangling-reference" {
			dangling = append(dangling, w.Msg)
		}
	}
	if !slices.Equal(dangling, []string{"gone resolves to no memo"}) {
		t.Errorf("dangling references %q", dangling)
	}
	if got := string(New(Stores([]string{st}, config)).Get([]byte("topic=x"))); !strings.Contains(got, "One.") {
		t.Errorf("Get with --store %q lacks One.", got)
	}
}

// exclude reads like disable, beside it in one entry.
func TestLoadConfigExclude(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	src := "stores:\n- store: embed:memos\n  disable: [x, y]\n  exclude: [y, store, nothing]\n- embed:base\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(path)
	want := Setup{Stores: []string{"embed:memos", "embed:base"},
		Disable: map[string][]string{"embed:memos": {"x", "y"}}, Exclude: map[string][]string{"embed:memos": {"y", "store", "nothing"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadConfig %#v, %v, want %#v", got, err, want)
	}
	if !got.Excludes("embed:memos", "y") || got.Excludes("embed:memos", "x") || got.Excludes("embed:base", "y") {
		t.Errorf("Excludes of %v", got.Exclude)
	}
	for _, src := range []string{"stores:\n- store: embed:base\n  exclude: x\n", "stores:\n- store: embed:base\n  exclude: ['[']\n"} {
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadConfig(path); err == nil {
			t.Errorf("LoadConfig of %q is %v", src, got)
		}
	}
}

// A memo the config disables is still checked and linted; one it excludes
// is as if the store didn't have it, while the entries of the store stay.
// A reference to either is no dangling-reference, and a slug in both lists
// excludes the memo.
func TestConfigExcludes(t *testing.T) {
	dir := t.TempDir()
	st := filepath.Join(dir, "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a\nbogus=1\n" +
		"-- bad/pragmas --\nfilter=topic<>x\n\n-- bad/instructions --\nBad.\n" +
		"-- other/pragmas --\nfilter=area=y\n-- other/instructions --\nOther.\n" +
		"-- ref/pragmas --\nfilter=topic=x\nbefore=bad\n-- ref/instructions --\nRef.\n"
	if err := os.WriteFile(st, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "config.yaml")
	names := func(ps []store.Problem) []string {
		var out []string
		for _, p := range ps {
			out = append(out, p.Name+" "+p.Where)
		}
		return out
	}
	broken := "BROKEN: pragmas: a bad/pragmas:6: filter: unknown operator <> at byte 6\n"
	bogus := "BROKEN: store: a store/properties:4: unknown key bogus\n"
	both := []ChosenMemo{{Store: st, Slug: "bad", Notes: []string{"ref orders before it"}}, {Store: st, Slug: "other"}}
	for _, c := range []struct {
		entry          string
		check, lint    []string
		get, list      string
		disabled, excl []ChosenMemo
	}{
		{"disable: [bad, other]",
			[]string{"store store/properties", "pragmas bad/pragmas"},
			[]string{"no-filter bad", "undocumented other", "undocumented ref", "blank-line bad/pragmas"},
			broken + bogus + "\nSCOPE: topic=x\nRef.\n", broken + bogus + "\ntopic\n", both, nil},
		{"disable: [bad, other]\n  exclude: [bad, other, store]",
			[]string{"store store/properties"},
			[]string{"undocumented ref"},
			bogus + "\nSCOPE: topic=x\nRef.\n", bogus + "\ntopic\n", nil, both},
		{"exclude: ['*']",
			[]string{"store store/properties"},
			nil, bogus, bogus, nil, []ChosenMemo{{Store: st, Slug: "bad"}, {Store: st, Slug: "other"}, {Store: st, Slug: "ref"}}},
	} {
		if err := os.WriteFile(config, []byte("stores:\n- store: a.memo\n  "+c.entry+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		svc := New(Stores(nil, config))
		if got := string(svc.Get([]byte("topic=x area=y"))); got != c.get {
			t.Errorf("%s: Get %q, want %q", c.entry, got, c.get)
		}
		ps, _ := svc.Findings(false, "")
		if got := names(ps); !slices.Equal(got, c.check) {
			t.Errorf("%s: check %q, want %q", c.entry, got, c.check)
		}
		ws, _ := svc.Findings(true, "")
		if got := names(ws); !slices.Equal(got, c.lint) {
			t.Errorf("%s: lint %q, want %q", c.entry, got, c.lint)
		}
		if got := string(svc.List("")); got != c.list {
			t.Errorf("%s: List %q, want %q", c.entry, got, c.list)
		}
		if got, _ := svc.Disabled(); !reflect.DeepEqual(got, c.disabled) {
			t.Errorf("%s: Disabled %+v", c.entry, got)
		}
		if got, _ := svc.Excluded(); !reflect.DeepEqual(got, c.excl) {
			t.Errorf("%s: Excluded %+v", c.entry, got)
		}
	}
}

// get, list, check and lint answer for a store with excluded memos as for
// a copy with their entries deleted, line numbers aside, but for the
// dangling-reference to one. The store is loaded through two config
// entries, and the excluded memos have entries between those of a kept
// memo, a malformed entry, lint directives, a case only they raise that
// lint-ignore-file ignores, and one memo the decoder omits whole.
func TestExcludeAsIfDeleted(t *testing.T) {
	head := "# lint-ignore-file undocumented\n-- store/properties --\nversion=1.0\nname=a\n" +
		"-- store/types --\ntopic=string\n-- store/docs --\ntopic # the topic\n-- store/pragmas --\nx=1\n" +
		"-- kept/pragmas --\nfilter=topic=x\nbefore=gone\n"
	gone := "-- gone/pragmas --\n# lint-ignore-memo no-filter\nfilter=area=y\nfilter=topic<>x\n\n-- gone/note --\nx\n"
	kept := "-- kept/instructions --\nKept.\n"
	tail := "-- gone/instructions --\nGone.\n-- broken/pragmas --\nfilter=topic=x\nbogus=1\n-- broken/instructions --\nBroken.\n"
	config := "stores:\n- store: a.memo\n  %s\n- store: '*.memo'\n"
	svc := func(src, entry string) Service {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.memo"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "config.yaml")
		if err := os.WriteFile(path, []byte(fmt.Sprintf(config, entry)), 0o644); err != nil {
			t.Fatal(err)
		}
		return New(Stores(nil, path))
	}
	excl := svc(head+gone+kept+tail, "exclude: [gone, broken, store]")
	cp := svc(head+kept, "disable: []")
	lines := regexp.MustCompile(`:\d+`)
	out := func(s Service) string {
		ps, _ := s.Findings(false, "")
		ws, _ := s.Findings(true, "")
		all := string(s.Get([]byte("topic=x area=y"))) + string(s.List("")) + string(Text.Lines("error", ps)) + string(Text.Lines("warning", ws))
		return lines.ReplaceAllString(strings.ReplaceAll(all, filepath.Dir(s.Stores[0]), "DIR"), "")
	}
	dangling := regexp.MustCompile(`(?m)^warning: dangling-reference: .*\n`)
	want := out(cp)
	if !dangling.MatchString(want) {
		t.Fatalf("the copy has no dangling-reference:\n%s", want)
	}
	if got, want := out(excl), dangling.ReplaceAllString(want, ""); got != want {
		t.Errorf("with exclude:\n%s\nfor the copy:\n%s", got, want)
	}
	st := filepath.Join(filepath.Dir(excl.Stores[0]), "a.memo")
	want2 := []ChosenMemo{{Store: st, Slug: "gone", Notes: []string{"kept orders before it"}}, {Store: st, Slug: "broken"}}
	if got, _ := excl.Excluded(); !reflect.DeepEqual(got, want2) {
		t.Errorf("Excluded %+v, want %+v", got, want2)
	}
}

// For disable and exclude alike: a directive that ignores the quiet
// reference to a chosen memo is used, a slug that matches no memo leaves
// a reference to it dangling, and show lists the memos in memo order.
// Lint judges the rest of a store without an excluded memo.
func TestChosenReferences(t *testing.T) {
	src := "-- store/properties --\nversion=1.0\nname=a\n" +
		"-- kept/pragmas --\n# lint-ignore-memo dangling-reference\nfilter=topic=x\nafter=one\n" +
		"-- kept/instructions --\nKept, see `memo:get:area=y`.\n" +
		"-- other/pragmas --\nfilter=topic=x\nafter=nothere\n-- other/instructions --\nOther.\n" +
		"-- one/pragmas --\nfilter=area=y\n-- two/pragmas --\nfilter=topic=y\n" +
		"-- two/instructions --\nTwo.\n-- one/instructions --\nOne.\n"
	dir := t.TempDir()
	st := filepath.Join(dir, "a.memo")
	if err := os.WriteFile(st, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "config.yaml")
	for _, key := range []string{"disable", "exclude"} {
		if err := os.WriteFile(config, []byte("stores:\n- store: a.memo\n  "+key+": [one, two, nothere]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		svc := New(Stores(nil, config))
		var got []string
		ws, _ := svc.Findings(true, "")
		for _, w := range ws {
			if w.Name != "undocumented" {
				got = append(got, w.Name+" "+w.Where)
			}
		}
		want := []string{"dangling-reference other", "scattered-memo one/instructions"}
		if key == "exclude" {
			want = []string{"dangling-reference other", "unknown-lookup kept"}
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("%s: lint %q, want %q", key, got, want)
		}
		show := svc.Disabled
		if key == "exclude" {
			show = svc.Excluded
		}
		ms, _ := show()
		if want := []ChosenMemo{{Store: st, Slug: "two"}, {Store: st, Slug: "one", Notes: []string{"kept orders after it"}}}; !reflect.DeepEqual(ms, want) {
			t.Errorf("%s: show %+v, want %+v", key, ms, want)
		}
	}
}
