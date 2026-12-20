package http

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"net/http"

	"github.com/google/uuid"
)

type Creations interface {
	CreateOnce(ctx context.Context, userID, key string, fingerprint []byte, create func(context.Context) []byte) (response []byte, conflict bool, err error)
}

// Retiene el 201 hasta que la base confirme el alta y su respuesta.
type creationWriter struct {
	bytes.Buffer
	header http.Header
	status int
}

func (w *creationWriter) Header() http.Header    { return w.header }
func (w *creationWriter) WriteHeader(status int) { w.status = status }

func idempotent(store Creations) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			keys := r.Header.Values("Idempotency-Key")
			if len(keys) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			if len(keys) != 1 || len(keys[0]) != 36 || uuid.Validate(keys[0]) != nil {
				writeProblem(w, r, http.StatusBadRequest, "invalid-idempotency-key", "Idempotency-Key debe ser un UUID.")
				return
			}
			if !requireJSON(r) {
				writeProblem(w, r, http.StatusBadRequest, "invalid-content-type", "El Content-Type debe ser application/json.")
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
			if err != nil {
				writeBodyError(w, r, err)
				return
			}
			hash := sha256.New()
			_, _ = io.WriteString(hash, r.URL.RequestURI()+"\n")
			_, _ = hash.Write(body)
			result := &creationWriter{header: w.Header().Clone()}
			response, conflict, err := store.CreateOnce(r.Context(), userIDFrom(r.Context()), keys[0], hash.Sum(nil), func(ctx context.Context) []byte {
				req := r.WithContext(ctx)
				req.Body = io.NopCloser(bytes.NewReader(body))
				next.ServeHTTP(result, req)
				if result.status != http.StatusCreated {
					return nil
				}
				return result.Bytes()
			})
			if err != nil {
				writeProblem(w, r, http.StatusInternalServerError, "internal-error", "No se pudo confirmar el alta.")
				return
			}
			if conflict {
				writeProblem(w, r, http.StatusConflict, "idempotency-conflict", "La clave ya se usó para otro pedido.")
				return
			}
			if response == nil {
				w.Header().Set("Content-Type", result.Header().Get("Content-Type"))
				w.WriteHeader(result.status)
				_, _ = w.Write(result.Bytes())
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(response)
		})
	}
}
