// Package examples provides the fictional store map bundled with the CLI.
package examples

import (
	"embed"
	"io/fs"
	"os"
)

//go:embed demo/*.iw demo/observed/*.iw demo/spaces/*/*.iw
var store embed.FS

// CopyDemo writes the bundled map to an empty directory.
func CopyDemo(dir string) error {
	root, err := fs.Sub(store, "demo")
	if err != nil {
		return err
	}
	return os.CopyFS(dir, root)
}
