package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"diagnosticcase/internal/diag"
	"diagnosticcase/internal/httpapi"
)

//go:embed web
var embeddedWeb embed.FS

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	dataDir := env("DATA_DIR", "data")
	sourceRoot := env("SOURCE_ROOT", ".")
	code := detectCodeVersion()

	store, err := diag.NewStore(dataDir)
	if err != nil {
		return err
	}
	aligner, err := diag.NewAligner(sourceRoot)
	if err != nil {
		return err
	}
	service := diag.NewService(store, aligner, diag.LocalMock{}, code)
	assets, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		return err
	}
	handler := httpapi.New(service, store, assets, aligner.Root()).Handler()

	address := env("ADDR", "")
	if address == "" {
		if port := env("PORT", ""); port != "" {
			address = ":" + port
		} else {
			address = ":8080"
		}
	}
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	slog.Info("diagnostic service listening",
		"address", address,
		"dataDir", store.Dir(),
		"sourceRoot", aligner.Root(),
		"revision", code.ShortRevision(),
	)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func detectCodeVersion() diag.CodeVersion {
	revision := env("CODE_REVISION", "")
	branch := env("CODE_BRANCH", "")
	dirty := false
	if revision == "" {
		revision = gitValue("rev-parse", "--short", "HEAD")
	}
	if branch == "" {
		branch = gitValue("rev-parse", "--abbrev-ref", "HEAD")
	}
	if value := env("CODE_DIRTY", ""); value != "" {
		parsed, _ := strconv.ParseBool(value)
		dirty = parsed
	} else {
		dirty = gitValue("status", "--porcelain") != ""
	}
	if revision == "" {
		revision = "dev"
	}
	if branch == "" {
		branch = "local"
	}
	return diag.CodeVersion{
		Revision:   revision,
		Branch:     branch,
		Dirty:      dirty,
		CapturedAt: time.Now().UTC(),
	}
}

func gitValue(args ...string) string {
	command := exec.Command("git", args...)
	command.Stderr = nil
	output, err := command.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func env(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func init() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))
}
