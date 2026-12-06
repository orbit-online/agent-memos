package transport

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"

	"github.com/orbit-online/agent-memos/store"
)

const PConfig = "config"

type Config struct {
	// Schema exists so that KnownFields accepts $schema.
	Schema string  `yaml:"$schema"`
	Stores []Entry `yaml:"stores"`
}

type Entry struct {
	Store   string   `yaml:"store"`
	Disable []string `yaml:"disable"`
	Exclude []string `yaml:"exclude"`
}

// KnownFields doesn't reach a custom unmarshaler, so this checks the keys
// itself.
func (e *Entry) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		return n.Decode(&e.Store)
	}
	if n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if k := n.Content[i]; k.Value != "store" && k.Value != "disable" && k.Value != "exclude" {
				return fmt.Errorf("line %d: field %s not found in a store entry", k.Line, k.Value)
			}
		}
	}
	type plain Entry
	if err := n.Decode((*plain)(e)); err != nil {
		return err
	}
	if e.Store == "" {
		return fmt.Errorf("line %d: a store entry without a store", n.Line)
	}
	return nil
}

type Setup struct {
	Stores   []string
	Disable  map[string][]string // by store as loaded
	Exclude  map[string][]string // by store as loaded
	Problems []store.Problem     // found before loading, such as the config's
}

func (s Setup) Disables(source, slug string) bool { return matches(s.Disable[source], slug) }

func (s Setup) Excludes(source, slug string) bool { return matches(s.Exclude[source], slug) }

func matches(globs []string, slug string) bool {
	for _, g := range globs {
		if ok, _ := path.Match(g, slug); ok {
			return true
		}
	}
	return false
}

func DefaultConfig() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("No config directory: %w", err)
	}
	return filepath.Join(dir, "agent-memos", "config.yaml"), nil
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

func LoadConfig(file string) (Setup, error) {
	src, err := readPortable(file)
	if err != nil {
		return Setup{}, err
	}
	var c Config
	dec := yaml.NewDecoder(strings.NewReader(string(src)))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		// A yaml error lists one problem per indented line; a detail is one line.
		return Setup{}, fmt.Errorf("Malformed config: %s", regexp.MustCompile(`\n\s*`).ReplaceAllString(err.Error(), " "))
	}
	home, _ := os.UserHomeDir()
	var out Setup
	for _, e := range c.Stores {
		if err := checkGlobs("disable", e.Store, e.Disable); err != nil {
			return Setup{}, err
		}
		if err := checkGlobs("exclude", e.Store, e.Exclude); err != nil {
			return Setup{}, err
		}
		stores, err := expand(e.Store, file, home)
		if err != nil {
			return Setup{}, err
		}
		out.Stores = append(out.Stores, stores...)
		out.Disable = addGlobs(out.Disable, stores, e.Disable)
		out.Exclude = addGlobs(out.Exclude, stores, e.Exclude)
	}
	return out, nil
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
			return Setup{Stores: Builtin}
		}
	}
	setup, err := LoadConfig(path)
	if config == "" && errors.Is(err, fs.ErrNotExist) {
		return Setup{Stores: Builtin}
	}
	if err != nil {
		return Setup{Problems: []store.Problem{{Name: PConfig, Store: path, Msg: cause(err)}}}
	}
	return setup
}
