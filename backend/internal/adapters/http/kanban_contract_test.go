package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

const (
	nextActionID    = "0190a5d4-0000-7000-8000-000000000003"
	otherActionID   = "0190a5d4-0000-7000-8000-000000000004"
	kanbanSegmentID = "0190a5d4-0000-7000-8000-000000000005"
	kanbanProjectID = "0190a5d4-0000-7000-8000-000000000006"
)

// fakeKanban graba lo que recibe y devuelve lo configurado.
type fakeKanban struct {
	err     error
	groups  []kanban.Group
	segs    []inbox.Segment
	projs   []inbox.Project
	filter  kanban.Filter
	created inbox.Context

	calls      int
	gotUser    string
	gotFilter  kanban.Filter
	gotAction  string
	gotContext string
	gotIDs     []string
	gotName    string
}

func (f *fakeKanban) Board(_ context.Context, userID string, flt kanban.Filter) ([]kanban.Group, error) {
	f.calls++
	f.gotUser, f.gotFilter = userID, flt
	return f.groups, f.err
}

func (f *fakeKanban) Segments(_ context.Context, userID string) ([]inbox.Segment, error) {
	f.calls++
	f.gotUser = userID
	return f.segs, f.err
}

func (f *fakeKanban) Projects(_ context.Context, userID string) ([]inbox.Project, error) {
	f.calls++
	f.gotUser = userID
	return f.projs, f.err
}

func (f *fakeKanban) Filters(_ context.Context, userID string) (kanban.Filter, error) {
	f.calls++
	f.gotUser = userID
	return f.filter, f.err
}

func (f *fakeKanban) SaveFilters(_ context.Context, userID string, flt kanban.Filter) error {
	f.calls++
	f.gotUser, f.gotFilter = userID, flt
	return f.err
}

func (f *fakeKanban) MoveAction(_ context.Context, userID, actionID, contextID string) error {
	f.calls++
	f.gotUser, f.gotAction, f.gotContext = userID, actionID, contextID
	return f.err
}

func (f *fakeKanban) BatchDone(_ context.Context, userID string, ids []string) error {
	f.calls++
	f.gotUser, f.gotIDs = userID, ids
	return f.err
}

func (f *fakeKanban) CreateContext(_ context.Context, userID, name string) (inbox.Context, error) {
	f.calls++
	f.gotUser, f.gotName = userID, name
	return f.created, f.err
}

// kanbanContract es una petición del Kanban. La respuesta siempre se valida contra el spec; la petición, salvo que sea inválida a propósito.
type kanbanContract struct {
	name       string
	method     string
	path       string
	ctype      string
	body       string
	fake       *fakeKanban
	invalidReq bool
	wantStatus int
	wantProb   string
	check      func(*testing.T, *fakeKanban, string)
}

// checkSegmentsBody compara los segmentos de la respuesta con los del fake: un campo mal mapeado falla.
func checkSegmentsBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got segmentListBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	want := make([]segmentBody, 0, len(f.segs))
	for _, s := range f.segs {
		want = append(want, segmentBody{ID: s.ID, Name: s.Name})
	}
	if !reflect.DeepEqual(got.Segments, want) {
		t.Fatalf("segmentos = %+v, want %+v", got.Segments, want)
	}
}

// checkProjectsBody compara los proyectos de la respuesta con los del fake: un intercambio de id y segment_id falla.
func checkProjectsBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got projectListBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	want := make([]projectBody, 0, len(f.projs))
	for _, p := range f.projs {
		want = append(want, projectBody{ID: p.ID, SegmentID: p.SegmentID, Title: p.Title})
	}
	if !reflect.DeepEqual(got.Projects, want) {
		t.Fatalf("proyectos = %+v, want %+v", got.Projects, want)
	}
}

func TestContractKanban(t *testing.T) {
	t.Parallel()
	_, router := loadSpec(t)
	ctx := context.Background()

	group := kanban.Group{
		Context: inbox.Context{ID: contextID, Code: "rock", Name: "Roca", IsSystem: true},
		Actions: []inbox.NextAction{{ID: nextActionID, Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo"}},
	}
	seg, proj := kanbanSegmentID, kanbanProjectID
	withProject := kanban.Group{
		Context: group.Context,
		Actions: []inbox.NextAction{{ID: nextActionID, Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj}},
	}
	const (
		actionPath = "/api/v1/next-actions/" + nextActionID
		batchBody  = `{"ids":["` + nextActionID + `","` + otherActionID + `"]}`
	)
	// Un contexto propio con nombre de 61 caracteres: el spec no marca el largo, el servidor responde 422 (tras recortar).
	longName := `{"name":"` + strings.Repeat("a", 61) + `"}`

	tests := []kanbanContract{
		{name: "tablero 200", method: http.MethodGet, path: "/api/v1/kanban", fake: &fakeKanban{groups: []kanban.Group{group}}, wantStatus: 200},
		{name: "tablero 200 con filtros", method: http.MethodGet, path: "/api/v1/kanban?segment_id=" + kanbanSegmentID + "&project_id=" + kanbanProjectID, fake: &fakeKanban{groups: []kanban.Group{group}}, wantStatus: 200},
		// Una columna sin acciones sigue en el tablero, con actions en []: el spec exige array.
		{name: "tablero 200 columna vacía", method: http.MethodGet, path: "/api/v1/kanban", fake: &fakeKanban{groups: []kanban.Group{{Context: group.Context}}}, wantStatus: 200},
		{name: "tablero 200 acción con proyecto", method: http.MethodGet, path: "/api/v1/kanban", fake: &fakeKanban{groups: []kanban.Group{withProject}}, wantStatus: 200},
		{name: "tablero 404 segmento ajeno", method: http.MethodGet, path: "/api/v1/kanban?segment_id=" + kanbanSegmentID, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		// kin-openapi no valida format uuid en la petición: estos casos pasan el spec y el servidor responde 422.
		{name: "tablero 422 segment_id no es uuid", method: http.MethodGet, path: "/api/v1/kanban?segment_id=abc", fake: &fakeKanban{}, wantStatus: 422},
		{name: "filtros 200 sin filtro", method: http.MethodGet, path: "/api/v1/kanban/filters", fake: &fakeKanban{}, wantStatus: 200},
		{name: "filtros 200 con filtro", method: http.MethodGet, path: "/api/v1/kanban/filters", fake: &fakeKanban{filter: kanban.Filter{SegmentID: &seg, ProjectID: &proj}}, wantStatus: 200},
		{name: "guardar filtros 200", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":"` + kanbanSegmentID + `","project_id":null}`, fake: &fakeKanban{}, wantStatus: 200},
		{name: "guardar filtros 200 sin filtro", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":null}`, fake: &fakeKanban{}, wantStatus: 200},
		// Los dos campos son obligatorios: sin project_id el spec no se cumple y el servidor responde 422.
		{name: "guardar filtros 422 falta project_id", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null}`, fake: &fakeKanban{}, invalidReq: true, wantStatus: 422},
		{name: "guardar filtros 422 segment_id no es uuid", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":"abc","project_id":null}`, fake: &fakeKanban{}, wantStatus: 422},
		{name: "guardar filtros 404 proyecto ajeno", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":"` + kanbanProjectID + `"}`, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "mover 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{}, wantStatus: 204},
		{name: "mover 404 acción o contexto ajeno", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "mover 409 acción ya hecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{err: kanban.ErrAlreadyDone}, wantProb: "already-done", wantStatus: 409},
		{name: "mover 422 context_id no es uuid", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"abc"}`, fake: &fakeKanban{}, wantStatus: 422},
		{name: "mover 422 id no es uuid", method: http.MethodPatch, path: "/api/v1/next-actions/abc", ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{}, wantStatus: 422},
		{name: "mover 204 id en mayúsculas", method: http.MethodPatch, path: "/api/v1/next-actions/" + strings.ToUpper(nextActionID), ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{}, wantStatus: 204},
		{name: "mover 204 id como urn:uuid", method: http.MethodPatch, path: "/api/v1/next-actions/urn:uuid:" + nextActionID, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{}, wantStatus: 204},
		{name: "lote 200", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: batchBody, fake: &fakeKanban{}, wantStatus: 200},
		{name: "lote 200 ids en mayúsculas", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: `{"ids":["` + strings.ToUpper(nextActionID) + `","` + strings.ToUpper(otherActionID) + `"]}`, fake: &fakeKanban{}, wantStatus: 200},
		{name: "lote 404 acción ajena", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: batchBody, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "lote 422 acción no elegible", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: batchBody, fake: &fakeKanban{err: kanban.ErrBatchNotEligible}, wantStatus: 422},
		// Un solo id no cumple minItems 2 del spec: el servidor también lo rechaza.
		{name: "lote 422 cantidad fuera de rango", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: `{"ids":["` + nextActionID + `"]}`, fake: &fakeKanban{err: kanban.ErrInvalidBatch}, invalidReq: true, wantStatus: 422},
		{name: "lote 422 id no es uuid", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: `{"ids":["` + nextActionID + `","abc"]}`, fake: &fakeKanban{}, wantStatus: 422},
		{name: "crear contexto 201", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller"}`, fake: &fakeKanban{created: inbox.Context{ID: contextID, Code: kanban.CustomContextCode(contextID), Name: "Taller"}}, wantStatus: 201},
		{name: "crear contexto 422 nombre vacío", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":""}`, fake: &fakeKanban{err: kanban.ErrInvalidContextName}, invalidReq: true, wantStatus: 422},
		{name: "crear contexto 422 nombre de 61 caracteres", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: longName, fake: &fakeKanban{err: kanban.ErrInvalidContextName}, wantStatus: 422},
		{name: "crear contexto 400 JSON malformado", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "segmentos 200", method: http.MethodGet, path: "/api/v1/segments", fake: &fakeKanban{segs: []inbox.Segment{{ID: kanbanSegmentID, Name: "Trabajo", SortOrder: 1}}}, wantStatus: 200, check: checkSegmentsBody},
		// Sin segmentos, el array va en []: el spec no admite null.
		{name: "segmentos 200 vacío", method: http.MethodGet, path: "/api/v1/segments", fake: &fakeKanban{}, wantStatus: 200, check: checkSegmentsBody},
		{name: "proyectos 200", method: http.MethodGet, path: "/api/v1/projects", fake: &fakeKanban{projs: []inbox.Project{{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Renovar licencia"}}}, wantStatus: 200, check: checkProjectsBody},
		{name: "proyectos 200 vacío", method: http.MethodGet, path: "/api/v1/projects", fake: &fakeKanban{}, wantStatus: 200, check: checkProjectsBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, tt.fake)
			rec := do(h, tt.method, tt.path, tt.ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", cc)
			}
			if tt.wantProb != "" {
				if got := problemCode(t, rec); got != tt.wantProb {
					t.Fatalf("code = %q, want %q", got, tt.wantProb)
				}
			}
			if tt.check != nil {
				tt.check(t, tt.fake, rec.Body.String())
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

// Un uuid válido en otra forma (mayúsculas, llaves, urn:uuid:) llega al caso de uso canonizado, y el lote lo devuelve así en done_ids.
func TestKanbanCanonicalUUIDs(t *testing.T) {
	t.Parallel()
	seg, proj := kanbanSegmentID, kanbanProjectID
	tests := []struct {
		name, method, path, ctype, body string
		wantStatus                      int
		check                           func(*testing.T, *fakeKanban, string)
	}{
		{
			name: "mover canoniza id y contexto en mayúsculas", method: http.MethodPatch, path: "/api/v1/next-actions/" + strings.ToUpper(nextActionID), ctype: validJSON, body: `{"context_id":"` + strings.ToUpper(contextID) + `"}`, wantStatus: 204,
			check: func(t *testing.T, f *fakeKanban, _ string) {
				if f.gotAction != nextActionID || f.gotContext != contextID {
					t.Fatalf("acción = %q, contexto = %q", f.gotAction, f.gotContext)
				}
			},
		},
		{
			name: "mover canoniza id en forma urn:uuid", method: http.MethodPatch, path: "/api/v1/next-actions/urn:uuid:" + nextActionID, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, wantStatus: 204,
			check: func(t *testing.T, f *fakeKanban, _ string) {
				if f.gotAction != nextActionID {
					t.Fatalf("acción = %q, want %q", f.gotAction, nextActionID)
				}
			},
		},
		{
			name: "lote canoniza ids y los devuelve en done_ids", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: `{"ids":["` + strings.ToUpper(nextActionID) + `","{` + strings.ToUpper(otherActionID) + `}"]}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban, body string) {
				want := []string{nextActionID, otherActionID}
				if !reflect.DeepEqual(f.gotIDs, want) {
					t.Fatalf("ids = %v, want %v", f.gotIDs, want)
				}
				var got batchDoneBody
				if err := json.Unmarshal([]byte(body), &got); err != nil || !reflect.DeepEqual(got.DoneIDs, want) {
					t.Fatalf("done_ids = %v (err %v), want %v", got.DoneIDs, err, want)
				}
			},
		},
		{
			name: "tablero canoniza segment_id en mayúsculas", method: http.MethodGet, path: "/api/v1/kanban?segment_id=" + strings.ToUpper(kanbanSegmentID), wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban, _ string) {
				if want := (kanban.Filter{SegmentID: &seg}); !reflect.DeepEqual(f.gotFilter, want) {
					t.Fatalf("filtro = %+v, want %+v", f.gotFilter, want)
				}
			},
		},
		{
			name: "guardar filtros canoniza project_id con llaves", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":"{` + strings.ToUpper(kanbanProjectID) + `}"}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban, _ string) {
				if want := (kanban.Filter{ProjectID: &proj}); !reflect.DeepEqual(f.gotFilter, want) {
					t.Fatalf("filtro = %+v, want %+v", f.gotFilter, want)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake)
			rec := do(h, tt.method, tt.path, tt.ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			tt.check(t, fake, rec.Body.String())
		})
	}
}

// Toda ruta del Kanban exige JWT: sin token o con token inválido no llega al caso de uso.
func TestKanbanRequiresAuth(t *testing.T) {
	t.Parallel()
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/kanban", ""},
		{http.MethodGet, "/api/v1/segments", ""},
		{http.MethodGet, "/api/v1/projects", ""},
		{http.MethodGet, "/api/v1/kanban/filters", ""},
		{http.MethodPut, "/api/v1/kanban/filters", `{"segment_id":null,"project_id":null}`},
		{http.MethodPatch, "/api/v1/next-actions/" + nextActionID, `{"context_id":"` + contextID + `"}`},
		{http.MethodPost, "/api/v1/next-actions/batch-done", `{"ids":["` + nextActionID + `","` + otherActionID + `"]}`},
		{http.MethodPost, "/api/v1/contexts", `{"name":"Taller"}`},
	}
	for _, rt := range routes {
		for _, hdr := range []map[string]string{nil, {"Authorization": "Bearer firma-mala"}} {
			fake := &fakeKanban{}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake)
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

// project_id va siempre en cada acción: null si no tiene proyecto, uuid si tiene. segment_name va siempre.
func TestKanbanActionFields(t *testing.T) {
	t.Parallel()
	proj := kanbanProjectID
	tests := []struct {
		name   string
		action inbox.NextAction
		want   string
	}{
		{name: "sin proyecto", action: inbox.NextAction{ID: nextActionID, Title: "Llamar", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo"}, want: `"project_id":null,"segment_name":"Trabajo"`},
		{name: "con proyecto", action: inbox.NextAction{ID: nextActionID, Title: "Llamar", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj}, want: `"project_id":"` + kanbanProjectID + `","segment_name":"Trabajo"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{groups: []kanban.Group{{Context: inbox.Context{ID: contextID, Code: "rock", Name: "Roca", IsSystem: true}, Actions: []inbox.NextAction{tt.action}}}}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake)
			rec := do(h, http.MethodGet, "/api/v1/kanban", "", "", nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("body = %s, want %s", rec.Body.String(), tt.want)
			}
		})
	}
}

// El Kanban recibe lo que mandó el cliente en el campo que corresponde, y el user_id sale del token.
func TestKanbanPassesParsedInput(t *testing.T) {
	t.Parallel()
	seg, proj := kanbanSegmentID, kanbanProjectID
	tests := []struct {
		name, method, path, ctype, body string
		wantStatus                      int
		check                           func(*testing.T, *fakeKanban)
	}{
		{
			name: "tablero pasa el segmento de la query", method: http.MethodGet, path: "/api/v1/kanban?segment_id=" + seg, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if want := (kanban.Filter{SegmentID: &seg}); !reflect.DeepEqual(f.gotFilter, want) {
					t.Fatalf("filtro = %+v, want %+v", f.gotFilter, want)
				}
			},
		},
		{
			name: "guardar filtros pasa null y uuid en su campo", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":"` + proj + `"}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if want := (kanban.Filter{ProjectID: &proj}); !reflect.DeepEqual(f.gotFilter, want) || f.gotUser != "user-1" {
					t.Fatalf("filtro = %+v, user = %q; want %+v y user-1", f.gotFilter, f.gotUser, want)
				}
			},
		},
		{
			name: "mover pasa acción y contexto", method: http.MethodPatch, path: "/api/v1/next-actions/" + nextActionID, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, wantStatus: 204,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotAction != nextActionID || f.gotContext != contextID {
					t.Fatalf("acción = %q, contexto = %q", f.gotAction, f.gotContext)
				}
			},
		},
		{
			name: "lote pasa los ids en orden", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: `{"ids":["` + nextActionID + `","` + otherActionID + `"]}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if want := []string{nextActionID, otherActionID}; !reflect.DeepEqual(f.gotIDs, want) {
					t.Fatalf("ids = %v, want %v", f.gotIDs, want)
				}
			},
		},
		{
			name: "crear contexto pasa el nombre", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller"}`, wantStatus: 201,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotName != "Taller" {
					t.Fatalf("nombre = %q, want Taller", f.gotName)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{created: inbox.Context{ID: contextID, Code: kanban.CustomContextCode(contextID), Name: "Taller"}}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, fake)
			rec := do(h, tt.method, tt.path, tt.ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			tt.check(t, fake)
		})
	}
}
