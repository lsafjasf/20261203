// Command docguard isolates external documents, quarantines fragments with
// unauthorized tool intent, and serves a security notice page.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"docguard/internal/detect"
	"docguard/internal/pipeline"
	"docguard/internal/record"
	"docguard/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "process":
		err = runProcess(os.Args[2:])
	case "serve":
		err = runServe(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  docguard process --file doc.txt --id DOC-001 --source SRC --reviewer R --handler H --out DIR
  docguard serve --dir DIR --addr :8080`)
}

func runProcess(args []string) error {
	fs := flag.NewFlagSet("process", flag.ContinueOnError)
	file := fs.String("file", "", "external document to process")
	id := fs.String("id", "", "original document identifier")
	source := fs.String("source", "", "document source")
	reviewer := fs.String("reviewer", "", "reviewer name")
	handler := fs.String("handler", "", "handler name")
	out := fs.String("out", "out", "output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" || *id == "" || *reviewer == "" || *handler == "" {
		return fmt.Errorf("--file, --id, --reviewer and --handler are required")
	}

	content, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	res := pipeline.Process(*id, *source, string(content), detect.NewMockDetector())

	store, err := record.NewStore(*out)
	if err != nil {
		return err
	}
	rec, err := store.Save(record.Meta{
		DocumentID: *id,
		Source:     *source,
		Reviewer:   *reviewer,
		Handler:    *handler,
	}, res, time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("document %s isolated (%s): %d/%d fragments quarantined\nrecord: %s\n",
		rec.DocumentID, rec.IsolationVersion, len(rec.Quarantined), rec.FragmentTotal,
		store.RecordPath(rec.DocumentID))
	return nil
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dir := fs.String("dir", "out", "record store directory")
	addr := fs.String("addr", ":8080", "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	store, err := record.NewStore(*dir)
	if err != nil {
		return err
	}
	fmt.Printf("security notice page: http://localhost%s/\n", *addr)
	return http.ListenAndServe(*addr, web.NewHandler(store))
}
