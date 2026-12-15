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
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil)) // created a structured logger (every line is a message plus key value pairs)

	mux := http.NewServeMux() // server makes a go routine for every client automatically
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		logger.Info("health check", "remote", r.RemoteAddr)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}` + "\n"))
	})

	srv := &http.Server{
		Addr:              ":8081",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, //kills any connection that doesn't finish sending its headers within 5 seconds.
		// drops slow/hanging clients (protects against Slowloris DoS attacks)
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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second) // after info is logged, this creates a variable shutdownCtx with timer
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil { // the timer is passed in srv.shutdown and after 10 secs over, server shuts down
		// srv.Shutdown(shutdownCtx) It stops accepting new connections. and the instant the last active request finishes shuts down
		//which could be 5ms, 10s is just the max timeout before it gives up.
		logger.Error("shutdown Failed", "err", err)
	}
	logger.Info("server stopped")

}
