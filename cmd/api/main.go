package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/Geekzix/auth-service/internal/auth"
	"github.com/Geekzix/auth-service/internal/config"
	"github.com/Geekzix/auth-service/internal/server"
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

	handler := server.NewRouter(&server.RouterDeps{
		AuthHandler:  auth.NewAuthHandler(),
		AllowOrigins: []string{"http://localhost:3000/"},
		ApiCfg:       &cfg.API,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpCfg := cfg.HTTP

	server := &http.Server{
		Addr:         httpCfg.HttpAddr,
		Handler:      handler,
		ReadTimeout:  httpCfg.ReadTimeout,
		WriteTimeout: httpCfg.WriteTimeout,
		IdleTimeout:  httpCfg.IdleTimeout,
	}

	serverErrorsChan := make(chan error, 1)
	go func() {
		slog.Info("server is up and running", "address", httpCfg.HttpAddr)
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
