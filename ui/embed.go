//go:build embedui

package ui

import (
	"embed"
	"io/fs"
)

//go:embed dist
var dist embed.FS

// Page returns the built page: index.html and its assets/ directory.
func Page() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
