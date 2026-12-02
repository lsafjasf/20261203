// Package web 通过 go:embed 把原生 HTML/CSS/JS 看板打包进 Go 二进制，
// 保证单文件部署也能提供页面。
package web

import "embed"

// Assets 包含看板的全部静态资源。
//
//go:embed index.html styles.css app.js
var Assets embed.FS
