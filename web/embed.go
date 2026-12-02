// Package web 用 go:embed 托管原生 HTML/JavaScript/CSS 静态资源。
package web

import (
	"embed"
	"io/fs"
)

//go:embed index.html app.js styles.css
var assets embed.FS

// FS 返回静态资源根文件系统。
func FS() fs.FS {
	sub, err := fs.Sub(assets, ".")
	if err != nil {
		panic(err)
	}
	return sub
}
