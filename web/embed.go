// Package web embeds the built Svelte UI (web/dist, built by "npm run build").
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist is the built UI; it only holds .gitkeep when the UI was not built.
var Dist, _ = fs.Sub(dist, "dist")
