package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	
	"github.com/Ayaan00139/PayGrid/internal/platform/config"
	"github.com/Ayaan00139/PayGrid/internal/platform/httpx"
	"github.com/Ayaan00139/PayGrid/internal/platform/logging"
	"github.com/Ayaan00139/PayGrid/internal/platform/postgres"
	"github.com/Ayaan00139/PayGrid/internal/wallet"
)

// version is stamped at build time: go build -ldflag "-X main.version=v1.2.3"
var version = "dev"

func main() {

	cfg, err := loadConfig(config.New(os.LookupEnv))
	if err != nil {
		// no logger cause its settings are part of the configuration
		fmt.Fprintln(os.Stderr, "wallet:", err)
		os.Exit(2)
	}
	logger := logging.New(os.Stdout, logging.Options{
		Service: "wallet",
		Version: version,
		Level:   cfg.LogLevel,
		Format:  cfg.LogFormat,
	})
	// Code that logs through the slog package functions gets our logger too
	slog.SetDefault(logger)
	logger.Info("starting", "env", cfg.Env, "log_level", cfg.LogLevel.String())

	pool, err := postgres.NewPool(context.Background(), cfg.DatabaseURL, int32(cfg.DBMaxConns))
	if err != nil {
		logger.Error("connect to postgres", "err", err)
		os.Exit(1)
	}
	logger.Info("connected to posgres", "max_conns", pool.Config().MaxConns)

	mux := http.NewServeMux() // server makes a go routine for every client automatically
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
	})
	// checks if database is reachable or not
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			logger.WarnContext(ctx, "not ready: database unreachable", "err", err)
			httpx.WriteJSON(w, r, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})

			// VERYYYY IMPORTANT LINE TO FLEX IN INTERVIEW
			// one trade of that when now a wrong method on a write path also gets a 404 instead of 405
			return
		}
		httpx.WriteJSON(w, r, http.StatusOK, map[string]string{"status": "ready"})
	})

	// The wallet API
	svc := wallet.NewService(wallet.NewStore(pool))
	wallet.NewHandler(svc).Register(mux)

	// A JSON 404 for everything that doesnt matches the routes -->
	mux.HandleFunc("/", httpx.NotFound) // It's a catch-all route for any request that doesn't match /healthz or /readyz

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpx.Chain(mux, // these are the middlewares in order
			httpx.RequestID,
			httpx.AccessLog(logger),
			httpx.Recover(logger),
		),
		ReadHeaderTimeout: 5 * time.Second, //kills any connection that doesn't finish sending its headers within 5 seconds.
		// drops slow/hanging clients (protects against Slowloris DoS attacks)

		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
		//Adapts our slog logger so net/http's low-level server errors (e.g. bad TLS/HTTP) also log as JSON at WARN level instead of plain text.
	}

	go func() {
		logger.Info("wallet services listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err: ", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// this is a signal catcher, when SIGTERM is recived it cancels the request rn temporarly.
	defer stop() // stops the signal catcher to clean things up

	<-ctx.Done() // this pauses main until ctx is canceled, then logges the info and move the code forward.
	logger.Info("shutting down server gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout) // after info is logged, this creates a variable shutdownCtx with timer
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil { // the timer is passed in srv.shutdown and after 10 secs over, server shuts down
		// srv.Shutdown(shutdownCtx) It stops accepting new connections automatically. and the instant the last active request finishes shuts down
		//which could be 5ms, 10s is just the max timeout before it gives up.
		logger.Error("shutdown Failed", "err", err)
	}
	logger.Info("server stopped")

	//close the pool after server is closed
	pool.Close()
	logger.Info("database pool closed")

}
