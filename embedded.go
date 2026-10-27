// Package agentmemos holds the stores memo ships: the core store of the
// spec, and the stores in stores/.
package agentmemos

import "embed"

//go:generate go run ./internal/docgen

//go:embed spec/core.memo stores/*.memo
var files embed.FS

// Store returns the source of the embedded store name, as a config names
// it after `embed:`: core is spec/core.memo, any other name stores/NAME.memo.
func Store(name string) ([]byte, bool) {
	path := "stores/" + name + ".memo"
	if name == "core" {
		path = "spec/core.memo"
	}
	src, err := files.ReadFile(path)
	return src, err == nil
}
