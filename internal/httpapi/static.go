package httpapi

import (
	"embed"
	"io/fs"
)

//go:embed web/*
var webRoot embed.FS

// staticFiles 返回去掉 web 前缀的只读静态文件系统。
func staticFiles() fs.FS {
	sub, err := fs.Sub(webRoot, "web")
	if err != nil {
		panic(err)
	}
	return sub
}
