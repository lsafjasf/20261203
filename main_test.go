package main

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedStepPageStaysNative(t *testing.T) {
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "app.js", "styles.css"} {
		if _, err := fs.ReadFile(web, name); err != nil {
			t.Errorf("embedded asset %s: %v", name, err)
		}
	}
	index, err := fs.ReadFile(web, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.ToLower(string(index))
	if !strings.Contains(page, `id="step-list"`) {
		t.Error("step page does not expose the checkpoint step list")
	}
	for _, framework := range []string{"react", "vue", "svelte", "angular"} {
		if strings.Contains(page, framework) {
			t.Errorf("native step page unexpectedly references %s", framework)
		}
	}
}
