package transport

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"

	"github.com/orbit-online/agent-memos/internal/store"
)

const PConfig = "config"

type Setup struct {
	Stores   []string
	NoConfig bool
	Exclude  map[string][]string // by store as loaded
	Problems []store.Problem     // found before loading, such as the config's
}

func (s Setup) Excludes(source, slug string) bool {
	for _, g := range s.Exclude[source] {
		if ok, _ := path.Match(g, slug); ok {
			return true
		}
	}
	return false
}

func DefaultConfig() (string, error) {
	dir, err := configDir(runtime.GOOS)
	if err != nil {
		return "", fmt.Errorf("No config directory: %w", err)
	}
	return filepath.Join(dir, "agent-memos", "config.yaml"), nil
}

// configDir is os.UserConfigDir, except that macOS gets the directory of
// Linux: ~/Library/Application Support is where apps keep their state,
// and command line tools there keep their config under ~/.config.
func configDir(goos string) (string, error) {
	if goos != "darwin" {
		return os.UserConfigDir()
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", errors.New("path in $XDG_CONFIG_HOME is relative")
		}
		return dir, nil
	}
	home := os.Getenv("HOME")
	if home == "" {
		return "", errors.New("neither $XDG_CONFIG_HOME nor $HOME are defined")
	}
	return filepath.Join(home, ".config"), nil
}

// readPortable is os.ReadFile, failing on a directory as on unix:
// Windows says "Incorrect function." about one.
func readPortable(path string) ([]byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		if fi, serr := os.Stat(path); serr == nil && fi.IsDir() {
			err = &fs.PathError{Op: "read", Path: path, Err: syscall.EISDIR}
		}
	}
	return src, err
}

// The keys of a config and of a store entry, which config.schema.json
// lists too.
var configKeys, entryKeys = []string{"$schema", "stores"}, []string{"store", "exclude"}

// LoadConfig reads the first YAML document of file. A path or slug is the
// text of its scalar as written, so that 5 is a file named 5.
func LoadConfig(file string) (Setup, error) {
	src, err := readPortable(file)
	if err != nil {
		return Setup{}, err
	}
	var doc yaml.Node
	err = yaml.NewDecoder(bytes.NewReader(src)).Decode(&doc)
	if errors.Is(err, io.EOF) || err == nil && isNull(doc.Content[0]) {
		return Setup{}, nil
	} else if err != nil {
		return Setup{}, fmt.Errorf("Malformed config: %w", err)
	}
	if root := doc.Content[0]; root.Kind != yaml.MappingNode {
		return Setup{}, malformed(root, "the config is %s; give a mapping with stores", kind(root))
	}
	const give = "give a store file or embed:NAME"
	home, _ := os.UserHomeDir()
	var out Setup
	entry := func(n *yaml.Node) error {
		v, wrong, ex := n, "the store entry is %s; "+give, (*yaml.Node)(nil)
		if n.Kind == yaml.MappingNode {
			m, err := fields(n, "a store entry", entryKeys)
			if err != nil {
				return err
			}
			v, wrong, ex = m["store"], "store is %s; "+give, m["exclude"]
		}
		store, err := scalar(v, wrong)
		if err == nil && store == "" {
			err = malformed(cmp.Or(v, n), "the store entry names no store; "+give)
		}
		var exclude []string
		if err == nil {
			err = each(ex, "exclude is %s; give a list of slugs", func(s *yaml.Node) error {
				if s.Kind != yaml.ScalarNode || isNull(s) {
					return malformed(s, "the slug is %s; give a slug or a glob of slugs", kind(s))
				}
				exclude = append(exclude, s.Value)
				return nil
			})
		}
		if err == nil {
			err = checkGlobs("exclude", store, exclude)
		}
		if err != nil {
			return err
		}
		stores, err := expand(store, file, home)
		out.Stores = append(out.Stores, stores...)
		out.Exclude = addGlobs(out.Exclude, stores, exclude)
		return err
	}
	m, err := fields(doc.Content[0], "a config", configKeys)
	if err == nil {
		_, err = scalar(m["$schema"], "$schema is %s; give the URL of the schema or a path to it")
	}
	if err == nil {
		err = each(m["stores"], "stores is %s; give a list of stores", entry)
	}
	if err != nil {
		return Setup{}, err
	}
	return out, nil
}

// fields returns the values of the mapping n by key. Its keys have to be
// known ones, each given once.
func fields(n *yaml.Node, what string, known []string) (map[string]*yaml.Node, error) {
	m := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		k, name := resolve(n.Content[i]), ""
		if k.Kind == yaml.ScalarNode && !isNull(k) {
			name = k.Value
		}
		if !slices.Contains(known, name) {
			if name != "" {
				name = " " + name
			}
			return nil, malformed(k, "unknown key%s; %s has %s", name, what, strings.Join(known, " and "))
		}
		if m[name] != nil {
			return nil, malformed(k, "%s is stated more than once", name)
		}
		m[name] = resolve(n.Content[i+1])
	}
	return m, nil
}

// each calls f on each item of the list n, which may be missing or null
// for none. In each and scalar, wrong is the message for a node of
// another kind, which gets what the node is.
func each(n *yaml.Node, wrong string, f func(*yaml.Node) error) error {
	if isNull(n) {
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		return malformed(n, wrong, kind(n))
	}
	for _, it := range n.Content {
		if err := f(resolve(it)); err != nil {
			return err
		}
	}
	return nil
}

// scalar returns the text of n, or "" if n is missing or null.
func scalar(n *yaml.Node, wrong string) (string, error) {
	if isNull(n) {
		return "", nil
	}
	if n.Kind != yaml.ScalarNode {
		return "", malformed(n, wrong, kind(n))
	}
	return n.Value, nil
}

// resolve follows an alias to its node, which then has the line of the
// alias.
func resolve(n *yaml.Node) *yaml.Node {
	if n.Kind != yaml.AliasNode {
		return n
	}
	r := *n.Alias
	r.Line = n.Line
	return &r
}

func isNull(n *yaml.Node) bool {
	return n == nil || n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null"
}

// kind names what n is in a message, which names no YAML tag.
func kind(n *yaml.Node) string {
	if k := map[yaml.Kind]string{yaml.MappingNode: "a mapping", yaml.SequenceNode: "a list"}[n.Kind]; k != "" {
		return k
	}
	return cmp.Or(map[string]string{"!!null": "nothing", "!!int": "a number", "!!float": "a number"}[n.ShortTag()], "a string")
}

func malformed(n *yaml.Node, format string, a ...any) error {
	return fmt.Errorf("Malformed config: line %d: "+format, append([]any{n.Line}, a...)...)
}

func checkGlobs(key, store string, globs []string) error {
	for _, g := range globs {
		// Slugs contain no /, so path.Match reads a glob the same on every
		// OS.
		if _, err := path.Match(g, ""); err != nil {
			return fmt.Errorf("Malformed glob %s in the %s of %s: %w", g, key, store, err)
		}
	}
	return nil
}

func addGlobs(by map[string][]string, stores, globs []string) map[string][]string {
	if len(globs) == 0 {
		return by
	}
	if by == nil {
		by = map[string][]string{}
	}
	for _, s := range stores {
		by[s] = append(by[s], globs...)
	}
	return by
}

func expand(s, file, home string) ([]string, error) {
	if strings.HasPrefix(s, Embed) {
		return []string{s}, nil
	}
	s, err := expandHome(s, home)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(s) {
		s = filepath.Join(filepath.Dir(file), s)
	}
	if !strings.ContainsAny(s, "*?[") {
		return []string{s}, nil
	}
	matches, err := filepath.Glob(s)
	if err != nil {
		return nil, fmt.Errorf("Malformed glob %s: %w", s, err)
	}
	return matches, nil // Glob sorts them
}

func expandHome(p, home string) (string, error) {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p, nil
	}
	if home == "" {
		return "", fmt.Errorf("Can't expand %s: no home directory", p)
	}
	return filepath.Join(home, p[1:]), nil
}

var Shipped = []string{Embed + "base", Embed + "agent", Embed + "session", Embed + "facets", Embed + "usage", Embed + "memos", Embed + "conventions", Embed + "docs"}

var Builtin = append(Shipped[:len(Shipped):len(Shipped)], Embed+"setup")

func Stores(given []string, config string) Setup {
	if len(given) > 0 {
		return Setup{Stores: given}
	}
	path := config
	if path == "" {
		var err error
		if path, err = DefaultConfig(); err != nil {
			return Setup{Stores: Builtin, NoConfig: true}
		}
	}
	setup, err := LoadConfig(path)
	if config == "" && errors.Is(err, fs.ErrNotExist) {
		return Setup{Stores: Builtin, NoConfig: true}
	}
	if err != nil {
		return Setup{Problems: []store.Problem{{Name: PConfig, Store: path, Msg: cause(err)}}}
	}
	return setup
}
