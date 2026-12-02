package main

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:static
var staticAssets embed.FS

func staticHandler() http.Handler {
	sub, err := fs.Sub(staticAssets, "static")
	if err != nil {
		panic(err)
	}
	return http.FileServerFS(sub)
}
