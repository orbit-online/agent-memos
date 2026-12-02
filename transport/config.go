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

// PConfig is the problem of a config file that can't be used.
const PConfig = "config"

type Config struct {
	// Schema names the config's JSON Schema for editors; memo ignores it.
	Schema string `yaml:"$schema"`
	// Stores are store files, globs, and embedded stores (`embed:base`),
	// in store order. A relative path is relative to the config file's
	// directory; `~` is the home directory. A glob's matches are in file
	// name order.
	Stores []Entry `yaml:"stores"`
}

// Entry is an entry of the stores list: a store, written alone or as the
// store key of a mapping that also has disable.
type Entry struct {
	Store string `yaml:"store"`
	// Disable are globs of the slugs of memos to disable in the store, or
	// in each store a glob matches.
	Disable []string `yaml:"disable"`
}

// UnmarshalYAML reads an entry from a string or a mapping. KnownFields
// doesn't reach a custom unmarshaler, so it checks the keys itself.
func (e *Entry) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		return n.Decode(&e.Store)
	}
	if n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if k := n.Content[i]; k.Value != "store" && k.Value != "disable" {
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

// Setup is what a call loads: the stores, in store order, the slug globs
// of the memos the config disables in each, and the problems found
// before loading, such as the config's.
type Setup struct {
	Stores   []string
	Disable  map[string][]string // by store as loaded
	Problems []store.Problem
}

// Disables reports whether the config disables the memo slug of the store
// loaded from source.
func (s Setup) Disables(source, slug string) bool {
	for _, g := range s.Disable[source] {
		if ok, _ := path.Match(g, slug); ok {
			return true
		}
	}
	return false
}

// DefaultConfig is config.yaml in the agent-memos directory of the user's
// config directory: $XDG_CONFIG_HOME/agent-memos on Linux,
// ~/Library/Application Support/agent-memos on macOS, %AppData%\agent-memos
// on Windows.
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

// LoadConfig reads a config file and returns its stores as paths, with
// the memos it disables.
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
		for _, g := range e.Disable {
			// Slugs contain no /, so path.Match reads a glob the same on
			// every OS.
			if _, err := path.Match(g, ""); err != nil {
				return Setup{}, fmt.Errorf("Malformed glob %s in the disable of %s: %w", g, e.Store, err)
			}
		}
		stores, err := expand(e.Store, file, home)
		if err != nil {
			return Setup{}, err
		}
		out.Stores = append(out.Stores, stores...)
		if len(e.Disable) > 0 {
			if out.Disable == nil {
				out.Disable = map[string][]string{}
			}
			for _, s := range stores {
				out.Disable[s] = append(out.Disable[s], e.Disable...)
			}
		}
	}
	return out, nil
}

// expand returns the stores an entry of the config file names: an
// embedded store as written, a path relative to the config file's
// directory or from ~, or the matches of a glob.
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

// expandHome replaces a leading ~ of p, alone or before a /, with home.
func expandHome(p, home string) (string, error) {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p, nil
	}
	if home == "" {
		return "", fmt.Errorf("Can't expand %s: no home directory", p)
	}
	return home + p[1:], nil
}

// Shipped is every store memo ships for a config to name, in the order
// Builtin loads them.
var Shipped = []string{Embed + "base", Embed + "agent", Embed + "session", Embed + "facets", Embed + "usage", Embed + "memos", Embed + "conventions", Embed + "docs"}

// Builtin is the config's stores when there is no config file at the
// default path: Shipped, then embed:setup, which says there is none yet.
var Builtin = append(Shipped[:len(Shipped):len(Shipped)], Embed+"setup")

// Stores resolves the setup of a call: the given stores when there are
// any, which disable nothing, otherwise those of the config file at
// config, or of the default config file when config is "", or Builtin
// when there is none there. A config file that can't be used is a
// problem, and so is a missing one that config names.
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
