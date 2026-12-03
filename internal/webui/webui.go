package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS is a function that returns the built UI files, rooted at the site root, or nil when the UI
// has not been built.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil
	}

	_, err = fs.Stat(sub, "index.html")
	if err != nil {
		return nil
	}

	return sub
}
