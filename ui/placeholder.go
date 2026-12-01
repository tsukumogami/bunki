//go:build !embedui

// Package ui holds the page bunki-core serves. Built with the embedui tag it
// embeds the page the ui build wrote to ui/dist; without the tag it serves a
// placeholder, so the Go code builds and tests without a Node toolchain.
package ui

import (
	"embed"
	"io/fs"
)

//go:embed placeholder
var placeholder embed.FS

// Page returns the placeholder page.
func Page() fs.FS {
	sub, err := fs.Sub(placeholder, "placeholder")
	if err != nil {
		panic(err)
	}
	return sub
}
