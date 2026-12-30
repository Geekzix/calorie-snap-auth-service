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
	"github.com/Geekzix/auth-service/internal/infra"
	"github.com/Geekzix/auth-service/internal/middleware"
	"github.com/Geekzix/auth-service/internal/server"
	"github.com/Geekzix/auth-service/internal/token"
)

func main() {

	logJsonHandler := slog.NewJSONHandler(os.Stdout, nil)
	logger := slog.New(logJsonHandler).With(
		slog.String("service", "auth-service"),
		slog.String("env", config.AppEnv()),
	)

	// set global logger
	slog.SetDefault(logger)

	// load config
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}

	// load keys
	keysSet, err := token.LoadKeySet(token.KeySetConfig{
		Active: token.KeySpec{
			ID:       cfg.JWT.ActiveKeyID,
			PEM:      cfg.JWT.ActivePriv.PEM,
			FilePath: cfg.JWT.ActivePriv.FilePath,
		},
		Previous: []token.KeySpec{
			{
				ID:       cfg.JWT.PrevKeyID,
				PEM:      cfg.JWT.PrevPub.PEM,
				FilePath: cfg.JWT.PrevPub.FilePath,
			},
		},
		AllowEphemeral: cfg.JWT.AllowEmphemeralKey,
	})

	jwtMgr, err := token.NewManager(keysSet, cfg.JWT.Issuer, cfg.JWT.AccessTTL)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// db connect
	db, err := infra.Connect(ctx, cfg.DB)
	handler := server.NewRouter(&server.RouterDeps{
		AuthHandler:    auth.NewAuthHandler(),
		JWKSHandler:    jwtMgr.ServeJWKS,
		AuthMiddleware: middleware.RequireAuth(jwtMgr),
		AllowOrigins:   cfg.API.AllowOrigins,
		ApiCfg:         &cfg.API,
		Db:             db,
	})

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
