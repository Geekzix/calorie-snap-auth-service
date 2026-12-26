package config

import (
	"os"
	"time"
)

type Config struct {
	// http server config
	HttpAddr     string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration

	// auth server shut down timeout config
	ShutdownTimeout time.Duration
	DbUrl           string
}

func AppEnv() string {
	return getEnvString("APP_ENV", "dev")
}

func Load() (*Config, error) {
	cfg := &Config{
		HttpAddr:     getEnvString("HTTP_ADDR", ":8080"),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,

		ShutdownTimeout: 10 * time.Second,
		DbUrl:           getEnvString("DB_URL", "postgres://app_user:pwd@localhost:5432/auth_db"),
	}

	var err error

	if cfg.ReadTimeout, err = getEnvDuration("HTTP_READ_TIMEOUT", 10*time.Second); err != nil {
		return nil, err
	}
	if cfg.WriteTimeout, err = getEnvDuration("HTTP_WRITE_TIMEOUT", 15*time.Second); err != nil {
		return nil, err
	}
	if cfg.IdleTimeout, err = getEnvDuration("HTTP_IDLE_TIMEOUT", 60*time.Second); err != nil {
		return nil, err
	}
	if cfg.ShutdownTimeout, err = getEnvDuration("SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return nil, err
	}

	return cfg, nil
}

func getEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	if key == "" {
		return fallback, nil
	}
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return fallback, err
	}

	return duration, nil
}

func getEnvString(key, fallback string) string {
	if key == "" {
		return fallback
	}

	if value := os.Getenv(key); value == "" {
		return fallback
	} else {
		return value
	}
}
