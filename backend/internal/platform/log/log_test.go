package log

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestNewAllowlist(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		log     func(l *slog.Logger)
		wantKey string
		drop    bool
	}{
		{
			name:    "user_id permitido",
			log:     func(l *slog.Logger) { l.Info("ok", "user_id", "u1") },
			wantKey: "user_id",
		},
		{
			name:    "email descartado",
			log:     func(l *slog.Logger) { l.Info("ok", "email", "a@b.c") },
			wantKey: "email",
			drop:    true,
		},
		{
			name:    "atributo de With descartado",
			log:     func(l *slog.Logger) { l.With("password", "x").Info("ok") },
			wantKey: "password",
			drop:    true,
		},
		{
			name:    "atributo dentro de grupo descartado",
			log:     func(l *slog.Logger) { l.Info("ok", slog.Group("g", "token", "x")) },
			wantKey: "token",
			drop:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			tt.log(New(&buf, slog.LevelInfo))

			var rec map[string]any
			if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
				t.Fatalf("salida no es JSON: %v", err)
			}
			_, present := rec[tt.wantKey]
			if present == tt.drop {
				t.Fatalf("clave %q presente=%v, se esperaba descartada=%v; registro=%s", tt.wantKey, present, tt.drop, buf.String())
			}
		})
	}
}
