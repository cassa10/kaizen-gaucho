package identidad

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestRefreshTokenState(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	revokedAt := now.Add(-time.Minute)
	tests := []struct {
		name        string
		token       RefreshToken
		wantRevoked bool
		wantExpired bool
	}{
		{name: "vigente", token: RefreshToken{ExpiresAt: now.Add(time.Hour)}},
		{name: "revocado", token: RefreshToken{ExpiresAt: now.Add(time.Hour), RevokedAt: &revokedAt}, wantRevoked: true},
		{name: "vence exactamente ahora", token: RefreshToken{ExpiresAt: now}, wantExpired: true},
		{name: "vencido", token: RefreshToken{ExpiresAt: now.Add(-time.Second)}, wantExpired: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.token.Revoked(); got != tt.wantRevoked {
				t.Fatalf("Revoked() = %v, want %v", got, tt.wantRevoked)
			}
			if got := tt.token.Expired(now); got != tt.wantExpired {
				t.Fatalf("Expired() = %v, want %v", got, tt.wantExpired)
			}
		})
	}
}

func TestRefreshTokenInGrace(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	tests := []struct {
		name      string
		revokedAt *time.Time
		want      bool
	}{
		{name: "sin revocar"},
		{name: "recién revocado", revokedAt: at(0), want: true},
		{name: "10 s exactos", revokedAt: at(-10 * time.Second), want: true},
		{name: "10 s y 1 ns", revokedAt: at(-10*time.Second - time.Nanosecond)},
		{name: "revocado apenas después", revokedAt: at(time.Second), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := (RefreshToken{RevokedAt: tt.revokedAt}).InGrace(now); got != tt.want {
				t.Fatalf("InGrace() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFamilyLifetimeIs30Days(t *testing.T) {
	t.Parallel()
	if FamilyLifetime != 30*24*time.Hour {
		t.Fatalf("FamilyLifetime = %s, want 720h (ADR-0004 §9)", FamilyLifetime)
	}
}

func TestTruncateUserAgent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "corto queda igual", in: "Mozilla/5.0", want: "Mozilla/5.0"},
		{name: "256 bytes exactos quedan", in: strings.Repeat("a", 256), want: strings.Repeat("a", 256)},
		{name: "257 bytes se cortan a 256", in: strings.Repeat("a", 257), want: strings.Repeat("a", 256)},
		// "ñ" ocupa 2 bytes: el byte 256 cae al inicio de un carácter.
		{name: "multibyte en el límite", in: strings.Repeat("ñ", 200), want: strings.Repeat("ñ", 128)},
		// El byte 256 cae en medio de la "ñ" que empieza en el 255: el corte retrocede.
		{name: "corte que partiría una ñ", in: strings.Repeat("a", 255) + "ñ", want: strings.Repeat("a", 255)},
		// El emoji ocupa los bytes 254 a 257: el corte retrocede hasta su inicio.
		{name: "corte que partiría un emoji", in: strings.Repeat("a", 254) + "😀", want: strings.Repeat("a", 254)},
		// Bytes que no son UTF-8: cada tramo inválido pasa a un U+FFFD, así PostgreSQL acepta el text.
		{name: "tramo largo de bytes inválidos", in: strings.Repeat("\x80", 300), want: "�"},
		{name: "byte inválido en un user agent corto", in: "Mozilla\xff/5.0", want: "Mozilla�/5.0"},
		// PostgreSQL rechaza NUL en text: se quita antes de cortar, así no gasta bytes del tope.
		{name: "NUL en medio se quita", in: "Mozilla\x00/5.0", want: "Mozilla/5.0"},
		{name: "solo NUL queda vacío", in: "\x00\x00", want: ""},
		{name: "el NUL no gasta bytes del tope", in: strings.Repeat("a", 255) + "\x00b", want: strings.Repeat("a", 255) + "b"},
		{name: "NUL junto a un byte inválido", in: "\x00\xff", want: "�"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := TruncateUserAgent(tt.in)
			if got != tt.want {
				t.Fatalf("TruncateUserAgent() = %q, want %q", got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Fatal("el corte dejó UTF-8 inválido")
			}
		})
	}
}
