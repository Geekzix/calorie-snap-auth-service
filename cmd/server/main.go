package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/Geekzix/auth-service/internal/config"
)

func main() {

	logJsonHandler := slog.NewJSONHandler(os.Stdout, nil)
	logger := slog.New(logJsonHandler).With(
		slog.String("service", "auth-service"),
		slog.String("env", config.AppEnv()),
	)

	// set global logger
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := &http.Server{
		Addr:         cfg.HttpAddr,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	serverErrorsChan := make(chan error, 1)
	go func() {
		slog.Info("server is up and running", "address", cfg.HttpAddr)
		serverErrorsChan <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		slog.Info("shutdown signal received.")
	case err := <-serverErrorsChan:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server crashed", "error", err)
			os.Exit(1)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
		if closeErr := server.Close(); closeErr != nil {
			slog.Error("server close failed", "error", closeErr)
		}
		os.Exit(1)
	}
}
