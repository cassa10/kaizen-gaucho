package http

import (
	"context"
	"net/http"
	"testing"
)

type replayStore struct{}

// Simula un alta ya confirmada. Ningún handler debe volver a ejecutarse.
func (replayStore) CreateOnce(_ context.Context, userID, key string, _ []byte, _ func(context.Context) []byte) ([]byte, bool, error) {
	if userID != "user-1" || key != itemID {
		return nil, false, errBoom
	}
	return []byte(`{"id":"original"}`), false, nil
}

func TestCreationRoutes(t *testing.T) {
	h := NewRouter(testDeps(RouterDeps{Creations: replayStore{}}))
	for _, path := range []string{"inbox-items", "contexts", "segments", "projects", "next-actions", "areas", "areas/" + itemID + "/scores", "goals", "resources", "readings", "notes"} {
		headers := map[string]string{"Authorization": bearerGood, "Idempotency-Key": itemID}
		rec := do(h, http.MethodPost, "/api/v1/"+path, validJSON, "{}", nil, headers)
		if rec.Code != 201 || rec.Body.String() != `{"id":"original"}` || rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	for _, key := range []string{"", "no-es-uuid"} {
		rec := do(h, http.MethodPost, "/api/v1/inbox-items", validJSON, "{}", nil, map[string]string{"Authorization": bearerGood, "Idempotency-Key": key})
		if rec.Code != 400 || problemCode(t, rec) != "invalid-idempotency-key" {
			t.Errorf("clave %q: %d %s", key, rec.Code, rec.Body)
		}
	}
}
