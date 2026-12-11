package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

const (
	planDate      = "2026-12-08"
	planPath      = "/api/v1/daily-plans/" + planDate
	thirdActionID = "0190a5d4-0000-7000-8000-000000000007"
	// fullRitual es el ritual del cuerpo con un valor distinto en cada casilla alternada: un campo mal mapeado falla.
	fullRitual = `{"calendar":true,"free_time":false,"inbox":true,"waiting":false,"weekly_priorities":true,"next_actions":false}`
)

// planStart es el inicio del día del plan en Buenos Aires: la vista lo trae con la zona del usuario y la respuesta lo manda en UTC.
var planStart = time.Date(2026, 12, 8, 0, 0, 0, 0, time.FixedZone("UTC-3", -3*60*60))

// fakeDailyPlans graba lo que recibe y devuelve lo configurado.
type fakeDailyPlans struct {
	view dailyplan.View
	err  error

	calls    int
	gotUser  string
	gotDate  string
	gotInput inbound.DailyPlanInput
}

func (f *fakeDailyPlans) Get(_ context.Context, userID, date string) (dailyplan.View, error) {
	f.calls++
	f.gotUser, f.gotDate = userID, date
	return f.view, f.err
}

func (f *fakeDailyPlans) Put(_ context.Context, userID, date string, input inbound.DailyPlanInput) (dailyplan.View, error) {
	f.calls++
	f.gotUser, f.gotDate, f.gotInput = userID, date, input
	return f.view, f.err
}

// dailyPlanContract es una petición al plan del día. La respuesta siempre se valida contra el spec; la petición, salvo que sea inválida a propósito.
type dailyPlanContract struct {
	name       string
	method     string
	path       string
	body       string
	fake       *fakeDailyPlans
	invalidReq bool
	wantStatus int
	wantProb   string
	check      func(*testing.T, *fakeDailyPlans, string)
}

// checkPlanBody compara el plan de la respuesta con la vista del fake, campo por campo. Un null en secondary falla: el spec exige array.
func checkPlanBody(t *testing.T, f *fakeDailyPlans, body string) {
	t.Helper()
	var got dailyPlanBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	item := func(i dailyplan.Item) dailyPlanItemBody {
		return dailyPlanItemBody{ID: i.ID, Title: i.Title, Done: i.Done, DueStatus: i.DueStatus}
	}
	want := dailyPlanBody{
		Date:      f.view.Date.UTC().Format(time.RFC3339),
		Secondary: make([]dailyPlanItemBody, 0, len(f.view.Secondary)),
		Ritual: dailyPlanRitualBody{
			Calendar: f.view.Ritual.Calendar, FreeTime: f.view.Ritual.FreeTime, Inbox: f.view.Ritual.Inbox,
			Waiting: f.view.Ritual.Waiting, WeeklyPriorities: f.view.Ritual.WeeklyPriorities, NextActions: f.view.Ritual.NextActions,
		},
	}
	if f.view.Rock != nil {
		r := item(*f.view.Rock)
		want.Rock = &r
	}
	for _, s := range f.view.Secondary {
		want.Secondary = append(want.Secondary, item(s))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("plan = %+v, want %+v", got, want)
	}
}

// checkPlanFieldError exige que el 422 señale un solo campo: sin eso el cliente no sabe qué corregir.
func checkPlanFieldError(field string) func(*testing.T, *fakeDailyPlans, string) {
	return func(t *testing.T, _ *fakeDailyPlans, body string) {
		t.Helper()
		var got struct {
			Errors []fieldError `json:"errors"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("body no decodifica: %v", err)
		}
		if len(got.Errors) != 1 || got.Errors[0].Field != field {
			t.Fatalf("errors = %+v, want un error en %s", got.Errors, field)
		}
	}
}

// checkPlanInput exige que el caso de uso reciba la fecha de la ruta, el user_id del token y el plan completo del cuerpo.
func checkPlanInput(t *testing.T, f *fakeDailyPlans, _ string) {
	t.Helper()
	rock := nextActionID
	want := inbound.DailyPlanInput{
		RockID:       &rock,
		SecondaryIDs: []string{otherActionID, thirdActionID},
		Ritual:       dailyplan.Ritual{Calendar: true, Inbox: true, WeeklyPriorities: true},
	}
	if f.gotUser != "user-1" || f.gotDate != planDate || !reflect.DeepEqual(f.gotInput, want) {
		t.Fatalf("user = %q, fecha = %q, entrada = %+v; want user-1, %s y %+v", f.gotUser, f.gotDate, f.gotInput, planDate, want)
	}
}

// checkEmptyPlanInput exige que el plan vacío llegue sin Roca ni secundarias.
func checkEmptyPlanInput(t *testing.T, f *fakeDailyPlans, _ string) {
	t.Helper()
	if f.gotInput.RockID != nil || len(f.gotInput.SecondaryIDs) != 0 || f.gotInput.Ritual != (dailyplan.Ritual{}) {
		t.Fatalf("entrada = %+v, want vacía", f.gotInput)
	}
}

// wantsNoCall exige que la petición no llegue al caso de uso: el borde la rechaza.
func wantsNoCall(t *testing.T, f *fakeDailyPlans, _ string) {
	t.Helper()
	if f.calls != 0 {
		t.Fatalf("llegó al caso de uso %d veces, want 0", f.calls)
	}
}

func TestContractDailyPlans(t *testing.T) {
	t.Parallel()
	_, router := loadSpec(t)
	ctx := context.Background()

	rock := dailyplan.Item{ID: nextActionID, Title: "Llamar al banco", Done: true, DueStatus: kanban.DueNone}
	sec := dailyplan.Item{ID: otherActionID, Title: "Pagar la luz", DueStatus: kanban.DueOverdue}
	fullView := dailyplan.View{
		Date: planStart, Rock: &rock, Secondary: []dailyplan.Item{sec},
		Ritual: dailyplan.Ritual{Calendar: true, Inbox: true, WeeklyPriorities: true},
	}
	putBody := `{"rock_id":"` + nextActionID + `","secondary_ids":["` + otherActionID + `","` + thirdActionID + `"],"ritual":` + fullRitual + `}`
	emptyBody := `{"rock_id":null,"secondary_ids":[],"ritual":{"calendar":false,"free_time":false,"inbox":false,"waiting":false,"weekly_priorities":false,"next_actions":false}}`

	tests := []dailyPlanContract{
		// Sin plan guardado: Roca null y secondary en [] (el spec no admite null).
		{name: "obtener 200 vacío", method: http.MethodGet, path: planPath, fake: &fakeDailyPlans{view: dailyplan.View{Date: planStart}}, wantStatus: 200, check: checkPlanBody},
		{name: "obtener 200 con Roca cerrada y secundaria vencida", method: http.MethodGet, path: planPath, fake: &fakeDailyPlans{view: fullView}, wantStatus: 200, check: checkPlanBody},
		{name: "obtener 404 usuario sin fila", method: http.MethodGet, path: planPath, fake: &fakeDailyPlans{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		// kin-openapi sí valida format date en la ruta: el spec ya rechaza la fecha y el servidor responde 422 igual.
		{name: "obtener 422 fecha inválida", method: http.MethodGet, path: "/api/v1/daily-plans/2026-02-30", fake: &fakeDailyPlans{err: dailyplan.ErrInvalidDate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkPlanFieldError("date")},
		{name: "guardar 200", method: http.MethodPut, path: planPath, body: putBody, fake: &fakeDailyPlans{view: fullView}, wantStatus: 200, check: func(t *testing.T, f *fakeDailyPlans, body string) {
			checkPlanBody(t, f, body)
			checkPlanInput(t, f, body)
		}},
		{name: "guardar 200 plan vacío", method: http.MethodPut, path: planPath, body: emptyBody, fake: &fakeDailyPlans{view: dailyplan.View{Date: planStart}}, wantStatus: 200, check: checkEmptyPlanInput},
		{name: "guardar 404 acción ajena o inexistente", method: http.MethodPut, path: planPath, body: putBody, fake: &fakeDailyPlans{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		// Tres secundarias no cumplen maxItems 2 del spec: el servidor también lo rechaza.
		{name: "guardar 422 más de dos secundarias", method: http.MethodPut, path: planPath, body: `{"rock_id":null,"secondary_ids":["` + nextActionID + `","` + otherActionID + `","` + thirdActionID + `"],"ritual":` + fullRitual + `}`, fake: &fakeDailyPlans{err: dailyplan.ErrTooManySecondaries}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkPlanFieldError("secondary_ids")},
		// Repetidas o la Roca entre las secundarias: el spec no lo marca, lo decide el caso de uso.
		{name: "guardar 422 secundaria repetida", method: http.MethodPut, path: planPath, body: `{"rock_id":null,"secondary_ids":["` + otherActionID + `","` + otherActionID + `"],"ritual":` + fullRitual + `}`, fake: &fakeDailyPlans{err: dailyplan.ErrDuplicateSecondary}, wantProb: "validation-error", wantStatus: 422, check: checkPlanFieldError("secondary_ids")},
		{name: "guardar 422 Roca como secundaria", method: http.MethodPut, path: planPath, body: `{"rock_id":"` + nextActionID + `","secondary_ids":["` + nextActionID + `"],"ritual":` + fullRitual + `}`, fake: &fakeDailyPlans{err: dailyplan.ErrRockAsSecondary}, wantProb: "validation-error", wantStatus: 422, check: checkPlanFieldError("secondary_ids")},
		{name: "guardar 422 tiempo libre sin calendario", method: http.MethodPut, path: planPath, body: `{"rock_id":null,"secondary_ids":[],"ritual":{"calendar":false,"free_time":true,"inbox":false,"waiting":false,"weekly_priorities":false,"next_actions":false}}`, fake: &fakeDailyPlans{err: dailyplan.ErrFreeTimeWithoutCalendar}, wantProb: "validation-error", wantStatus: 422, check: checkPlanFieldError("ritual.free_time")},
		{name: "guardar 422 fecha inválida", method: http.MethodPut, path: "/api/v1/daily-plans/2026-02-30", body: emptyBody, fake: &fakeDailyPlans{err: dailyplan.ErrInvalidDate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkPlanFieldError("date")},
		{name: "guardar 422 fecha no editable", method: http.MethodPut, path: planPath, body: emptyBody, fake: &fakeDailyPlans{err: dailyplan.ErrDateNotEditable}, wantProb: "plan-date-not-editable", wantStatus: 422},
		{name: "guardar 422 acción no planeable", method: http.MethodPut, path: planPath, body: putBody, fake: &fakeDailyPlans{err: dailyplan.ErrActionNotPlannable}, wantProb: "action-not-plannable", wantStatus: 422},
		// kin-openapi no valida format uuid en la petición: estos casos pasan el spec y el servidor responde 422 sin llegar al caso de uso.
		{name: "guardar 422 rock_id no es uuid", method: http.MethodPut, path: planPath, body: `{"rock_id":"abc","secondary_ids":[],"ritual":` + fullRitual + `}`, fake: &fakeDailyPlans{}, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeDailyPlans, body string) {
			checkPlanFieldError("rock_id")(t, f, body)
			wantsNoCall(t, f, body)
		}},
		{name: "guardar 422 secondary_ids no es uuid", method: http.MethodPut, path: planPath, body: `{"rock_id":null,"secondary_ids":["abc"],"ritual":` + fullRitual + `}`, fake: &fakeDailyPlans{}, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeDailyPlans, body string) {
			checkPlanFieldError("secondary_ids")(t, f, body)
			wantsNoCall(t, f, body)
		}},
		// El PUT es el plan completo: sin rock_id, secondary_ids o ritual el spec no se cumple y el servidor responde 422.
		{name: "guardar 422 falta rock_id", method: http.MethodPut, path: planPath, body: `{"secondary_ids":[],"ritual":` + fullRitual + `}`, fake: &fakeDailyPlans{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeDailyPlans, body string) {
			checkPlanFieldError("rock_id")(t, f, body)
			wantsNoCall(t, f, body)
		}},
		{name: "guardar 422 falta secondary_ids", method: http.MethodPut, path: planPath, body: `{"rock_id":null,"ritual":` + fullRitual + `}`, fake: &fakeDailyPlans{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeDailyPlans, body string) {
			checkPlanFieldError("secondary_ids")(t, f, body)
			wantsNoCall(t, f, body)
		}},
		{name: "guardar 422 falta ritual", method: http.MethodPut, path: planPath, body: `{"rock_id":null,"secondary_ids":[]}`, fake: &fakeDailyPlans{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeDailyPlans, body string) {
			checkPlanFieldError("ritual")(t, f, body)
			wantsNoCall(t, f, body)
		}},
		// El spec exige las seis casillas del ritual: una ausente no se toma como false.
		{name: "guardar 422 ritual parcial", method: http.MethodPut, path: planPath, body: `{"rock_id":null,"secondary_ids":[],"ritual":{"calendar":true,"free_time":false,"inbox":true,"weekly_priorities":true,"next_actions":false}}`, fake: &fakeDailyPlans{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeDailyPlans, body string) {
			checkPlanFieldError("ritual.waiting")(t, f, body)
			wantsNoCall(t, f, body)
		}},
		{name: "guardar 400 JSON malformado", method: http.MethodPut, path: planPath, body: `{"rock_id":`, fake: &fakeDailyPlans{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400, check: wantsNoCall},
		{name: "guardar 500 error inesperado", method: http.MethodPut, path: planPath, body: putBody, fake: &fakeDailyPlans{err: errBoom}, wantProb: "internal-error", wantStatus: 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, tt.fake)
			ctype := ""
			if tt.method == http.MethodPut {
				ctype = validJSON
			}
			rec := do(h, tt.method, tt.path, ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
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

// Los campos van en snake_case y siempre presentes: rock null y secondary [] sin plan; un ítem lleva id, title, done y due_status.
func TestDailyPlanFields(t *testing.T) {
	t.Parallel()
	rock := dailyplan.Item{ID: nextActionID, Title: "Llamar", Done: true, DueStatus: kanban.DueNone}
	tests := []struct {
		name string
		view dailyplan.View
		want string
	}{
		{name: "sin plan", view: dailyplan.View{Date: planStart}, want: `"date":"2026-12-08T03:00:00Z","rock":null,"secondary":[],"ritual":{"calendar":false,"free_time":false,"inbox":false,"waiting":false,"weekly_priorities":false,"next_actions":false}`},
		{name: "con Roca y ritual", view: dailyplan.View{Date: planStart, Rock: &rock, Ritual: dailyplan.Ritual{Calendar: true, FreeTime: true, Inbox: true, Waiting: true, WeeklyPriorities: true, NextActions: true}}, want: `"rock":{"id":"` + nextActionID + `","title":"Llamar","done":true,"due_status":"none"},"secondary":[],"ritual":{"calendar":true,"free_time":true,"inbox":true,"waiting":true,"weekly_priorities":true,"next_actions":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{view: tt.view})
			rec := do(h, http.MethodGet, planPath, "", "", nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("body = %s, want %s", rec.Body.String(), tt.want)
			}
		})
	}
}

// Cada casilla del ritual es obligatoria: sin ella (o en null) el 422 nombra esa casilla y no llega al caso de uso. Sin ninguna, nombra las seis.
func TestDailyPlanRitualIncomplete(t *testing.T) {
	t.Parallel()
	boxes := []string{"calendar", "free_time", "inbox", "waiting", "weekly_priorities", "next_actions"}
	type ritualCase struct {
		name    string
		ritual  string
		missing []string
	}
	cases := []ritualCase{{name: "ninguna", ritual: `{}`, missing: boxes}}
	for _, missing := range boxes {
		absent, nulled := []string{}, []string{}
		for _, b := range boxes {
			if b == missing {
				nulled = append(nulled, `"`+b+`":null`)
				continue
			}
			absent = append(absent, `"`+b+`":true`)
			nulled = append(nulled, `"`+b+`":true`)
		}
		cases = append(cases,
			ritualCase{name: "falta " + missing, ritual: "{" + strings.Join(absent, ",") + "}", missing: []string{missing}},
			ritualCase{name: missing + " null", ritual: "{" + strings.Join(nulled, ",") + "}", missing: []string{missing}})
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeDailyPlans{}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, fake)
			body := `{"rock_id":null,"secondary_ids":[],"ritual":` + tt.ritual + `}`
			rec := do(h, http.MethodPut, planPath, validJSON, body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusUnprocessableEntity || problemCode(t, rec) != "validation-error" {
				t.Fatalf("status = %d (%s), want 422 validation-error", rec.Code, rec.Body.String())
			}
			var got struct {
				Errors []fieldError `json:"errors"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("body no decodifica: %v", err)
			}
			fields, want := []string{}, []string{}
			for _, e := range got.Errors {
				fields = append(fields, e.Field)
			}
			for _, m := range tt.missing {
				want = append(want, "ritual."+m)
			}
			if !slices.Equal(fields, want) {
				t.Fatalf("errors = %v, want %v", fields, want)
			}
			wantsNoCall(t, fake, "")
		})
	}
}

// Un uuid válido en otra forma (mayúsculas, llaves, urn:uuid:) llega al caso de uso canonizado.
func TestDailyPlanCanonicalUUIDs(t *testing.T) {
	t.Parallel()
	fake := &fakeDailyPlans{}
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, fake)
	body := `{"rock_id":"{` + strings.ToUpper(nextActionID) + `}","secondary_ids":["urn:uuid:` + otherActionID + `"],"ritual":` + fullRitual + `}`
	rec := do(h, http.MethodPut, planPath, validJSON, body, nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	rockID := nextActionID
	if want := []string{otherActionID}; fake.gotInput.RockID == nil || *fake.gotInput.RockID != rockID || !reflect.DeepEqual(fake.gotInput.SecondaryIDs, want) {
		t.Fatalf("entrada = %+v, want Roca %s y secundarias %v", fake.gotInput, rockID, want)
	}
}

// Las dos rutas del plan del día exigen JWT: sin token o con token inválido no llega al caso de uso.
func TestDailyPlansRequireAuth(t *testing.T) {
	t.Parallel()
	routes := []struct{ method, path, body string }{
		{http.MethodGet, planPath, ""},
		{http.MethodPut, planPath, `{"rock_id":null,"secondary_ids":[],"ritual":` + fullRitual + `}`},
	}
	for _, rt := range routes {
		for _, hdr := range []map[string]string{nil, {"Authorization": "Bearer firma-mala"}} {
			fake := &fakeDailyPlans{}
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, fake)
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
