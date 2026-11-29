package transport

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"

	"github.com/orbit-online/agent-memos/store"
)

// PConfig is the problem of a config file that can't be used.
const PConfig = "config"

// Config is memo's config file.
type Config struct {
	// Schema names the config's JSON Schema for editors; memo ignores it.
	Schema string `yaml:"$schema"`
	// Stores are store files, globs, and embedded stores (`embed:base`),
	// in store order. A relative path is relative to the config file's
	// directory; `~` is the home directory. A glob's matches are in file
	// name order.
	Stores []string `yaml:"stores"`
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

// LoadConfig reads a config file and returns its stores as paths.
func LoadConfig(path string) ([]string, error) {
	src, err := readPortable(path)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := yaml.NewDecoder(strings.NewReader(string(src)))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("Malformed config: %w", err)
	}
	home, _ := os.UserHomeDir()
	var stores []string
	for _, s := range c.Stores {
		if strings.HasPrefix(s, Embed) {
			stores = append(stores, s)
			continue
		}
		if s == "~" || strings.HasPrefix(s, "~/") {
			if home == "" {
				return nil, fmt.Errorf("Can't expand %s: no home directory", s)
			}
			s = home + s[1:]
		}
		if !filepath.IsAbs(s) {
			s = filepath.Join(filepath.Dir(path), s)
		}
		if !strings.ContainsAny(s, "*?[") {
			stores = append(stores, s)
			continue
		}
		matches, err := filepath.Glob(s)
		if err != nil {
			return nil, fmt.Errorf("Malformed glob %s: %w", s, err)
		}
		stores = append(stores, matches...) // Glob sorts them
	}
	return stores, nil
}

// Shipped is every store memo ships for a config to name, in the order
// Builtin loads them.
var Shipped = []string{Embed + "base", Embed + "agent", Embed + "session", Embed + "facets", Embed + "usage", Embed + "memos", Embed + "conventions", Embed + "docs"}

// Builtin is the config's stores when there is no config file at the
// default path: Shipped, then embed:setup, which says there is none yet.
var Builtin = append(Shipped[:len(Shipped):len(Shipped)], Embed+"setup")

// Stores resolves the stores of a call: the given ones when there are
// any, otherwise those of the config file at config, or of the default
// config file when config is "", or Builtin when there is none there. A
// config file that can't be used is a problem, and so is a missing one
// that config names.
func Stores(given []string, config string) ([]string, []store.Problem) {
	if len(given) > 0 {
		return given, nil
	}
	path := config
	if path == "" {
		var err error
		if path, err = DefaultConfig(); err != nil {
			return Builtin, nil
		}
	}
	stores, err := LoadConfig(path)
	if config == "" && errors.Is(err, fs.ErrNotExist) {
		return Builtin, nil
	}
	if err != nil {
		return nil, []store.Problem{{Name: PConfig, Store: path, Msg: cause(err)}}
	}
	return stores, nil
}
