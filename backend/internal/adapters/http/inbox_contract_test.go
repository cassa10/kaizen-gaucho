package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

// inboxContract es una petición del Inbox. La respuesta siempre se valida contra el spec; la petición, salvo que sea inválida a propósito.
type inboxContract struct {
	name       string
	method     string
	path       string
	ctype      string
	body       string
	fake       *fakeInbox
	invalidReq bool
	wantStatus int
	wantProb   string
}

func TestContractInbox(t *testing.T) {
	t.Parallel()
	_, router := loadSpec(t)
	ctx := context.Background()

	item := inbox.Item{ID: itemID, UserID: "user-1", Title: "Pagar la luz", Status: inbox.StatusPending, CreatedAt: testNow}
	processed := func(o inbox.Outcome) inbox.Item {
		p := item
		p.Status = inbox.StatusProcessed
		p.Outcome = o
		p.ProcessedAt = &testProcessedAt
		return p
	}
	const itemPath = "/api/v1/inbox-items/" + itemID + "/process"
	// El spec limita el título a 200 caracteres: 201 no pasa la validación, y el servidor también responde 422 (RN-01).
	longTitle := `{"title":"` + strings.Repeat("a", 201) + `"}`

	tests := []inboxContract{
		{name: "listar 200", method: http.MethodGet, path: "/api/v1/inbox-items", fake: &fakeInbox{items: []inbox.Item{item}}, wantStatus: 200},
		{name: "contar 200", method: http.MethodGet, path: "/api/v1/inbox-items/count", fake: &fakeInbox{items: []inbox.Item{item}}, wantStatus: 200},
		{name: "contar 200 en cero", method: http.MethodGet, path: "/api/v1/inbox-items/count", fake: &fakeInbox{}, wantStatus: 200},
		{name: "contar 500", method: http.MethodGet, path: "/api/v1/inbox-items/count", fake: &fakeInbox{err: errBoom}, wantProb: "internal-error", wantStatus: 500},
		{name: "capturar 201", method: http.MethodPost, path: "/api/v1/inbox-items", ctype: validJSON, body: `{"title":"Pagar la luz"}`, fake: &fakeInbox{item: item}, wantStatus: 201},
		// El spec exige minLength 1: el vacío no cumple. El servidor lo rechaza igual.
		{name: "capturar 422 título vacío", method: http.MethodPost, path: "/api/v1/inbox-items", ctype: validJSON, body: `{"title":""}`, fake: &fakeInbox{err: inbox.ErrInvalidTitle}, invalidReq: true, wantStatus: 422},
		// Los espacios cumplen el spec; el recorte y la regla de 1 a 200 los hace el servidor.
		{name: "capturar 422 título en blanco", method: http.MethodPost, path: "/api/v1/inbox-items", ctype: validJSON, body: `{"title":"   "}`, fake: &fakeInbox{err: inbox.ErrInvalidTitle}, wantStatus: 422},
		{name: "capturar 422 título de 201 caracteres", method: http.MethodPost, path: "/api/v1/inbox-items", ctype: validJSON, body: longTitle, fake: &fakeInbox{err: inbox.ErrInvalidTitle}, invalidReq: true, wantStatus: 422},
		// El spec cuenta el texto crudo: 201 con espacios no pasa y 200 con espacios sí.
		{name: "capturar 422 título de 201 caracteres con espacios", method: http.MethodPost, path: "/api/v1/inbox-items", ctype: validJSON, body: `{"title":" ` + strings.Repeat("a", 199) + ` "}`, fake: &fakeInbox{err: inbox.ErrInvalidTitle}, invalidReq: true, wantStatus: 422},
		{name: "capturar 201 título de 200 caracteres con espacios", method: http.MethodPost, path: "/api/v1/inbox-items", ctype: validJSON, body: `{"title":" ` + strings.Repeat("a", 198) + ` "}`, fake: &fakeInbox{item: item}, wantStatus: 201},
		{name: "capturar 400 content-type", method: http.MethodPost, path: "/api/v1/inbox-items", ctype: "text/plain", body: `{"title":"x"}`, fake: &fakeInbox{}, invalidReq: true, wantStatus: 400},
		{name: "procesar 200 hecho ahora", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"done_now"}`, fake: &fakeInbox{item: processed(inbox.OutcomeDoneNow)}, wantStatus: 200},
		{name: "procesar 200 proyecto", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"project","segment_id":"` + kanbanSegmentID + `","project_status":"active"}`, fake: &fakeInbox{item: processed(inbox.OutcomeProject)}, wantStatus: 200},
		{name: "procesar 200 recordatorio con offset", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"reminder","segment_id":"` + kanbanSegmentID + `","context_id":"` + contextID + `","reminder_at":"2026-12-15T10:30:00-03:00"}`, fake: &fakeInbox{item: processed(inbox.OutcomeReminder)}, wantStatus: 200},
		{name: "procesar 200 recordatorio con horas de aviso", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"reminder","segment_id":"` + kanbanSegmentID + `","context_id":"` + contextID + `","reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":48}`, fake: &fakeInbox{item: processed(inbox.OutcomeReminder)}, wantStatus: 200},
		{name: "procesar 422 horas de aviso con destino que no es recordatorio", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"done_now","warn_before_hours":24}`, fake: &fakeInbox{err: inbox.ErrWarnBeforeHoursNotAllowed}, wantProb: "validation-error", wantStatus: 422},
		// 721 supera el máximo del spec (720); el servidor también lo rechaza.
		{name: "procesar 422 horas de aviso fuera de rango", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"reminder","segment_id":"` + kanbanSegmentID + `","context_id":"` + contextID + `","reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":721}`, fake: &fakeInbox{err: inbox.ErrInvalidWarnBeforeHours}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "procesar 404", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"done_now"}`, fake: &fakeInbox{err: inbox.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "procesar 409", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"done_now"}`, fake: &fakeInbox{err: inbox.ErrAlreadyProcessed}, wantStatus: 409},
		{name: "procesar 422 por campo", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"next_action"}`, fake: &fakeInbox{err: inbox.ErrContextRequired}, wantStatus: 422},
		{name: "procesar 422 estado de proyecto faltante", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"project"}`, fake: &fakeInbox{err: inbox.ErrProjectStatusRequired}, wantStatus: 422},
		// RN-19: un contexto ajeno responde 404, igual que el inexistente.
		{name: "procesar 404 contexto ajeno o inexistente", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"next_action","context_id":"0190a5d4-0000-7000-8000-0000000000ff"}`, fake: &fakeInbox{err: inbox.ErrContextNotFound}, wantProb: "context-not-found", wantStatus: 404},
		{name: "procesar 404 segmento ajeno o inexistente", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"project","segment_id":"` + kanbanSegmentID + `","project_status":"active"}`, fake: &fakeInbox{err: inbox.ErrSegmentNotFound}, wantProb: "segment-not-found", wantStatus: 404},
		{name: "procesar 422 segmento faltante", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"project","project_status":"active"}`, fake: &fakeInbox{err: inbox.ErrSegmentRequired}, wantStatus: 422},
		{name: "procesar 422 segmento no admitido", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"done_now","segment_id":"` + kanbanSegmentID + `"}`, fake: &fakeInbox{err: inbox.ErrSegmentNotAllowed}, wantStatus: 422},
		{name: "procesar 422 resource no es un destino", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"resource"}`, fake: &fakeInbox{err: inbox.ErrInvalidOutcome}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "procesar 200 lectura con enlace", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"reading","url":"https://example.com"}`, fake: &fakeInbox{item: processed(inbox.OutcomeReading)}, wantStatus: 200},
		{name: "procesar 200 nota sin enlace", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"note"}`, fake: &fakeInbox{item: processed(inbox.OutcomeNote)}, wantStatus: 200},
		{name: "procesar 422 enlace inválido", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"reading","url":"nada"}`, fake: &fakeInbox{err: reading.ErrURL}, wantProb: "validation-error", wantStatus: 422},
		{name: "procesar 422 enlace con otro destino", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"done_now","url":"https://example.com"}`, fake: &fakeInbox{err: inbox.ErrURLNotAllowed}, wantProb: "validation-error", wantStatus: 422},
		// RN-37: Delegar lleva persona (200 caracteres como máximo) y fecha de seguimiento en AAAA-MM-DD.
		{name: "procesar 200 acción siguiente en Delegar", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"next_action","segment_id":"` + kanbanSegmentID + `","context_id":"` + contextID + `","delegated_to":"Ana","follow_up_date":"2026-12-20"}`, fake: &fakeInbox{item: processed(inbox.OutcomeNextAction)}, wantStatus: 200},
		{name: "procesar 422 persona de 201 caracteres", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"next_action","segment_id":"` + kanbanSegmentID + `","context_id":"` + contextID + `","delegated_to":"` + strings.Repeat("a", 201) + `","follow_up_date":"2026-12-20"}`, fake: &fakeInbox{err: inbox.ErrInvalidDelegatedTo}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "procesar 422 fecha de seguimiento con otro formato", method: http.MethodPost, path: itemPath, ctype: validJSON, body: `{"outcome":"next_action","segment_id":"` + kanbanSegmentID + `","context_id":"` + contextID + `","delegated_to":"Ana","follow_up_date":"20/12/2026"}`, fake: &fakeInbox{err: inbox.ErrInvalidFollowUpDate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "contextos 200", method: http.MethodGet, path: "/api/v1/contexts", fake: &fakeInbox{contexts: []inbox.Context{{ID: contextID, Code: "rock", Name: "Roca", Color: inbox.ColorRed, IsSystem: true}}}, wantStatus: 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(testDeps(RouterDeps{Inbox: tt.fake}))
			rec := do(h, tt.method, tt.path, tt.ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}

			if tt.wantProb != "" {
				if got := problemCode(t, rec); got != tt.wantProb {
					t.Fatalf("code = %q, want %q", got, tt.wantProb)
				}
			}

			// La misma petición, armada de nuevo: el body del request se consume al validar.
			reqIn := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			if tt.ctype != "" {
				reqIn.Header.Set("Content-Type", tt.ctype)
			}
			reqIn.Header.Set("Authorization", bearerGood)
			route, pathParams, err := router.FindRoute(reqIn)
			if err != nil {
				t.Fatalf("FindRoute: %v", err)
			}
			reqVal := &openapi3filter.RequestValidationInput{
				Request:    reqIn,
				PathParams: pathParams,
				Route:      route,
				Options:    &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
			}
			reqErr := openapi3filter.ValidateRequest(ctx, reqVal)
			switch {
			case !tt.invalidReq && reqErr != nil:
				t.Fatalf("petición no cumple el spec: %v", reqErr)
			case tt.invalidReq && reqErr == nil:
				t.Fatalf("petición marcada como inválida pasa el spec")
			}

			respIn := &openapi3filter.ResponseValidationInput{
				RequestValidationInput: reqVal,
				Status:                 rec.Code,
				Header:                 rec.Header(),
			}
			respIn.SetBodyBytes(rec.Body.Bytes())
			if err := openapi3filter.ValidateResponse(ctx, respIn); err != nil {
				t.Fatalf("respuesta no cumple el spec: %v (headers %v)", err, rec.Header())
			}
		})
	}
}
