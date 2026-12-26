package config

import (
	"os"
	"time"
)

type HTTPConfig struct {
	HttpAddr     string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

type APIConfig struct {
	ClientIPHeader string
}

type Config struct {
	HTTP            HTTPConfig
	ShutdownTimeout time.Duration // auth server shut down timeout config
	DbUrl           string
	API             APIConfig
}

func AppEnv() string {
	return getEnvString("APP_ENV", "dev")
}

func Load() (*Config, error) {
	// HTTP Server Config
	HTTP := HTTPConfig{
		HttpAddr:     getEnvString("HTTP_ADDR", ":8080"),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	var err error
	if HTTP.ReadTimeout, err = getEnvDuration("HTTP_READ_TIMEOUT", 10*time.Second); err != nil {
		return nil, err
	}
	if HTTP.WriteTimeout, err = getEnvDuration("HTTP_WRITE_TIMEOUT", 15*time.Second); err != nil {
		return nil, err
	}
	if HTTP.IdleTimeout, err = getEnvDuration("HTTP_IDLE_TIMEOUT", 60*time.Second); err != nil {
		return nil, err
	}

	/*
	* ClientIPHeader for client remote ip, Proxy like Traefik, Ingress Nginx, sets X-Forward-For, X-Real-IP header for client ip (when externalTrafficPolicy: Local is set)
	* Or use middleware.ClientIPFromXFFTrustedProxies(1) if you have 1 proxy layer
	* Or use CF-Connecting-IP if you have cloudfalre.
	 */
	API := APIConfig{
		ClientIPHeader: getEnvString("CLIENT_IP_HEADER", "X-Forward-For"),
	}

	cfg := &Config{
		HTTP:            HTTP,
		ShutdownTimeout: 10 * time.Second,
		API:             API,
		DbUrl:           getEnvString("DB_URL", ""),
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
