// Package log arma el logger JSON de slog con allowlist de campos.
package log

import (
	"io"
	"log/slog"
)

// Campos permitidos. Cualquier otro atributo se descarta, para no loguear PII ni secretos por accidente.
var allowed = map[string]bool{
	slog.TimeKey:    true,
	slog.LevelKey:   true,
	slog.MessageKey: true,
	"request_id":    true,
	"user_id":       true,
}

func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) > 0 || !allowed[a.Key] {
				return slog.Attr{} // clave vacía: slog elide el atributo
			}
			return a
		},
	}))
}
