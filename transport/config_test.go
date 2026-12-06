package transport

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The schema has a property per field of Config, its embed: pattern
// names exactly the stores of Shipped, and Builtin loads every store memo
// ships.
func TestConfigSchema(t *testing.T) {
	src, err := os.ReadFile("config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Items struct {
				AnyOf []struct {
					Pattern string `json:"pattern"`
				} `json:"anyOf"`
			} `json:"items"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(src, &schema); err != nil {
		t.Fatal(err)
	}
	var fields []string
	for f := range reflect.TypeFor[Config]().Fields() {
		fields = append(fields, strings.Split(f.Tag.Get("yaml"), ",")[0])
	}
	var props []string
	for p := range schema.Properties {
		props = append(props, p)
	}
	slices.Sort(fields)
	slices.Sort(props)
	if !slices.Equal(fields, props) {
		t.Errorf("schema properties %v, Config fields %v", props, fields)
	}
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
	want := []DisabledMemo{{Store: st, Slug: "one", Notes: []string{"three orders after it"}}, {Store: st, Slug: "four"}}
	if got, ps := svc.Disabled(); !reflect.DeepEqual(got, want) || len(ps) > 0 {
		t.Errorf("Disabled %+v, %v", got, ps)
	}
	// Lint keeps the dangling reference to a memo that doesn't exist, and
	// drops the one to a memo the config disables.
	var dangling []string
	for _, w := range svc.Warnings() {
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
