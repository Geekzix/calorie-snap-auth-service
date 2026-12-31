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
	"github.com/joho/godotenv"
)

func main() {

	// only for local run
	_ = godotenv.Load()
	// if err != nil {
	// 	slog.Error("No .env file found")
	// 	os.Exit(1)
	// }

	logJsonHandler := slog.NewJSONHandler(os.Stdout, nil)
	logger := slog.New(logJsonHandler).With(
		slog.String("svc", "auth-service"),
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

	slog.Info("Config loaded successfuly.")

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
	if err != nil {
		slog.Error("db connection failed", "error", err)
		os.Exit(1)
	}

	slog.Info("DB successfuly connected")

	otpKey, err := auth.OTPKeyFromHex(cfg.OTP.HMACKey)
	if err != nil {
		slog.Error("OTP configuration invalid", "error", err)
		os.Exit(1)
	}
	otpService, err := auth.NewOTPService(db, otpKey, auth.DevelopmentSender{Logger: slog.Default()}, auth.OTPSettings{TTL: cfg.OTP.TTL, MaxAttempts: cfg.OTP.MaxAttempts, ResendLimit: cfg.OTP.ResendLimit, ResendWindow: cfg.OTP.ResendWindow, LockDuration: cfg.OTP.LockDuration, RegistrationTokenTTL: cfg.OTP.RegistrationTokenTTL})
	if err != nil {
		slog.Error("OTP service initialization failed", "error", err)
		os.Exit(1)
	}

	handler := server.NewRouter(&server.RouterDeps{
		AuthHandler:    auth.NewAuthHandler(auth.NewRegisterService(db, otpService), otpService),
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
		slog.Info("Server is up and running", "address", httpCfg.HttpAddr)
		serverErrorsChan <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		slog.Info("Shutdown signal received.")
	case err := <-serverErrorsChan:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Http server crashed", "error", err)
			os.Exit(1)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Graceful shutdown failed", "error", err)
		if closeErr := server.Close(); closeErr != nil {
			slog.Error("Server close failed", "error", closeErr)
		}
		os.Exit(1)
	}
}
