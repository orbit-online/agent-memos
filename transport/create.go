package transport

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/orbit-online/agent-memos/txtar"
)

// Created is the result of CreateStore: where the store file is, and
// what the user adds to the config so that calls load it.
type Created struct {
	Path   string `json:"path" jsonschema:"the store file written"`
	Config string `json:"config" jsonschema:"the config file to list it in"`
	Entry  string `json:"entry" jsonschema:"the entry to add to the stores list of the config, relative to the config's directory"`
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
// name and description given, next to the config file. It never writes
// the config, and refuses when the file exists: the user lists the store
// in the config, and edits change it from then on.
func (s Service) CreateStore(file, name, description string) (Created, error) {
	if s.Config == "" {
		return Created{}, errors.New("There is no config file, so no directory to create a store in")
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
	dir := filepath.Dir(s.Config)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Created{}, fmt.Errorf("Can't create %s: %s", dir, cause(err))
	}
	path := filepath.Join(dir, file)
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
	out := Created{Path: path, Config: s.Config, Entry: file, Hash: Hash(src)}
	if _, err := os.Stat(s.Config); errors.Is(err, os.ErrNotExist) {
		out.ConfigText = "stores:\n"
		for _, b := range append(Builtin, file) {
			out.ConfigText += "- " + b + "\n"
		}
	}
	return out, nil
}
