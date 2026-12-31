package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

type Numeric interface {
	~int | ~int16 | ~int32 | ~int64 | ~float32 | ~float64
}

type HTTPConfig struct {
	HttpAddr     string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

type APIConfig struct {
	ClientIPHeader string
	AllowOrigins   []string
}

type KeyInfo struct {
	PEM      string
	FilePath string
}

type JWTConfig struct {
	AllowEmphemeralKey bool
	ActiveKeyID        string
	ActivePriv         KeyInfo

	PrevKeyID string
	PrevPub   KeyInfo

	Issuer     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type DbConfig struct {
	URL                   string
	MaxConn               int32
	MinConn               int32
	ConnTimeOut           time.Duration
	MaxConnLifeTime       time.Duration
	MaxConnLifeTimeJitter time.Duration
	MaxConnIdleTime       time.Duration
	HealthCheckPeriod     time.Duration
}

type OTPConfig struct {
	HMACKey              string
	DeliveryMode         string
	TTL                  time.Duration
	MaxAttempts          int16
	ResendLimit          int16
	ResendWindow         time.Duration
	LockDuration         time.Duration
	RegistrationTokenTTL time.Duration
}

type Config struct {
	HTTP            HTTPConfig
	ShutdownTimeout time.Duration // auth server shut down timeout config
	API             APIConfig
	JWT             JWTConfig
	DB              DbConfig
	OTP             OTPConfig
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
		AllowOrigins:   getEnvSlice("ALLOWED_ORIGINS", []string{"http://localhost:3000"}),
	}

	// JWT & Token Config
	jwtCfg := JWTConfig{
		AllowEmphemeralKey: AppEnv() == "dev" || AppEnv() == "development",
		ActiveKeyID:        getEnvString("JWT_ACTIVE_KEY_ID", ""),
		ActivePriv: KeyInfo{
			PEM:      getEnvString("JWT_ACTIVE_PRIV_PEM", ""),
			FilePath: getEnvString("JWT_ACTIVE_PRIV_PATH", ""),
		},
		PrevKeyID: getEnvString("JWT_PREV_KEY_ID", ""),
		PrevPub: KeyInfo{
			PEM:      getEnvString("JWT_PREV_PUB_PEM", ""),
			FilePath: getEnvString("JWT_PREV_PUB_PATH", ""),
		},
		Issuer: getEnvString("JWT_ISSUER", "calorie-snap-auth-server"),
	}

	if jwtCfg.AccessTTL, err = getEnvDuration("JWT_ACCESS_TTL", 15*time.Minute); err != nil {
		return nil, err
	}

	if jwtCfg.RefreshTTL, err = getEnvDuration("JWT_REFRESH_TTL", 7*24*time.Hour); err != nil {
		return nil, err
	}

	// db config
	dbCfg := DbConfig{
		URL: getEnvString("DB_URL", ""),
	}

	if dbCfg.MaxConn, err = getEnvValue("DB_MAX_CONN", int32(50)); err != nil {
		return nil, err
	}
	if dbCfg.MinConn, err = getEnvValue("DB_MIN_CONN", int32(5)); err != nil {
		return nil, err
	}

	if dbCfg.ConnTimeOut, err = getEnvDuration("DB_CONN_TIMEOUT", 10*time.Second); err != nil {
		return nil, err
	}

	if dbCfg.MaxConnLifeTime, err = getEnvDuration("DB_MAX_CONN_LIFETIME", 30*time.Minute); err != nil {
		return nil, err
	}
	if dbCfg.MaxConnIdleTime, err = getEnvDuration("DB_MAX_CONN_IDLE_TIME", 15*time.Minute); err != nil {
		return nil, err
	}

	if dbCfg.HealthCheckPeriod, err = getEnvDuration("DB_HEALTH_CHECK_PERIOD", 1*time.Minute); err != nil {
		return nil, err
	}
	otpCfg := OTPConfig{HMACKey: getEnvString("OTP_HMAC_KEY", ""), DeliveryMode: getEnvString("OTP_DELIVERY_MODE", "mock")}
	if otpCfg.TTL, err = getEnvDuration("OTP_TTL", 5*time.Minute); err != nil {
		return nil, err
	}
	if otpCfg.MaxAttempts, err = getEnvValue("OTP_MAX_ATTEMPTS", int16(5)); err != nil {
		return nil, err
	}
	if otpCfg.ResendLimit, err = getEnvValue("OTP_RESEND_LIMIT", int16(5)); err != nil {
		return nil, err
	}
	if otpCfg.ResendWindow, err = getEnvDuration("OTP_RESEND_WINDOW", 1*time.Hour); err != nil {
		return nil, err
	}
	if otpCfg.LockDuration, err = getEnvDuration("OTP_LOCK_DURATION", 15*time.Minute); err != nil {
		return nil, err
	}
	if otpCfg.RegistrationTokenTTL, err = getEnvDuration("REGISTRATION_TOKEN_TTL", 10*time.Minute); err != nil {
		return nil, err
	}
	if len(otpCfg.HMACKey) < 64 || otpCfg.TTL <= 0 || otpCfg.MaxAttempts <= 0 || otpCfg.ResendLimit <= 0 || otpCfg.ResendWindow <= 0 || otpCfg.LockDuration <= 0 || otpCfg.RegistrationTokenTTL <= 0 || otpCfg.DeliveryMode != "mock" {
		return nil, fmt.Errorf("invalid OTP configuration")
	}
	if AppEnv() != "dev" && AppEnv() != "development" {
		return nil, fmt.Errorf("OTP_DELIVERY_MODE=mock is allowed only in development; configure a real notification provider")
	}

	////
	cfg := &Config{
		HTTP:            HTTP,
		ShutdownTimeout: 10 * time.Second,
		API:             API,
		JWT:             jwtCfg,
		DB:              dbCfg,
		OTP:             otpCfg,
	}

	if cfg.ShutdownTimeout, err = getEnvDuration("SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return nil, err
	}

	return cfg, nil
}

func getEnvValue[T Numeric](key string, fallback T) (T, error) {

	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	bitSize := int(unsafe.Sizeof(T(0)) * 8)
	switch any(T(0)).(type) {
	case float32, float64:
		val, err := strconv.ParseFloat(value, bitSize)
		if err != nil {
			return fallback, err
		}
		return T(val), nil
	default:
		val, err := strconv.ParseInt(value, 10, bitSize)
		if err != nil {
			return fallback, err
		}
		return T(val), nil
	}
}

func getEnvSlice(key string, fallback []string) []string {
	if key == "" {
		return fallback
	}

	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}

	return result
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
