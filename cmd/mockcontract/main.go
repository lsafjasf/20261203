package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"

	"mockcontract/internal/contract"
	"mockcontract/internal/mock"
	"mockcontract/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return fmt.Errorf("missing subcommand")
	}
	switch args[0] {
	case "sync":
		return cmdSync(args[1:])
	case "serve":
		return cmdServe(args[1:])
	case "mark-manual":
		return cmdMarkManual(args[1:])
	default:
		usage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func cmdSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	contractPath := fs.String("contract", "examples/contract.json", "path to the API contract JSON")
	dataDir := fs.String("data", "mockdata", "directory for fixtures and snapshots")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, prov, err := contract.Load(*contractPath)
	if err != nil {
		return err
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	report, err := st.Sync(c, prov)
	if err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(raw))
	return nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	contractPath := fs.String("contract", "examples/contract.json", "path to the API contract JSON")
	dataDir := fs.String("data", "mockdata", "directory for fixtures and snapshots")
	webDir := fs.String("web", "web", "directory holding the native preview page")
	addr := fs.String("addr", ":8080", "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, _, err := contract.Load(*contractPath)
	if err != nil {
		return err
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	st.WebDir = *webDir
	srv, err := mock.NewServer(c, st)
	if err != nil {
		return err
	}
	fmt.Println("mock server listening on", *addr)
	host := *addr
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	}
	fmt.Println("preview page: http://" + host + "/preview")
	return http.ListenAndServe(*addr, srv.Handler())
}

func cmdMarkManual(args []string) error {
	fs := flag.NewFlagSet("mark-manual", flag.ContinueOnError)
	dataDir := fs.String("data", "mockdata", "directory for fixtures and snapshots")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: mark-manual [-data dir] '<fixture id>'")
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	if err := st.MarkManual(fs.Arg(0)); err != nil {
		return err
	}
	fmt.Println("marked as manual:", fs.Arg(0))
	return nil
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  mockcontract sync [-contract file] [-data dir]
  mockcontract serve [-contract file] [-data dir] [-web dir] [-addr :8080]
  mockcontract mark-manual [-data dir] '<fixture id>'`)
}
