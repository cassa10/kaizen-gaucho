package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"

	app "github.com/cassa10/kaizen-gaucho/backend/internal/app/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
)

const (
	goalsPath      = "/api/v1/goals"
	goalID         = "0190a5d4-0000-7000-8000-0000000000a1"
	goalMissingID  = "0190a5d4-0000-7000-8000-0000000000a2"
	goalAreaID     = "0190a5d4-0000-7000-8000-0000000000b1"
	goalForeignID  = "0190a5d4-0000-7000-8000-0000000000b2"
	goalQuarterIn  = `{"title":"  Correr 10k  ","area_id":"` + goalAreaID + `","horizon":"quarter","quarter":2,"year":2026}`
	goalLongTermIn = `{"title":"Vivir en el sur","area_id":"` + goalAreaID + `","horizon":"long_term","quarter":null}`
)

// fakeGoalRepo graba lo que recibe. El área goalForeignID la rechaza como ajena y el objetivo goalMissingID no existe.
type fakeGoalRepo struct {
	goals   []goal.Goal
	err     error
	calls   int
	gotUser string
	gotGoal goal.Goal
	gotID   string
}

func (f *fakeGoalRepo) List(_ context.Context, user string) ([]goal.Goal, error) {
	f.calls++
	f.gotUser = user
	return f.goals, f.err
}

func (f *fakeGoalRepo) Save(_ context.Context, user string, g goal.Goal) (goal.Goal, error) {
	f.calls++
	f.gotUser, f.gotGoal = user, g
	switch {
	case f.err != nil:
		return goal.Goal{}, f.err
	case g.ID == goalMissingID:
		return goal.Goal{}, goal.ErrNotFound
	case g.AreaID == goalForeignID:
		return goal.Goal{}, goal.ErrArea
	case g.ID == "":
		g.ID = goalID
	}
	return g, nil
}

func (f *fakeGoalRepo) Delete(_ context.Context, user, id string) error {
	f.calls++
	f.gotUser, f.gotID = user, id
	if f.err != nil {
		return f.err
	}
	if id == goalMissingID {
		return goal.ErrNotFound
	}
	return nil
}

func n(v int) *int { return &v }

// goalContract es una petición a /goals. La respuesta siempre se valida contra el spec; la petición, salvo que sea inválida a propósito.
type goalContract struct {
	name       string
	method     string
	path       string
	body       string
	repo       *fakeGoalRepo
	invalidReq bool
	noRepo     bool // el borde o la validación la rechazan: no llega al repositorio
	wantStatus int
	wantProb   string
	wantFields []string // campos del 422, en orden
	wantBody   string   // JSON exacto de la respuesta, si no es vacío
	wantSaved  *goal.Goal
	wantDelete string // id que el borrado le pasa al repositorio
}

func TestGoalsContract(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, router := loadSpec(t)
	boom := errors.New("boom")
	item := goalsPath + "/" + goalID
	tests := []goalContract{
		{name: "listar vacío", method: http.MethodGet, path: goalsPath, repo: &fakeGoalRepo{}, wantStatus: 200, wantBody: `{"goals":[]}`},
		{name: "listar con null en los no trimestrales", method: http.MethodGet, path: goalsPath, repo: &fakeGoalRepo{goals: []goal.Goal{
			{ID: goalID, Title: "Correr 10k", AreaID: goalAreaID, Horizon: goal.Quarter, Quarter: n(2), Year: n(2026)},
			{ID: goalMissingID, Title: "Vivir en el sur", AreaID: goalAreaID, Horizon: goal.LongTerm},
		}}, wantStatus: 200, wantBody: `{"goals":[` +
			`{"id":"` + goalID + `","title":"Correr 10k","area_id":"` + goalAreaID + `","horizon":"quarter","quarter":2,"year":2026},` +
			`{"id":"` + goalMissingID + `","title":"Vivir en el sur","area_id":"` + goalAreaID + `","horizon":"long_term","quarter":null,"year":null}]}`},
		{name: "listar 500", method: http.MethodGet, path: goalsPath, repo: &fakeGoalRepo{err: boom}, wantStatus: 500, wantProb: "internal-error"},
		{name: "crear trimestral 201", method: http.MethodPost, path: goalsPath, body: goalQuarterIn, repo: &fakeGoalRepo{}, wantStatus: 201,
			wantBody:  `{"id":"` + goalID + `","title":"Correr 10k","area_id":"` + goalAreaID + `","horizon":"quarter","quarter":2,"year":2026}`,
			wantSaved: &goal.Goal{Title: "Correr 10k", AreaID: goalAreaID, Horizon: goal.Quarter, Quarter: n(2), Year: n(2026)}},
		{name: "crear largo plazo 201 con quarter null", method: http.MethodPost, path: goalsPath, body: goalLongTermIn, repo: &fakeGoalRepo{}, wantStatus: 201,
			wantBody:  `{"id":"` + goalID + `","title":"Vivir en el sur","area_id":"` + goalAreaID + `","horizon":"long_term","quarter":null,"year":null}`,
			wantSaved: &goal.Goal{Title: "Vivir en el sur", AreaID: goalAreaID, Horizon: goal.LongTerm}},
		{name: "crear mediano plazo 201 sin quarter ni year", method: http.MethodPost, path: goalsPath, body: `{"title":"Mudarme","area_id":"` + goalAreaID + `","horizon":"medium_term"}`, repo: &fakeGoalRepo{}, wantStatus: 201},
		{name: "crear 422 área ajena o inexistente", method: http.MethodPost, path: goalsPath, body: `{"title":"x","area_id":"` + goalForeignID + `","horizon":"long_term"}`, repo: &fakeGoalRepo{}, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"area_id"}},
		{name: "crear 422 area_id malformado", method: http.MethodPost, path: goalsPath, body: `{"title":"x","area_id":"no-es-uuid","horizon":"long_term"}`, repo: &fakeGoalRepo{}, invalidReq: true, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"area_id"}},
		{name: "crear 422 título en blanco", method: http.MethodPost, path: goalsPath, body: `{"title":"   ","area_id":"` + goalAreaID + `","horizon":"long_term"}`, repo: &fakeGoalRepo{}, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"title"}},
		{name: "crear 422 título de 201 caracteres", method: http.MethodPost, path: goalsPath, body: `{"title":"` + strings.Repeat("a", 201) + `","area_id":"` + goalAreaID + `","horizon":"long_term"}`, repo: &fakeGoalRepo{}, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"title"}},
		{name: "crear 422 horizonte desconocido", method: http.MethodPost, path: goalsPath, body: `{"title":"x","area_id":"` + goalAreaID + `","horizon":"yearly"}`, repo: &fakeGoalRepo{}, invalidReq: true, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"horizon"}},
		{name: "crear 422 trimestral sin trimestre ni año", method: http.MethodPost, path: goalsPath, body: `{"title":"x","area_id":"` + goalAreaID + `","horizon":"quarter"}`, repo: &fakeGoalRepo{}, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"quarter", "year"}},
		{name: "crear 422 trimestre y año fuera de rango", method: http.MethodPost, path: goalsPath, body: `{"title":"x","area_id":"` + goalAreaID + `","horizon":"quarter","quarter":5,"year":1999}`, repo: &fakeGoalRepo{}, invalidReq: true, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"quarter", "year"}},
		{name: "crear 422 largo plazo con trimestre y año", method: http.MethodPost, path: goalsPath, body: `{"title":"x","area_id":"` + goalAreaID + `","horizon":"long_term","quarter":1,"year":2026}`, repo: &fakeGoalRepo{}, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"quarter", "year"}},
		{name: "crear 422 todos los campos inválidos juntos", method: http.MethodPost, path: goalsPath, body: `{"title":"","area_id":"x","horizon":"quarter"}`, repo: &fakeGoalRepo{}, invalidReq: true, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"title", "area_id", "quarter", "year"}},
		{name: "crear 400 campo desconocido", method: http.MethodPost, path: goalsPath, body: `{"title":"x","area_id":"` + goalAreaID + `","horizon":"long_term","priority":1}`, repo: &fakeGoalRepo{}, invalidReq: true, noRepo: true, wantStatus: 400, wantProb: "bad-request"},
		{name: "crear 400 trimestre no entero", method: http.MethodPost, path: goalsPath, body: `{"title":"x","area_id":"` + goalAreaID + `","horizon":"quarter","quarter":2.5,"year":2026}`, repo: &fakeGoalRepo{}, invalidReq: true, noRepo: true, wantStatus: 400, wantProb: "bad-request"},
		{name: "crear 500", method: http.MethodPost, path: goalsPath, body: goalQuarterIn, repo: &fakeGoalRepo{err: boom}, wantStatus: 500, wantProb: "internal-error"},
		{name: "reemplazar 200", method: http.MethodPut, path: item, body: goalQuarterIn, repo: &fakeGoalRepo{}, wantStatus: 200,
			wantBody:  `{"id":"` + goalID + `","title":"Correr 10k","area_id":"` + goalAreaID + `","horizon":"quarter","quarter":2,"year":2026}`,
			wantSaved: &goal.Goal{ID: goalID, Title: "Correr 10k", AreaID: goalAreaID, Horizon: goal.Quarter, Quarter: n(2), Year: n(2026)}},
		{name: "reemplazar pasa a largo plazo y borra trimestre y año", method: http.MethodPut, path: item, body: goalLongTermIn, repo: &fakeGoalRepo{}, wantStatus: 200,
			wantSaved: &goal.Goal{ID: goalID, Title: "Vivir en el sur", AreaID: goalAreaID, Horizon: goal.LongTerm}},
		{name: "reemplazar 404 ajeno o inexistente", method: http.MethodPut, path: goalsPath + "/" + goalMissingID, body: goalQuarterIn, repo: &fakeGoalRepo{}, wantStatus: 404, wantProb: "goal-not-found"},
		{name: "reemplazar 404 id malformado", method: http.MethodPut, path: goalsPath + "/bad", body: goalQuarterIn, repo: &fakeGoalRepo{}, invalidReq: true, noRepo: true, wantStatus: 404, wantProb: "goal-not-found"},
		{name: "reemplazar 422 área ajena", method: http.MethodPut, path: item, body: `{"title":"x","area_id":"` + goalForeignID + `","horizon":"long_term"}`, repo: &fakeGoalRepo{}, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"area_id"}},
		{name: "reemplazar 422 horizonte y trimestre", method: http.MethodPut, path: item, body: `{"title":"x","area_id":"` + goalAreaID + `","horizon":"medium_term","quarter":3}`, repo: &fakeGoalRepo{}, noRepo: true, wantStatus: 422, wantProb: "validation-error", wantFields: []string{"quarter"}},
		{name: "reemplazar 500", method: http.MethodPut, path: item, body: goalQuarterIn, repo: &fakeGoalRepo{err: boom}, wantStatus: 500, wantProb: "internal-error"},
		{name: "eliminar 204", method: http.MethodDelete, path: item, repo: &fakeGoalRepo{}, wantStatus: 204, wantDelete: goalID},
		{name: "eliminar 404 ajeno o inexistente", method: http.MethodDelete, path: goalsPath + "/" + goalMissingID, repo: &fakeGoalRepo{}, wantStatus: 404, wantProb: "goal-not-found"},
		{name: "eliminar 404 id malformado", method: http.MethodDelete, path: goalsPath + "/bad", repo: &fakeGoalRepo{}, invalidReq: true, noRepo: true, wantStatus: 404, wantProb: "goal-not-found"},
		{name: "eliminar 500", method: http.MethodDelete, path: item, repo: &fakeGoalRepo{err: boom}, wantStatus: 500, wantProb: "internal-error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(testDeps(RouterDeps{Goals: app.NewService(tt.repo)}))
			ctype := ""
			if tt.method == http.MethodPost || tt.method == http.MethodPut {
				ctype = validJSON
			}
			rec := do(h, tt.method, tt.path, ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantProb != "" {
				if got := problemCode(t, rec); got != tt.wantProb {
					t.Fatalf("code = %q, want %q", got, tt.wantProb)
				}
			}
			if tt.wantStatus == 422 {
				var got struct {
					Errors []fieldError `json:"errors"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatalf("body no decodifica: %v", err)
				}
				fields := make([]string, len(got.Errors))
				for i, e := range got.Errors {
					fields[i] = e.Field
				}
				if !reflect.DeepEqual(fields, tt.wantFields) {
					t.Fatalf("campos = %v, want %v", fields, tt.wantFields)
				}
			}
			if tt.wantBody != "" && strings.TrimSpace(rec.Body.String()) != tt.wantBody {
				t.Fatalf("body = %s, want %s", rec.Body.String(), tt.wantBody)
			}
			if tt.wantStatus == 200 || tt.wantStatus == 201 || tt.wantStatus == 204 {
				if tt.repo.gotUser != "user-1" {
					t.Fatalf("user_id del caso de uso = %q, want user-1", tt.repo.gotUser)
				}
			}
			if tt.wantSaved != nil && !reflect.DeepEqual(tt.repo.gotGoal, *tt.wantSaved) {
				t.Fatalf("guardado = %+v, want %+v", tt.repo.gotGoal, *tt.wantSaved)
			}
			if tt.wantDelete != "" && tt.repo.gotID != tt.wantDelete {
				t.Fatalf("id borrado = %q, want %q", tt.repo.gotID, tt.wantDelete)
			}
			if tt.noRepo && tt.repo.calls != 0 {
				t.Fatalf("llegó al repositorio %d veces, want 0", tt.repo.calls)
			}

			// La misma petición, armada de nuevo: el body del request se consume al validar.
			reqIn := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			if ctype != "" {
				reqIn.Header.Set("Content-Type", ctype)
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
			if !tt.invalidReq {
				if err := openapi3filter.ValidateRequest(ctx, reqVal); err != nil {
					t.Fatalf("petición no cumple el spec: %v", err)
				}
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

// Las tres rutas exigen JWT: sin token o con token inválido no llegan al caso de uso.
func TestGoalsRequireAuth(t *testing.T) {
	t.Parallel()
	for _, rt := range []struct{ method, path, body string }{
		{http.MethodGet, goalsPath, ""},
		{http.MethodPost, goalsPath, goalQuarterIn},
		{http.MethodPut, goalsPath + "/" + goalID, goalQuarterIn},
		{http.MethodDelete, goalsPath + "/" + goalID, ""},
	} {
		for _, hdr := range []map[string]string{nil, {"Authorization": "Bearer firma-mala"}} {
			repo := &fakeGoalRepo{}
			h := NewRouter(testDeps(RouterDeps{Goals: app.NewService(repo)}))
			rec := do(h, rt.method, rt.path, validJSON, rt.body, nil, hdr)
			if rec.Code != http.StatusUnauthorized || repo.calls != 0 {
				t.Fatalf("%s %s sin token válido: status = %d, llamadas = %d, want 401 y 0", rt.method, rt.path, rec.Code, repo.calls)
			}
		}
	}
}

// Cada cuenta lista solo lo suyo: el caso de uso recibe el user_id del token (RN-19).
func TestGoalsUseTokenUser(t *testing.T) {
	t.Parallel()
	repo := &fakeGoalRepo{}
	h := NewRouter(testDeps(RouterDeps{Goals: app.NewService(repo)}))
	for token, want := range map[string]string{bearerGood: "user-1", bearerAlt: "user-2"} {
		if rec := do(h, http.MethodGet, goalsPath, "", "", nil, map[string]string{"Authorization": token}); rec.Code != http.StatusOK || repo.gotUser != want {
			t.Fatalf("token %q: status = %d, user = %q, want 200 y %q", token, rec.Code, repo.gotUser, want)
		}
	}
}
