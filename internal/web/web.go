// Package web embeds the dashboard user interface (plain HTML/CSS/JS, no
// external resources) served by the service API and by the setup server.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var files embed.FS

// FS returns the UI files with index.html at the root.
func FS() fs.FS {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
