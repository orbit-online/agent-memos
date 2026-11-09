package transport

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/txtar"
)

// Created is the result of CreateStore: where the store file is, and
// what the user adds to the config so that calls load it.
type Created struct {
	Path   string `json:"path" jsonschema:"the store file written"`
	Config string `json:"config" jsonschema:"the config file to list it in"`
	// Loaded is set when the config already loads the file, through a
	// glob that matches it: there's no entry to add then.
	Loaded bool   `json:"loaded,omitempty" jsonschema:"true when the config already loads the store, so there is nothing to add"`
	Entry  string `json:"entry,omitempty" jsonschema:"the entry to add to the stores list of the config: relative to the config's directory, or from ~ or the root"`
	// ConfigText is set when the config file doesn't exist: the whole
	// file to create, the stores memo loads without one and then the
	// new store.
	ConfigText string `json:"config_text,omitempty" jsonschema:"when the config file doesn't exist: the whole file for the user to create"`
	Hash       string `json:"hash" jsonschema:"SHA-256 of the file as written"`
}

// storeFile is the file name CreateStore takes, without .memo: no path,
// nothing hidden.
var storeFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CreateStore writes a new store file named file.memo, with the store
// name and description given, in dir, an existing directory, or next to
// the config file when dir is "". It never writes the config, and refuses
// when the file exists, or when the stores of the call would have problems
// they didn't have, should they load it: the user lists the store in the
// config unless it loads the file already, and edits change it from then
// on.
func (s Service) CreateStore(file, name, description, dir string) (Created, error) {
	if s.Config == "" {
		return Created{}, errors.New("There is no config file to list the store in")
	}
	home, _ := os.UserHomeDir()
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		if home == "" {
			return Created{}, fmt.Errorf("Can't expand %s: no home directory", dir)
		}
		dir = home + dir[1:]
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
	// A glob in the config matches only files that exist, so whether it
	// loads the store shows once it's written.
	before := s.editProblems(nil)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return Created{}, fmt.Errorf("%s exists; create_store never replaces a file", path)
	}
	if err != nil {
		return Created{}, fmt.Errorf("Can't write %s: %s", path, cause(err))
	}
	if _, err := f.Write(src); err != nil {
		f.Close()
		os.Remove(path)
		return Created{}, fmt.Errorf("Can't write %s: %s", path, cause(err))
	}
	if err := f.Close(); err != nil {
		return Created{}, fmt.Errorf("Can't write %s: %s", path, cause(err))
	}
	out := Created{Path: path, Config: s.Config, Hash: Hash(src)}
	if out.Loaded = slices.Contains(s.Current().Stores, path); out.Loaded {
		if added := newProblems(before, s.editProblems(nil)); len(added) > 0 {
			os.Remove(path)
			var b strings.Builder
			b.WriteString("The config loads the file, and the stores would have problems with it, so it isn't written:")
			for _, p := range added {
				b.WriteString("\n" + p.Name + ": " + p.Detail())
			}
			return Created{}, errors.New(b.String())
		}
		return out, nil
	}
	out.Entry = path
	if rel, ok := under(configDir, path); ok {
		out.Entry = rel
	} else if rel, ok := under(home, path); ok && home != "" {
		out.Entry = "~/" + rel
	}
	if _, err := os.Stat(s.Config); errors.Is(err, os.ErrNotExist) {
		out.ConfigText = "stores:\n"
		for _, b := range append(Builtin, out.Entry) {
			out.ConfigText += "- " + b + "\n"
		}
	}
	return out, nil
}

// under returns path relative to dir, with forward slashes, when it is
// inside dir.
func under(dir, path string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}
