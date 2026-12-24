package http

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

// El id sale de la ruta y el user_id del token; la respuesta no se guarda en caché.
func TestProjectDetailPassesIDAndOwner(t *testing.T) {
	t.Parallel()
	fake := &fakeKanban{}
	h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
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
			h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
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

// El id sale de la ruta, el user_id del token, el destino y la confirmación llegan al caso de uso (RN-19, RN-31).
// La confirmación llega también con un destino que no cierra: la regla de cierre la aplica el adaptador.
func TestUpdateProjectPassesCommand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		body          string
		wantTarget    inbox.ProjectStatus
		wantCloseOpen bool
	}{
		{name: "cierre confirmado", body: `{"status":"completed","close_open_actions":true}`, wantTarget: inbox.ProjectCompleted, wantCloseOpen: true},
		{name: "cierre sin confirmación", body: `{"status":"completed"}`, wantTarget: inbox.ProjectCompleted, wantCloseOpen: false},
		{name: "destino que no cierra con confirmación", body: `{"status":"active","close_open_actions":true}`, wantTarget: inbox.ProjectActive, wantCloseOpen: true},
		{name: "pausar", body: `{"status":"paused"}`, wantTarget: inbox.ProjectPaused, wantCloseOpen: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{project: inbox.Project{ID: kanbanProjectID, Status: tt.wantTarget}}
			h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
			rec := do(h, http.MethodPatch, "/api/v1/projects/"+kanbanProjectID, validJSON, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusOK || fake.gotProjectID != kanbanProjectID || fake.gotUser != "user-1" || fake.gotTarget != tt.wantTarget || fake.gotCloseOpen != tt.wantCloseOpen {
				t.Fatalf("status = %d, id = %q, user = %q, destino = %q, closeOpen = %v; want 200 con el pedido (%s)", rec.Code, fake.gotProjectID, fake.gotUser, fake.gotTarget, fake.gotCloseOpen, rec.Body.String())
			}
		})
	}
}

// Un proyecto ajeno o inexistente responde 404 project-not-found también en PATCH (RN-19).
func TestUpdateProjectNotFoundIsProblem(t *testing.T) {
	t.Parallel()
	fake := &fakeKanban{err: inbox.ErrProjectNotFound}
	h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
	rec := do(h, http.MethodPatch, "/api/v1/projects/"+kanbanProjectID, validJSON, `{"status":"archived"}`, nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
	}
	if got := problemCode(t, rec); got != "project-not-found" {
		t.Fatalf("code = %q, want project-not-found", got)
	}
}

// Cerrar con acciones abiertas sin confirmar responde 409 open-actions como application/problem+json, con open_actions = Count (RN-31).
func TestUpdateProjectOpenActionsIsConflict(t *testing.T) {
	t.Parallel()
	fake := &fakeKanban{err: kanban.OpenActionsError{Count: 3}}
	h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
	rec := do(h, http.MethodPatch, "/api/v1/projects/"+kanbanProjectID, validJSON, `{"status":"archived"}`, nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	if got := problemCode(t, rec); got != "open-actions" {
		t.Fatalf("code = %q, want open-actions", got)
	}
	var body struct {
		OpenActions int `json:"open_actions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.OpenActions != 3 {
		t.Fatalf("open_actions = %d (err %v), want 3 (%s)", body.OpenActions, err, rec.Body.String())
	}
}

// Un estado fuera de active, paused, future, completed y archived, vacío o ausente es 422 y no llega al caso de uso.
func TestUpdateProjectInvalidStatusIs422(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, body string }{
		{name: "fuera del enum", body: `{"status":"otro"}`},
		{name: "vacío", body: `{"status":""}`},
		{name: "ausente", body: `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{}
			h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
			rec := do(h, http.MethodPatch, "/api/v1/projects/"+kanbanProjectID, validJSON, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusUnprocessableEntity || fake.calls != 0 {
				t.Fatalf("status = %d, llamadas = %d; want 422 sin llamar al caso de uso (%s)", rec.Code, fake.calls, rec.Body.String())
			}
			if got := problemCode(t, rec); got != "validation-error" {
				t.Fatalf("code = %q, want validation-error", got)
			}
		})
	}
}

// Las notas llegan al caso de uso con los uuid canónicos; uno que no es uuid llega vacío y lo rechaza el dominio (RN-72).
func TestUpdateProjectPassesNotes(t *testing.T) {
	t.Parallel()
	fake := &fakeKanban{project: inbox.Project{ID: kanbanProjectID, Status: inbox.ProjectCompleted}}
	h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
	body := `{"status":"completed","notes":[{"id":"` + strings.ToUpper(readingID) + `","place":{"type":"area","id":"urn:uuid:` + readingID + `"}},{"id":"mala","place":{"type":"resource","id":"mala"}},{"id":"` + readingID + `","place":{"type":"archive","id":null}}]}`
	rec := do(h, http.MethodPatch, "/api/v1/projects/"+kanbanProjectID, validJSON, body, nil, map[string]string{"Authorization": bearerGood})
	id, empty := readingID, ""
	want := []reading.NoteMove{
		{ID: readingID, Place: reading.Place{Type: reading.PlaceArea, ID: &id}},
		{ID: "", Place: reading.Place{Type: reading.PlaceResource, ID: &empty}},
		{ID: readingID, Place: reading.Place{Type: reading.PlaceArchive}},
	}
	if rec.Code != http.StatusOK || !reflect.DeepEqual(fake.gotMoves, want) {
		t.Fatalf("status = %d, notas = %+v (%s)", rec.Code, fake.gotMoves, rec.Body.String())
	}
}

func TestUpdateProjectInvalidNotesIs422(t *testing.T) {
	t.Parallel()
	fake := &fakeKanban{err: reading.ErrNoteMoves}
	h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
	rec := do(h, http.MethodPatch, "/api/v1/projects/"+kanbanProjectID, validJSON, `{"status":"completed"}`, nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"field":"notes"`) || problemCode(t, rec) != "validation-error" {
		t.Fatalf("status = %d, want 422 en notes (%s)", rec.Code, rec.Body.String())
	}
}
