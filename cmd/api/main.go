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

	billingapp "github.com/blazeisclone/chamilion-platform/internal/billing/app"
	billinginfra "github.com/blazeisclone/chamilion-platform/internal/billing/infra"
	catalogapp "github.com/blazeisclone/chamilion-platform/internal/catalog/app"
	cataloginfra "github.com/blazeisclone/chamilion-platform/internal/catalog/infra"
	clientsapp "github.com/blazeisclone/chamilion-platform/internal/clients/app"
	clientsinfra "github.com/blazeisclone/chamilion-platform/internal/clients/infra"
	identityapp "github.com/blazeisclone/chamilion-platform/internal/identity/app"
	identityinfra "github.com/blazeisclone/chamilion-platform/internal/identity/infra"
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

	loc, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		return err
	}
	today := func() time.Time {
		y, m, d := time.Now().In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}

	identity := identityapp.NewService(identityinfra.NewStore(database), verifier, cfg.InviteTTL, b.AppURL)
	clients := clientsapp.NewService(clientsinfra.NewStore(database))
	catalog := catalogapp.NewService(cataloginfra.NewStore(database))
	billing := billingapp.NewService(billinginfra.NewStore(database),
		directory{clients: clients, catalog: catalog, identity: identity}, today)
	services := transport.Services{Identity: identity, Clients: clients, Catalog: catalog, Billing: billing}
	srv := transport.NewServer(services, verifier, b, func(r *http.Request) error {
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
