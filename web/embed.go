package web

import "embed"

// Content contains the dependency-free comparison page.
//
//go:embed index.html app.js styles.css
var Content embed.FS
