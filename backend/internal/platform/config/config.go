// Package config lee la configuración desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"log/slog"
)

// Version se inyecta con -ldflags en el build (ver backend/Dockerfile).
var Version = "dev"

// minKeyLen es el mínimo de KAIZEN_JWT_SIGNING_KEY y KAIZEN_TOKEN_HMAC_KEY (ADR-0004 §4-5).
const minKeyLen = 32

type Config struct {
	Env         string
	HTTPAddr    string
	LogLevel    slog.Level
	DatabaseURL string
	// JWTSigningKey firma los access JWT. TokenHMACKey calcula token_hash. Ninguna se loguea.
	JWTSigningKey string
	TokenHMACKey  string
}

// Load usa lookup (os.LookupEnv en producción). Los errores nunca incluyen el valor de DATABASE_URL ni de las claves.
func Load(lookup func(key string) (string, bool)) (Config, error) {
	get := func(key, def string) string {
		if v, ok := lookup(key); ok && v != "" {
			return v
		}
		return def
	}

	cfg := Config{
		Env:           get("KAIZEN_ENV", "local"),
		HTTPAddr:      get("KAIZEN_HTTP_ADDR", ":8080"),
		DatabaseURL:   get("KAIZEN_DATABASE_URL", ""),
		JWTSigningKey: get("KAIZEN_JWT_SIGNING_KEY", ""),
		TokenHMACKey:  get("KAIZEN_TOKEN_HMAC_KEY", ""),
	}
	if cfg.Env != "local" && cfg.Env != "production" {
		return Config{}, fmt.Errorf("KAIZEN_ENV: invalid value %q", cfg.Env)
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("KAIZEN_DATABASE_URL is required")
	}
	if len(cfg.JWTSigningKey) < minKeyLen {
		return Config{}, errors.New("KAIZEN_JWT_SIGNING_KEY must be at least 32 bytes")
	}
	if len(cfg.TokenHMACKey) < minKeyLen {
		return Config{}, errors.New("KAIZEN_TOKEN_HMAC_KEY must be at least 32 bytes")
	}
	if cfg.JWTSigningKey == cfg.TokenHMACKey {
		return Config{}, errors.New("KAIZEN_JWT_SIGNING_KEY and KAIZEN_TOKEN_HMAC_KEY must differ")
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(get("KAIZEN_LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("KAIZEN_LOG_LEVEL: %w", err)
	}
	return cfg, nil
}
