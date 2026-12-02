// Package agentmemos holds the stores memo ships: the base store of the
// spec, and the stores in stores/.
package agentmemos

import (
	"embed"
	"errors"
)

//go:generate go run ./internal/docgen

//go:embed spec/base.memo stores/*.memo
var files embed.FS

// Store returns the source of the embedded store name, as a config names
// it after `embed:`: base is spec/base.memo, any other name stores/NAME.memo.
// The error, when memo ships no such store, says so and names it.
func Store(name string) ([]byte, error) {
	path := "stores/" + name + ".memo"
	if name == "base" {
		path = "spec/base.memo"
	}
	if src, err := files.ReadFile(path); err == nil {
		return src, nil
	}
	return nil, errors.New("memo ships no store " + name)
}
