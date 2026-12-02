// Command codesum analyzes git commits into stable, baseline-aware code
// summaries and serves a native HTML/JavaScript review page.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"

	"codesum/internal/analyzer"
	"codesum/internal/gitattr"
	"codesum/internal/store"
	"codesum/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	command := os.Args[1]
	args := os.Args[2:]
	var err error
	switch command {
	case "analyze":
		err = runAnalyze(args)
	case "serve":
		err = runServe(args)
	case "list":
		err = runList(args)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "codesum %s: %v\n", command, err)
		os.Exit(1)
	}
}

func commonFlags(fs *flag.FlagSet) (*string, *string) {
	repo := fs.String("repo", ".", "path to the git repository")
	data := fs.String("data", "./.codesum-data", "directory for JSON documents")
	return repo, data
}

func runAnalyze(args []string) error {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	repo, data := commonFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	rev := "HEAD"
	if fs.NArg() > 0 {
		rev = fs.Arg(0)
	}
	if !gitattr.IsRepo(*repo) {
		return fmt.Errorf("%q is not a git repository", *repo)
	}
	st, state, err := store.Open(*data)
	if err != nil {
		return err
	}
	result, err := analyzer.New(*repo, *data, st, state).Analyze(rev)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	if result.PartialFailure {
		fmt.Fprintf(os.Stderr, "warning: %d file(s) failed; completed summaries retained\n",
			len(result.Failures))
	}
	return nil
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	_, data := commonFlags(fs)
	addr := fs.String("addr", "127.0.0.1:8080", "HTTP listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, state, err := store.Open(*data)
	if err != nil {
		return err
	}
	handler, err := web.New(st, state).Handler()
	if err != nil {
		return err
	}
	fmt.Printf("serving %s on http://%s\n", *data, *addr)
	return http.ListenAndServe(*addr, handler)
}

func runList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	_, data := commonFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, state, err := store.Open(*data)
	if err != nil {
		return err
	}
	summaries, err := st.ListSummaries()
	if err != nil {
		return err
	}
	out := map[string]any{
		"commits":   state.Order,
		"files":     state.Files,
		"summaries": summaries,
	}
	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	return nil
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: codesum <analyze|serve|list> [flags]")
}
