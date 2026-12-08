package http

import (
	"context"
	"net/http"

	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
)

const headerRequestID = "X-Request-ID"

type requestIDKey struct{}

// requestID reutiliza X-Request-ID si es un token sano; si no, genera uno.
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(headerRequestID)
		if !validRequestID(id) {
			id = newRequestID()
		}
		if id != "" {
			w.Header().Set(headerRequestID, id)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// newRequestID devuelve "" solo si falla crypto/rand: la respuesta sale sin ID.
func newRequestID() string {
	id, err := ids.New()
	if err != nil {
		return ""
	}
	return id.String()
}

// validRequestID evita que un header arbitrario llegue a respuestas y logs.
func validRequestID(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if c != '-' && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}
