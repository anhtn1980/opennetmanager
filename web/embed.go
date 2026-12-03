// Package web embeds the built user interface (ADR-006).
//
// The files under dist/ are produced by `npm run build`. Before the first UI
// build only dist/.gitkeep exists, so the server still compiles but FS holds no
// index.html.
package web

import "embed"

// FS holds the built UI under the "dist" directory.
//
//go:embed all:dist
var FS embed.FS
