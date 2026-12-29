package web

import (
	"embed"
	"io/fs"
)

//go:embed dist
var assets embed.FS

// Frontend contains the CLI browser analysis page.
var Frontend, _ = fs.Sub(assets, "dist")
