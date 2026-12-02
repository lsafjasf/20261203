package web

import "embed"

// Files contains the dependency-free operator UI.
//
//go:embed index.html app.js styles.css
var Files embed.FS
