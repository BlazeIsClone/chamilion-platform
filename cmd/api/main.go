// Command api serves the public REST API (and, from M4, the MCP endpoint).
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/blazeisclone/chamilion-platform/internal/identity/app"
	"github.com/blazeisclone/chamilion-platform/internal/identity/infra"
	"github.com/blazeisclone/chamilion-platform/internal/platform/auth"
	"github.com/blazeisclone/chamilion-platform/internal/platform/brand"
	"github.com/blazeisclone/chamilion-platform/internal/platform/config"
	"github.com/blazeisclone/chamilion-platform/internal/platform/db"
	"github.com/blazeisclone/chamilion-platform/internal/platform/logging"
	transport "github.com/blazeisclone/chamilion-platform/internal/transport/http"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api exited", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		return err
	}
	slog.SetDefault(logging.New(os.Stdout, level))

	b, err := brand.Load(cfg.BrandFile)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	var verifier auth.Verifier
	switch cfg.AuthMode {
	case "dev":
		slog.Warn("DEV AUTH MODE: tokens are minted locally, never use outside development")
		verifier = auth.NewDev(cfg.DevAuthSecret)
	case "workos":
		if verifier, err = auth.NewWorkOS(ctx, cfg.WorkOSClientID, cfg.WorkOSAPIKey, cfg.WorkOSIssuer); err != nil {
			return err
		}
	}

	identity := app.NewService(infra.NewStore(database), verifier, cfg.InviteTTL, b.AppURL)
	srv := transport.NewServer(identity, verifier, b, func(r *http.Request) error {
		return database.Pool.Ping(r.Context())
	})

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", cfg.HTTPAddr, "auth_mode", cfg.AuthMode, "env", cfg.Env)
		errCh <- httpSrv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return httpSrv.Shutdown(shutdownCtx)
}
