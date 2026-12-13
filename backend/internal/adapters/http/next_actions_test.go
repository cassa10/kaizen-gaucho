package http

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// El alta llega al caso de uso con el usuario del token, el título tal cual y los ids canonizados; la respuesta es la acción con la forma de NextAction.
func TestCreateNextActionReturns201WithOwnerAndIDs(t *testing.T) {
	t.Parallel()
	proj := kanbanProjectID
	action := inbox.NextAction{ID: nextActionID, UserID: "user-1", Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj}
	fake := &fakeKanban{action: action}
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	body := `{"title":"  Llamar al banco  ","context_id":"` + strings.ToUpper(contextID) + `","project_id":"` + kanbanProjectID + `"}`
	rec := do(h, http.MethodPost, "/api/v1/next-actions", validJSON, body, nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	var got nextActionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if want := toNextActionBody(action); !reflect.DeepEqual(got, want) {
		t.Fatalf("acción = %+v, want %+v", got, want)
	}
	if want := (inbound.CreateNextActionCommand{Title: "  Llamar al banco  ", ContextID: contextID, ProjectID: kanbanProjectID}); fake.gotCreate != want || fake.gotUser != "user-1" {
		t.Fatalf("comando = %+v, user = %q; want %+v y user-1", fake.gotCreate, fake.gotUser, want)
	}
}

// Ids malformados o ausentes en el cuerpo responden 422 con el campo que falla, sin llegar al caso de uso.
func TestCreateNextActionRejectsBadIDsIn422(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		body       string
		wantFields []string
	}{
		{name: "context_id no es uuid", body: `{"title":"Llamar","context_id":"abc","project_id":"` + kanbanProjectID + `"}`, wantFields: []string{"context_id"}},
		{name: "project_id ausente", body: `{"title":"Llamar","context_id":"` + contextID + `"}`, wantFields: []string{"project_id"}},
		{name: "ambos ausentes", body: `{"title":"Llamar"}`, wantFields: []string{"context_id", "project_id"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
			rec := do(h, http.MethodPost, "/api/v1/next-actions", validJSON, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusUnprocessableEntity || fake.calls != 0 {
				t.Fatalf("status = %d, llamadas = %d; want 422 sin llamar al caso de uso (%s)", rec.Code, fake.calls, rec.Body.String())
			}
			if got := problemCode(t, rec); got != "validation-error" {
				t.Fatalf("code = %q, want validation-error", got)
			}
			var p struct {
				Errors []fieldError `json:"errors"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatalf("body no decodifica: %v", err)
			}
			var fields []string
			for _, e := range p.Errors {
				fields = append(fields, e.Field)
			}
			if !reflect.DeepEqual(fields, tt.wantFields) {
				t.Fatalf("campos = %v, want %v", fields, tt.wantFields)
			}
		})
	}
}

// Un título que el caso de uso rechaza (vacío tras recortar) responde 422 en title.
func TestCreateNextActionRejectsBlankTitleIn422(t *testing.T) {
	t.Parallel()
	fake := &fakeKanban{err: inbox.ErrInvalidTitle}
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	body := `{"title":"   ","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `"}`
	rec := do(h, http.MethodPost, "/api/v1/next-actions", validJSON, body, nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (%s)", rec.Code, rec.Body.String())
	}
	var p struct {
		Errors []fieldError `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || len(p.Errors) != 1 || p.Errors[0].Field != "title" {
		t.Fatalf("errors = %+v (err %v), want un error en title (%s)", p.Errors, err, rec.Body.String())
	}
}

// Un proyecto o un contexto ajenos o inexistentes responden 404 con su código, como application/problem+json (RN-19).
func TestCreateNextActionNotFoundIsProblem(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		err      error
		wantCode string
	}{
		{name: "proyecto", err: inbox.ErrProjectNotFound, wantCode: "project-not-found"},
		{name: "contexto", err: inbox.ErrContextNotFound, wantCode: "context-not-found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{err: tt.err}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
			body := `{"title":"Llamar al banco","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `"}`
			rec := do(h, http.MethodPost, "/api/v1/next-actions", validJSON, body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Fatalf("Content-Type = %q, want application/problem+json", ct)
			}
			if got := problemCode(t, rec); got != tt.wantCode {
				t.Fatalf("code = %q, want %q", got, tt.wantCode)
			}
		})
	}
}

// Marcar hecha responde 200 con la acción, sin cuerpo en el pedido; el id sale de la ruta y el usuario del token.
func TestCompleteNextActionReturns200(t *testing.T) {
	t.Parallel()
	proj := kanbanProjectID
	action := inbox.NextAction{ID: nextActionID, UserID: "user-1", Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj, Done: true}
	fake := &fakeKanban{action: action}
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	rec := do(h, http.MethodPost, "/api/v1/next-actions/"+nextActionID+"/done", "", "", nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	var got nextActionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if want := toNextActionBody(action); !reflect.DeepEqual(got, want) || !got.Done {
		t.Fatalf("acción = %+v, want %+v hecha", got, want)
	}
	if fake.gotAction != nextActionID || fake.gotUser != "user-1" {
		t.Fatalf("acción = %q, user = %q; want %q y user-1", fake.gotAction, fake.gotUser, nextActionID)
	}
}

// Una acción ajena o inexistente responde 404 next-action-not-found como application/problem+json (RN-19). Un id que no es uuid sigue el mismo camino, como en GET /projects/{id}.
func TestCompleteNextActionNotFoundIsProblem(t *testing.T) {
	t.Parallel()
	for _, id := range []string{nextActionID, "abc"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{err: inbox.ErrNextActionNotFound}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
			rec := do(h, http.MethodPost, "/api/v1/next-actions/"+id+"/done", "", "", nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Fatalf("Content-Type = %q, want application/problem+json", ct)
			}
			if got := problemCode(t, rec); got != "next-action-not-found" {
				t.Fatalf("code = %q, want next-action-not-found", got)
			}
		})
	}
}
