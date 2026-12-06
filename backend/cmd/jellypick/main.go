// Command jellypick runs the Jellypick API server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/buildinfo"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
	"github.com/imeghazi/jellypick/backend/internal/httpapi"
	"github.com/imeghazi/jellypick/backend/web"
)

// shutdownTimeout bounds how long in-flight requests may keep running after a
// termination signal arrives.
const shutdownTimeout = 15 * time.Second

// readTimeout bounds how long the server waits for the client to send headers.
const readTimeout = 30 * time.Second

// writeTimeout bounds how long the server waits to write a response.
const writeTimeout = 60 * time.Second

// idleTimeout bounds how long a keep-alive connection stays open.
const idleTimeout = 90 * time.Second

// startupTimeout bounds the work done before the listener opens: discovering the
// identity provider and purging dead sessions.
const startupTimeout = 30 * time.Second

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if err := run(*showVersion); err != nil {
		fmt.Fprintf(os.Stderr, "jellypick: %v\n", err)
		os.Exit(1)
	}
}

// run performs the whole startup sequence and returns a non nil error when the
// process must exit. It is separated from main so it can be tested and so the
// exit code stays in one place.
func run(showVersion bool) error {
	if showVersion {
		fmt.Fprintln(os.Stdout, buildinfo.Version)
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading the configuration: %w", err)
	}

	logger := newLogger(cfg.LogLevel)
	logger.Info("starting jellypick",
		"version", cfg.Version,
		"database_driver", string(cfg.Database.Driver),
		"oidc_enabled", cfg.OIDC.Enabled,
		"local_auth_enabled", cfg.LocalAuth.Enabled)

	client, err := database.Open(context.Background(), cfg.Database)
	if err != nil {
		return fmt.Errorf("opening the database: %w", err)
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			logger.Error("closing the database failed", "error", closeErr.Error())
		}
	}()

	startupCtx, stopStartup := context.WithTimeout(context.Background(), startupTimeout)
	defer stopStartup()

	auth := authn.NewService(client, cfg)
	oidcClient, err := authn.NewOIDCClient(startupCtx, cfg)
	if err != nil {
		return fmt.Errorf("connecting to the identity provider: %w", err)
	}
	local := authn.NewLocalAuth(auth, cfg)

	purged, err := auth.PurgeExpired(startupCtx)
	if err != nil {
		logger.Warn("the expired sessions could not be purged", "error", err.Error())
	} else if purged > 0 {
		logger.Info("purged the expired sessions", "count", purged)
	}

	if cfg.LocalAuth.Enabled {
		// The configuration refuses to start without a network list, so this only
		// records where the administrator login can be reached from.
		networks := make([]string, 0, len(cfg.LocalAuth.AllowedCIDRs))
		for _, network := range cfg.LocalAuth.AllowedCIDRs {
			networks = append(networks, network.String())
		}
		logger.Info("the break-glass login is enabled", "allowed_networks", networks,
			"trust_proxy", cfg.Server.TrustProxy)
	}

	spaFiles, spaErr := web.Files()
	if spaErr != nil {
		// The API stays reachable so an operator can still diagnose the instance,
		// but every browser path answers a not found until the build is fixed.
		logger.Warn("the interface could not be embedded", "error", spaErr.Error())
		spaFiles = nil
	}

	server, serverErr := httpapi.New(cfg, client, logger, auth, oidcClient, local, spaFiles)
	if serverErr != nil {
		return fmt.Errorf("building the HTTP server: %w", serverErr)
	}

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           server.Handler(),
		ReadHeaderTimeout: readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	return serve(logger, httpServer, cfg)
}

// serve starts the listener and blocks until a termination signal arrives, then
// shuts down gracefully. It returns nil when the shutdown completed cleanly.
func serve(logger *slog.Logger, server *http.Server, cfg *config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errs := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", server.Addr, "public_base_url", cfg.Server.PublicBaseURL)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
		close(errs)
	}()

	select {
	case err := <-errs:
		if err != nil {
			return fmt.Errorf("the HTTP server stopped: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining connections")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}
	logger.Info("shutdown complete")
	return nil
}

// newLogger builds the structured logger for the configured level.
func newLogger(level string) *slog.Logger {
	var slogLevel slog.Level
	switch level {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn", "warning":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slogLevel})
	return slog.New(handler)
}
