package transport

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/orbit-online/agent-memos/internal/txtar"
)

type Created struct {
	Path       string `json:"path" jsonschema:"the store file written"`
	Config     string `json:"config" jsonschema:"the config file to list it in"`
	Loaded     bool   `json:"loaded,omitempty" jsonschema:"true when the config already loads the store, so there is nothing to add"`
	Entry      string `json:"entry,omitempty" jsonschema:"the entry to add to the stores list of the config: relative to the config's directory, or from ~ or the root"`
	ConfigText string `json:"config_text,omitempty" jsonschema:"when the config file doesn't exist: the whole file for the user to create"`
	Hash       string `json:"hash" jsonschema:"SHA-256 of the file as written"`
}

// Test hook: move gives a new store file its name.
var move = moveNew

// No path and no hidden file.
var storeFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func (s Service) CreateStore(setup func() Setup, file, name, description, dir string) (Created, error) {
	if s.Config == "" {
		return Created{}, errors.New("There is no config file to list the store in")
	}
	home, _ := os.UserHomeDir()
	dir, err := expandHome(dir, home)
	if err != nil {
		return Created{}, err
	}
	if dir != "" {
		if !filepath.IsAbs(dir) {
			return Created{}, fmt.Errorf("%s isn't an absolute path or one from ~", dir)
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			return Created{}, fmt.Errorf("%s isn't an existing directory", dir)
		}
	}
	if !storeFile.MatchString(file) {
		return Created{}, fmt.Errorf("%q isn't a store file name: letters, digits, ., _ and -, starting with a letter or digit, without .memo", file)
	}
	if strings.ContainsAny(name+description, "\r\n") {
		return Created{}, errors.New("A store name or description is one line")
	}
	file = strings.TrimSuffix(file, ".memo") + ".memo"
	src := []byte("This store was created by memo's create_store. Once the config lists it,\n" +
		"write_memo adds memos to it.\n" +
		"-- store/properties --\nversion=1.0\nname=" + name + "\n")
	if description != "" {
		src = append(src, "description="+description+"\n"...)
	}
	st, ps := txtar.Decode(src, file)
	if len(ps) == 0 && (st == nil || st.Name != name || len(st.Memos) > 0 || len(st.Injectors) > 0 || len(st.Static) > 0 || len(st.Types) > 0) {
		return Created{}, errors.New("The store name or description reads as more than a property")
	}
	if len(ps) > 0 {
		var b strings.Builder
		b.WriteString("The store would have problems, so it isn't written:")
		for _, p := range ps {
			b.WriteString("\n" + p.Name + ": " + p.Detail())
		}
		return Created{}, errors.New(b.String())
	}
	configDir := filepath.Dir(s.Config)
	if dir == "" {
		dir = configDir
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Created{}, fmt.Errorf("Can't create %s: %s", dir, cause(err))
		}
	}
	path := filepath.Join(filepath.Clean(dir), file)
	if err := writeNew(path, src); err != nil {
		return Created{}, err
	}
	// A glob in the config matches only files that exist, so whether it
	// loads the store shows once it's written.
	out := Created{Path: path, Config: s.Config, Hash: Hash(src)}
	if out.Loaded = slices.Contains(setup().Stores, path); out.Loaded {
		return out, nil
	}
	out.Entry = filepath.ToSlash(path)
	if rel, ok := under(configDir, path); ok {
		out.Entry = rel
	} else if rel, ok := under(home, path); ok && filepath.Dir(filepath.Clean(home)) != filepath.Clean(home) {
		// Under a root home, or none, every path would take the ~/ form.
		out.Entry = "~/" + rel
	}
	if _, err := os.Stat(s.Config); errors.Is(err, os.ErrNotExist) {
		out.ConfigText = "stores:\n"
		for _, b := range append(Shipped, out.Entry) {
			out.ConfigText += "- " + yamlItem(b) + "\n"
		}
	}
	return out, nil
}

// yamlItem writes s as an item of a YAML sequence: plain where it reads
// back as s, otherwise double-quoted.
func yamlItem(s string) string {
	var got []string
	if err := yaml.Unmarshal([]byte("- "+s+"\n"), &got); err == nil && len(got) == 1 && got[0] == s {
		return s
	}
	quoted, _ := json.Marshal(s)
	return string(quoted)
}

// writeNew writes the file at path, which must not exist, through a
// temporary file next to it. A server whose config loads the file
// through a glob can edit it as soon as it exists, so it appears whole.
func writeNew(path string, src []byte) error {
	tmp := filepath.Join(filepath.Dir(path), fmt.Sprintf(".%s.%x", filepath.Base(path), rand.Uint64()))
	if err := writeExcl(tmp, src); err != nil {
		return fmt.Errorf("Can't write next to %s: %s", path, cause(err))
	}
	// Once moved into place there is nothing left to remove; once
	// linked, the temporary name.
	defer os.Remove(tmp)
	err := move(tmp, path)
	if err != nil && !errors.Is(err, os.ErrExist) {
		// A file system without hard links, such as FAT. There the file
		// exists empty until written.
		err = writeExcl(path, src)
	}
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s exists; create_store never replaces a file", path)
	}
	if err != nil {
		return fmt.Errorf("Can't write %s: %s", path, cause(err))
	}
	return nil
}

// writeExcl creates the file at path, which must not exist, with src,
// and removes it again if the write fails.
func writeExcl(path string, src []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(src)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

func under(dir, path string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}
