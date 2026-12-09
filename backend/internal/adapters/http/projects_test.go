package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// El id sale de la ruta y el user_id del token; la respuesta no se guarda en caché.
func TestProjectDetailPassesIDAndOwner(t *testing.T) {
	t.Parallel()
	fake := &fakeKanban{}
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake)
	rec := do(h, http.MethodGet, "/api/v1/projects/"+kanbanProjectID, "", "", nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusOK || fake.gotProjectID != kanbanProjectID || fake.gotUser != "user-1" {
		t.Fatalf("status = %d, id = %q, user = %q; want 200, %q y user-1 (%s)", rec.Code, fake.gotProjectID, fake.gotUser, kanbanProjectID, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
}

// Un proyecto ajeno o inexistente responde 404 project-not-found como application/problem+json (RN-19). Un id que no es uuid sigue el mismo camino: no es un 422 del handler.
func TestProjectDetailNotFoundIsProblem(t *testing.T) {
	t.Parallel()
	for _, id := range []string{kanbanProjectID, "abc"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{err: inbox.ErrProjectNotFound}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake)
			rec := do(h, http.MethodGet, "/api/v1/projects/"+id, "", "", nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Fatalf("Content-Type = %q, want application/problem+json", ct)
			}
			if got := problemCode(t, rec); got != "project-not-found" {
				t.Fatalf("code = %q, want project-not-found", got)
			}
			var p struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Type != "https://kaicho.jocasforge.com.ar/problems/project-not-found" {
				t.Fatalf("type = %q (err %v), want la URL de project-not-found", p.Type, err)
			}
		})
	}
}
