package config

import (
	"log/slog"
	"strings"
	"testing"
)

const (
	db      = "postgres://app@db/kaizen"
	jwtKey  = "jwt-clave-de-prueba-de-treinta-y-dos-bytes"
	hmacKey = "hmac-clave-de-prueba-de-treinta-y-dos-by"
)

// base es el entorno mínimo válido de api.
func base() map[string]string {
	return map[string]string{
		"KAIZEN_DATABASE_URL":    db,
		"KAIZEN_JWT_SIGNING_KEY": jwtKey,
		"KAIZEN_TOKEN_HMAC_KEY":  hmacKey,
	}
}

func with(kv ...string) map[string]string {
	env := base()
	for i := 0; i < len(kv); i += 2 {
		env[kv[i]] = kv[i+1]
	}
	return env
}

func without(keys ...string) map[string]string {
	env := base()
	for _, k := range keys {
		delete(env, k)
	}
	return env
}

func TestLoad(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
		want    Config
	}{
		{
			name: "defaults con los secretos mínimos",
			env:  base(),
			want: Config{Env: "local", HTTPAddr: ":8080", LogLevel: slog.LevelInfo, DatabaseURL: db, JWTSigningKey: jwtKey, TokenHMACKey: hmacKey},
		},
		{
			name: "valores explícitos",
			env: with(
				"KAIZEN_ENV", "production",
				"KAIZEN_HTTP_ADDR", ":9000",
				"KAIZEN_LOG_LEVEL", "debug",
			),
			want: Config{Env: "production", HTTPAddr: ":9000", LogLevel: slog.LevelDebug, DatabaseURL: db, JWTSigningKey: jwtKey, TokenHMACKey: hmacKey},
		},
		{name: "falta DATABASE_URL", env: without("KAIZEN_DATABASE_URL"), wantErr: true},
		{name: "falta KAIZEN_JWT_SIGNING_KEY", env: without("KAIZEN_JWT_SIGNING_KEY"), wantErr: true},
		{name: "falta KAIZEN_TOKEN_HMAC_KEY", env: without("KAIZEN_TOKEN_HMAC_KEY"), wantErr: true},
		{name: "clave JWT de 31 bytes", env: with("KAIZEN_JWT_SIGNING_KEY", strings.Repeat("j", 31)), wantErr: true},
		{name: "clave HMAC de 31 bytes", env: with("KAIZEN_TOKEN_HMAC_KEY", strings.Repeat("h", 31)), wantErr: true},
		{name: "claves iguales", env: with("KAIZEN_TOKEN_HMAC_KEY", jwtKey), wantErr: true},
		{
			name:    "KAIZEN_ENV inválido",
			env:     with("KAIZEN_ENV", "staging"),
			wantErr: true,
		},
		{
			name:    "KAIZEN_LOG_LEVEL inválido",
			env:     with("KAIZEN_LOG_LEVEL", "loud"),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lookup := func(key string) (string, bool) {
				v, ok := tt.env[key]
				return v, ok
			}
			got, err := Load(lookup)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Load() err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Los errores de claves no repiten los valores.
func TestLoadKeyErrorsDoNotEchoValues(t *testing.T) {
	t.Parallel()
	short := "corta-secreta"
	lookup := func(key string) (string, bool) {
		v, ok := with("KAIZEN_JWT_SIGNING_KEY", short)[key]
		return v, ok
	}
	_, err := Load(lookup)
	if err == nil || strings.Contains(err.Error(), short) {
		t.Fatalf("err = %v, want error sin el valor de la clave", err)
	}
}
