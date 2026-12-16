package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	appinbox "github.com/cassa10/kaizen-gaucho/backend/internal/app/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

const (
	itemID     = "0190a5d4-0000-7000-8000-000000000001"
	contextID  = "0190a5d4-0000-7000-8000-000000000002"
	bearerGood = "Bearer bueno" // user-1
	bearerAlt  = "Bearer otro"  // user-2
)

var (
	testProcessedAt = testNow.Add(time.Minute)
	errBoom         = errors.New("boom")
)

// fakeInbox graba lo que recibe y devuelve lo configurado.
type fakeInbox struct {
	err      error
	items    []inbox.Item
	item     inbox.Item
	contexts []inbox.Context

	calls    int
	gotUser  string
	gotID    string
	gotTitle string
	gotCmd   inbound.ProcessCommand
}

func (f *fakeInbox) List(_ context.Context, userID string) ([]inbox.Item, error) {
	f.calls++
	f.gotUser = userID
	return f.items, f.err
}

func (f *fakeInbox) Capture(_ context.Context, userID, title string) (inbox.Item, error) {
	f.calls++
	f.gotUser, f.gotTitle = userID, title
	return f.item, f.err
}

func (f *fakeInbox) Process(_ context.Context, userID, id string, cmd inbound.ProcessCommand) (inbox.Item, error) {
	f.calls++
	f.gotUser, f.gotID, f.gotCmd = userID, id, cmd
	return f.item, f.err
}

func (f *fakeInbox) Contexts(_ context.Context, userID string) ([]inbox.Context, error) {
	f.calls++
	f.gotUser = userID
	return f.contexts, f.err
}

// inboxRoutes son las rutas del Inbox con un cuerpo válido: la prueba de auth las recorre todas.
var inboxRoutes = []struct{ method, path, body string }{
	{http.MethodGet, "/api/v1/inbox-items", ""},
	{http.MethodPost, "/api/v1/inbox-items", `{"title":"Algo"}`},
	{http.MethodPost, "/api/v1/inbox-items/" + itemID + "/process", `{"outcome":"done_now"}`},
	{http.MethodGet, "/api/v1/contexts", ""},
}

// Toda ruta del Inbox exige JWT: sin token o con token inválido no llega al caso de uso.
func TestInboxRequiresAuth(t *testing.T) {
	t.Parallel()
	for _, rt := range inboxRoutes {
		for _, hdr := range []map[string]string{nil, {"Authorization": "Bearer firma-mala"}} {
			fake := &fakeInbox{}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
			rec := do(h, rt.method, rt.path, validJSON, rt.body, nil, hdr)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s sin token válido: status = %d, want 401", rt.method, rt.path, rec.Code)
			}
			if rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("%s %s: falta WWW-Authenticate", rt.method, rt.path)
			}
			if fake.calls != 0 {
				t.Fatalf("%s %s llegó al caso de uso sin auth", rt.method, rt.path)
			}
		}
	}
}

// El user_id sale del token, nunca del cuerpo ni de la URL.
func TestInboxUsesTokenOwner(t *testing.T) {
	t.Parallel()
	fake := &fakeInbox{}
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	rec := do(h, http.MethodGet, "/api/v1/inbox-items?user_id=user-1", "", "", nil, map[string]string{"Authorization": bearerAlt})
	if rec.Code != http.StatusOK || fake.gotUser != "user-2" {
		t.Fatalf("status = %d, user = %q; want 200 y user-2 (el del token)", rec.Code, fake.gotUser)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
}

func TestInboxSuccessBodies(t *testing.T) {
	t.Parallel()
	pending := inbox.Item{ID: itemID, UserID: "user-1", Title: "Pagar la luz", Status: inbox.StatusPending, CreatedAt: testNow}
	processed := pending
	processed.Status = inbox.StatusProcessed
	processed.Outcome = inbox.OutcomeNextAction
	processed.ProcessedAt = &testProcessedAt

	t.Run("listar devuelve items y count", func(t *testing.T) {
		t.Parallel()
		fake := &fakeInbox{items: []inbox.Item{pending}}
		rec := do(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodGet, "/api/v1/inbox-items", "", "", nil, map[string]string{"Authorization": bearerGood})
		var body inboxListBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("status = %d, err = %v (%s)", rec.Code, err, rec.Body.String())
		}
		if body.Count != 1 || len(body.Items) != 1 || body.Items[0].ID != itemID || body.Items[0].Title != "Pagar la luz" {
			t.Fatalf("body = %+v", body)
		}
	})

	t.Run("listar vacío devuelve array, no null", func(t *testing.T) {
		t.Parallel()
		rec := do(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodGet, "/api/v1/inbox-items", "", "", nil, map[string]string{"Authorization": bearerGood})
		if got := rec.Body.String(); got != `{"items":[],"count":0}`+"\n" {
			t.Fatalf("body = %q", got)
		}
	})

	t.Run("capturar responde 201 con el ítem", func(t *testing.T) {
		t.Parallel()
		fake := &fakeInbox{item: pending}
		rec := do(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodPost, "/api/v1/inbox-items", validJSON, `{"title":"  Pagar la luz  "}`, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		if fake.gotTitle != "  Pagar la luz  " {
			t.Fatalf("título al caso de uso = %q", fake.gotTitle)
		}
		var body inboxItemBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.ID != itemID || !body.CreatedAt.Equal(testNow) {
			t.Fatalf("body = %+v, err = %v", body, err)
		}
	})

	t.Run("procesar mapea los campos snake_case y responde processed_at", func(t *testing.T) {
		t.Parallel()
		fake := &fakeInbox{item: processed}
		rec := do(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodPost, "/api/v1/inbox-items/"+itemID+"/process", validJSON,
			`{"outcome":"reminder","segment_id":"`+kanbanSegmentID+`","context_id":"`+contextID+`","project_status":"active","reminder_at":"2026-12-15T10:30:00-03:00"}`, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		want := inbound.ProcessCommand{Outcome: "reminder", SegmentID: kanbanSegmentID, ContextID: contextID, ProjectStatus: "active", ReminderAt: "2026-12-15T10:30:00-03:00"}
		if fake.gotID != itemID || fake.gotCmd != want {
			t.Fatalf("id = %q, cmd = %+v; want %q y %+v", fake.gotID, fake.gotCmd, itemID, want)
		}
		var body processedItemBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("body: %v", err)
		}
		if body.ID != itemID || body.Outcome != "next_action" || !body.ProcessedAt.Equal(testProcessedAt) {
			t.Fatalf("body = %+v", body)
		}
	})

	// RN-37: los campos de Delegar llegan como punteros al caso de uso, sin recortar: el dominio recorta la persona.
	t.Run("procesar pasa los campos de Delegar como punteros", func(t *testing.T) {
		t.Parallel()
		fake := &fakeInbox{item: processed}
		rec := do(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodPost, "/api/v1/inbox-items/"+itemID+"/process", validJSON,
			`{"outcome":"next_action","segment_id":"`+kanbanSegmentID+`","context_id":"`+contextID+`","delegated_to":"  Ana  ","follow_up_date":"2026-12-20"}`, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		to, fu := "  Ana  ", "2026-12-20"
		if fake.gotCmd.DelegatedTo == nil || *fake.gotCmd.DelegatedTo != to || fake.gotCmd.FollowUpDate == nil || *fake.gotCmd.FollowUpDate != fu {
			t.Fatalf("cmd = %+v; want delegated_to %q y follow_up_date %q", fake.gotCmd, to, fu)
		}
	})

	// warn_before_hours llega como puntero: ausente es nil y 0 es un 0 explícito, que el dominio distingue del defecto.
	t.Run("procesar pasa las horas de aviso como puntero", func(t *testing.T) {
		t.Parallel()
		h48, h0 := 48, 0
		const base = `{"outcome":"reminder","segment_id":"` + kanbanSegmentID + `","context_id":"` + contextID + `","reminder_at":"2026-12-15T10:30:00-03:00"`
		for _, tt := range []struct {
			name, body string
			want       *int
		}{
			{name: "ausente", body: base + `}`, want: nil},
			{name: "48", body: base + `,"warn_before_hours":48}`, want: &h48},
			{name: "0 explícito", body: base + `,"warn_before_hours":0}`, want: &h0},
		} {
			fake := &fakeInbox{item: processed}
			rec := do(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodPost, "/api/v1/inbox-items/"+itemID+"/process", validJSON, tt.body, nil, map[string]string{"Authorization": bearerGood})
			got := fake.gotCmd.WarnBeforeHours
			if rec.Code != http.StatusOK || (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Fatalf("%s: status = %d, horas = %v; want 200 y %v (%s)", tt.name, rec.Code, got, tt.want, rec.Body.String())
			}
		}
	})

	t.Run("contextos van en items", func(t *testing.T) {
		t.Parallel()
		fake := &fakeInbox{contexts: []inbox.Context{{ID: contextID, Code: "rock", Name: "Roca", Color: inbox.ColorRed, IsSystem: true}}}
		rec := do(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodGet, "/api/v1/contexts", "", "", nil, map[string]string{"Authorization": bearerGood})
		if got, want := rec.Body.String(), `{"items":[{"id":"`+contextID+`","code":"rock","name":"Roca","color":"red","is_system":true}]}`+"\n"; got != want || rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %q", rec.Code, got)
		}
	})
}

// Cada error de dominio tiene su respuesta RFC 9457. Los de validación dicen qué campo falló.
func TestInboxErrorMapping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		err       error
		wantCode  int
		wantProb  string
		wantField string
		wantType  string
	}{
		{name: "ítem inexistente o ajeno", err: inbox.ErrNotFound, wantCode: http.StatusNotFound, wantProb: "not-found", wantType: "https://kaicho.jocasforge.com.ar/problems/not-found"},
		{name: "ítem ya procesado", err: inbox.ErrAlreadyProcessed, wantCode: http.StatusConflict, wantProb: "already-processed"},
		{name: "título inválido", err: inbox.ErrInvalidTitle, wantCode: 422, wantProb: "validation-error", wantField: "title"},
		{name: "outcome inválido", err: inbox.ErrInvalidOutcome, wantCode: 422, wantProb: "validation-error", wantField: "outcome"},
		{name: "outcome de V1 (RN-01.a)", err: inbox.ErrOutcomeNotInMVP, wantCode: 422, wantProb: "validation-error", wantField: "outcome"},
		{name: "falta segmento", err: inbox.ErrSegmentRequired, wantCode: 422, wantProb: "validation-error", wantField: "segment_id"},
		{name: "segmento no admitido", err: inbox.ErrSegmentNotAllowed, wantCode: 422, wantProb: "validation-error", wantField: "segment_id"},
		{name: "segmento inexistente o ajeno", err: inbox.ErrSegmentNotFound, wantCode: http.StatusNotFound, wantProb: "segment-not-found", wantType: "https://kaicho.jocasforge.com.ar/problems/segment-not-found"},
		{name: "falta contexto", err: inbox.ErrContextRequired, wantCode: 422, wantProb: "validation-error", wantField: "context_id"},
		{name: "contexto no admitido", err: inbox.ErrContextNotAllowed, wantCode: 422, wantProb: "validation-error", wantField: "context_id"},
		{name: "contexto inexistente o ajeno", err: inbox.ErrContextNotFound, wantCode: http.StatusNotFound, wantProb: "context-not-found", wantType: "https://kaicho.jocasforge.com.ar/problems/context-not-found"},
		{name: "falta estado de proyecto", err: inbox.ErrProjectStatusRequired, wantCode: 422, wantProb: "validation-error", wantField: "project_status"},
		{name: "estado de proyecto no admitido", err: inbox.ErrProjectStatusNotAllowed, wantCode: 422, wantProb: "validation-error", wantField: "project_status"},
		{name: "estado de proyecto inválido", err: inbox.ErrInvalidProjectStatus, wantCode: 422, wantProb: "validation-error", wantField: "project_status"},
		{name: "falta recordatorio", err: inbox.ErrReminderRequired, wantCode: 422, wantProb: "validation-error", wantField: "reminder_at"},
		{name: "recordatorio no admitido", err: inbox.ErrReminderNotAllowed, wantCode: 422, wantProb: "validation-error", wantField: "reminder_at"},
		{name: "recordatorio inválido", err: inbox.ErrInvalidReminder, wantCode: 422, wantProb: "validation-error", wantField: "reminder_at"},
		{name: "horas de aviso no admitidas", err: inbox.ErrWarnBeforeHoursNotAllowed, wantCode: 422, wantProb: "validation-error", wantField: "warn_before_hours"},
		{name: "horas de aviso inválidas", err: inbox.ErrInvalidWarnBeforeHours, wantCode: 422, wantProb: "validation-error", wantField: "warn_before_hours"},
		{name: "falta persona de Delegar", err: inbox.ErrDelegatedToRequired, wantCode: 422, wantProb: "validation-error", wantField: "delegated_to"},
		{name: "falta fecha de seguimiento de Delegar", err: inbox.ErrFollowUpDateRequired, wantCode: 422, wantProb: "validation-error", wantField: "follow_up_date"},
		{name: "persona o fecha fuera de Delegar", err: inbox.ErrDelegationNotAllowed, wantCode: 422, wantProb: "validation-error", wantField: "delegated_to"},
		{name: "recordatorio en Delegar", err: inbox.ErrReminderNotDelegable, wantCode: 422, wantProb: "validation-error", wantField: "delegated_to"},
		{name: "persona delegada inválida", err: inbox.ErrInvalidDelegatedTo, wantCode: 422, wantProb: "validation-error", wantField: "delegated_to"},
		{name: "fecha de seguimiento inválida", err: inbox.ErrInvalidFollowUpDate, wantCode: 422, wantProb: "validation-error", wantField: "follow_up_date"},
		{name: "error interno", err: errBoom, wantCode: http.StatusInternalServerError, wantProb: "internal-error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeInbox{err: tt.err}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
			rec := do(h, http.MethodPost, "/api/v1/inbox-items/"+itemID+"/process", validJSON, `{"outcome":"done_now"}`, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantCode, rec.Body.String())
			}
			if got := problemCode(t, rec); got != tt.wantProb {
				t.Fatalf("code = %q, want %q", got, tt.wantProb)
			}
			var body validationProblem
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body: %v", err)
			}
			if tt.wantType != "" && body.Type != tt.wantType {
				t.Fatalf("type = %q, want %q", body.Type, tt.wantType)
			}
			if tt.wantField == "" {
				if len(body.Errors) != 0 {
					t.Fatalf("errors = %+v, want ninguno", body.Errors)
				}
				return
			}
			if len(body.Errors) != 1 || body.Errors[0].Field != tt.wantField || body.Errors[0].Message == "" {
				t.Fatalf("errors = %+v, want un campo %q", body.Errors, tt.wantField)
			}
		})
	}
}

// Un título en blanco, vacío o con NUL lo rechaza el dominio (RN-01) y llega a HTTP como 422 en el campo title. Corre el servicio real: el título se rechaza antes de tocar el repo.
func TestInboxRejectsBlankTitle(t *testing.T) {
	t.Parallel()
	svc := appinbox.NewService(noRepo{}, ids.Generator{}, clock.System{})
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), svc, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	for _, raw := range []string{"", "   ", "\t\n", "Pagar\x00luz"} {
		body, err := json.Marshal(captureRequest{Title: raw})
		if err != nil {
			t.Fatalf("json: %v", err)
		}
		rec := do(h, http.MethodPost, "/api/v1/inbox-items", validJSON, string(body), nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("título %q: status = %d, want 422 (%s)", raw, rec.Code, rec.Body.String())
		}
		var problem validationProblem
		if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil || len(problem.Errors) != 1 || problem.Errors[0].Field != "title" {
			t.Fatalf("título %q: errors = %+v, err = %v", raw, problem.Errors, err)
		}
	}
}

// noRepo no tiene implementación: si el caso de uso lo llamara en un título inválido, el test explota.
type noRepo struct{ outbound.InboxRepository }

// El 500 deja en el log el error y el request_id, pero no el cuerpo del pedido.
func TestInboxInternalErrorIsLogged(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	h := NewRouter(logger, fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{err: errBoom}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	rec := do(h, http.MethodPost, "/api/v1/inbox-items", validJSON, `{"title":"Pagar la luz"}`, nil, map[string]string{"Authorization": bearerGood, headerRequestID: "req-9"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	logs := buf.String()
	if !strings.Contains(logs, `"msg":"inbox request failed"`) || !strings.Contains(logs, `"request_id":"req-9"`) || !strings.Contains(logs, `"err":"boom"`) {
		t.Fatalf("log sin error o request_id: %s", logs)
	}
	if strings.Contains(logs, "Pagar la luz") {
		t.Fatalf("log con el cuerpo del pedido: %s", logs)
	}
}

func TestInboxRequestErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		ctype string
		body  string
	}{
		{name: "content-type que no es JSON", ctype: "text/plain", body: `{"title":"Algo"}`},
		{name: "cuerpo que no es JSON", ctype: validJSON, body: `{"title":`},
		{name: "sin cuerpo", ctype: validJSON, body: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeInbox{}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
			rec := do(h, http.MethodPost, "/api/v1/inbox-items", tt.ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
			}
			if fake.calls != 0 {
				t.Fatalf("la petición mala llegó al caso de uso")
			}
		})
	}
}

// Los errores que no son de dominio no exponen el detalle: el mensaje es fijo (mismo criterio que /readyz).
func TestInboxInternalErrorHidesDetail(t *testing.T) {
	t.Parallel()
	fake := &fakeInbox{err: errors.New("fallo con clave secreto-de-prueba")}
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), fake, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	rec := do(h, http.MethodGet, "/api/v1/inbox-items", "", "", nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "secreto") {
		t.Fatalf("el problem expone el error crudo: %s", body)
	}
}
