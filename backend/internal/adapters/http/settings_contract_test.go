package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

const (
	settingsPath = "/api/v1/settings"
	notebookURL  = "https://notebooklm.google.com/notebook/abc"
	// settingsFull trae las cuatro preferencias con valores distintos de null: un campo mal mapeado falla. El enlace va con espacios para ver que se manda sin recortar.
	settingsFull  = `{"default_segment_id":"` + kanbanSegmentID + `","weekly_review":{"weekday":1,"time":"18:30"},"monthly_review":{"kind":"last_weekday","weekday":6,"time":"10:00"},"notebooklm_url":"  ` + notebookURL + `  ","max_secondaries":4,"review_history_weeks":20}`
	settingsEmpty = `{"default_segment_id":null,"weekly_review":null,"notebooklm_url":null}`
	// settingsEmptyResponse es el vacío que responde la API: sin nada guardado, el máximo de secundarias queda en su valor por defecto.
	settingsEmptyResponse = `{"default_segment_id":null,"weekly_review":null,"monthly_review":null,"notebooklm_url":null,"max_secondaries":5,"review_history_weeks":6}`
)

// fakeSettings graba lo que recibe y devuelve lo configurado.
type fakeSettings struct {
	st      settings.Settings
	byUser  map[string]settings.Settings // si no es nil, Get responde las preferencias del user_id pedido
	err     error
	calls   int
	gotUser string
	gotIn   inbound.SettingsInput
}

func (f *fakeSettings) Get(_ context.Context, userID string) (settings.Settings, error) {
	f.calls++
	f.gotUser = userID
	if f.byUser != nil {
		return f.byUser[userID], f.err
	}
	return f.st, f.err
}

func (f *fakeSettings) Save(_ context.Context, userID string, in inbound.SettingsInput) (settings.Settings, error) {
	f.calls++
	f.gotUser, f.gotIn = userID, in
	return f.st, f.err
}

// settingsContract es una petición a las preferencias. La respuesta siempre se valida contra el spec; la petición, salvo que sea inválida a propósito.
type settingsContract struct {
	name       string
	method     string
	body       string
	fake       *fakeSettings
	invalidReq bool
	wantStatus int
	wantProb   string
	check      func(*testing.T, *fakeSettings, string)
}

// fullSettingsBody es la respuesta de las preferencias de settingsFull, campo por campo.
func fullSettingsBody() settingsBody {
	seg := kanbanSegmentID
	return settingsBody{DefaultSegmentID: &seg, WeeklyReview: &weeklyReviewBody{Weekday: 1, Time: "18:30"}, MonthlyReview: &monthlyReviewBody{Kind: "last_weekday", Weekday: intPtr(6), Time: "10:00"}, NotebookLMURL: ptrString(notebookURL), MaxSecondaries: 4, ReviewHistoryWeeks: 20}
}

func ptrString(s string) *string { return &s }

// fullMonthlyReview es la Revisión mensual de settingsFull: el último sábado a las 10:00.
func fullMonthlyReview() *settings.MonthlyReview {
	return &settings.MonthlyReview{Kind: settings.MonthlyKindLastWeekday, Weekday: weekdayPtr(time.Saturday), Time: "10:00"}
}

// fullSettings son las preferencias que devuelve el caso de uso para settingsFull.
func fullSettings() settings.Settings {
	seg := kanbanSegmentID
	return settings.Settings{DefaultSegmentID: &seg, WeeklyReview: &settings.WeeklyReview{Weekday: time.Monday, Time: "18:30"}, MonthlyReview: fullMonthlyReview(), NotebookLMURL: ptrString(notebookURL), MaxSecondaries: 4, ReviewHistoryWeeks: 20}
}

// checkFullSettingsBody exige que la respuesta traiga las preferencias de settingsFull.
func checkFullSettingsBody(t *testing.T, _ *fakeSettings, body string) {
	t.Helper()
	var got settingsBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if want := fullSettingsBody(); !reflect.DeepEqual(got, want) {
		t.Fatalf("preferencias = %+v, want %+v", got, want)
	}
}

// checkEmptySettingsBody exige las cuatro preferencias en null, no ausentes, y el máximo por defecto: el cliente las lee siempre.
func checkEmptySettingsBody(t *testing.T, _ *fakeSettings, body string) {
	t.Helper()
	if strings.TrimSpace(body) != settingsEmptyResponse {
		t.Fatalf("body = %s, want %s", body, settingsEmptyResponse)
	}
}

// checkSettingsInput exige que el caso de uso reciba el user_id del token y las preferencias del cuerpo, sin recortar el enlace.
func checkSettingsInput(t *testing.T, f *fakeSettings, _ string) {
	t.Helper()
	seg, four := kanbanSegmentID, 4
	twenty := 20
	want := inbound.SettingsInput{DefaultSegmentID: &seg, WeeklyReview: &settings.WeeklyReview{Weekday: time.Monday, Time: "18:30"}, MonthlyReview: fullMonthlyReview(), SetMonthlyReview: true, NotebookLMURL: "  " + notebookURL + "  ", MaxSecondaries: &four, ReviewHistoryWeeks: &twenty}
	if f.gotUser != "user-1" || !reflect.DeepEqual(f.gotIn, want) {
		t.Fatalf("user = %q, entrada = %+v; want user-1 y %+v", f.gotUser, f.gotIn, want)
	}
}

// checkEmptySettingsInput exige que el vacío llegue como nil en las cuatro preferencias, sin max_secondaries y con SetMonthlyReview en false: el caso de uso conserva lo guardado.
func checkEmptySettingsInput(t *testing.T, f *fakeSettings, _ string) {
	t.Helper()
	if f.gotIn.DefaultSegmentID != nil || f.gotIn.WeeklyReview != nil || f.gotIn.MonthlyReview != nil || f.gotIn.SetMonthlyReview || f.gotIn.NotebookLMURL != "" || f.gotIn.MaxSecondaries != nil || f.gotIn.ReviewHistoryWeeks != nil {
		t.Fatalf("entrada = %+v, want vacía", f.gotIn)
	}
}

// checkSettingsFieldError exige que el 422 señale un solo campo: sin eso el cliente no sabe qué corregir.
func checkSettingsFieldError(field string) func(*testing.T, *fakeSettings, string) {
	return func(t *testing.T, _ *fakeSettings, body string) {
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

// wantsNoSettingsCall exige que la petición no llegue al caso de uso: el borde la rechaza.
func wantsNoSettingsCall(t *testing.T, f *fakeSettings, _ string) {
	t.Helper()
	if f.calls != 0 {
		t.Fatalf("llegó al caso de uso %d veces, want 0", f.calls)
	}
}

// putMonthly arma un PUT sin otras preferencias y con monthly_review tal cual (el texto JSON de m).
func putMonthly(m string) string {
	return `{"default_segment_id":null,"weekly_review":null,"monthly_review":` + m + `,"notebooklm_url":null}`
}

// monthlyResponse es lo que responde la API cuando solo hay una Revisión mensual guardada (m es su texto JSON).
func monthlyResponse(m string) string {
	return `{"default_segment_id":null,"weekly_review":null,"monthly_review":` + m + `,"notebooklm_url":null,"max_secondaries":5,"review_history_weeks":6}`
}

func monthlySettings(m *settings.MonthlyReview) settings.Settings {
	return settings.Settings{MonthlyReview: m, MaxSecondaries: settings.DefaultMaxSecondaries, ReviewHistoryWeeks: 6}
}

func intPtr(n int) *int { return &n }

func weekdayPtr(d time.Weekday) *time.Weekday { return &d }

// checkMonthly exige la respuesta exacta y que el caso de uso reciba la Revisión mensual pedida: set es si el cuerpo trajo el campo, y want nil con set es el null que la borra.
func checkMonthly(wantBody string, want *settings.MonthlyReview, set bool) func(*testing.T, *fakeSettings, string) {
	return func(t *testing.T, f *fakeSettings, body string) {
		t.Helper()
		if strings.TrimSpace(body) != wantBody {
			t.Fatalf("body = %s, want %s", body, wantBody)
		}
		if f.gotIn.SetMonthlyReview != set || !reflect.DeepEqual(f.gotIn.MonthlyReview, want) {
			t.Fatalf("entrada = %+v / %v, want %+v / %v", f.gotIn.MonthlyReview, f.gotIn.SetMonthlyReview, want, set)
		}
	}
}

// checkMonthlyField exige un 422 en field que no llega al caso de uso.
func checkMonthlyField(field string) func(*testing.T, *fakeSettings, string) {
	return func(t *testing.T, f *fakeSettings, body string) {
		t.Helper()
		checkSettingsFieldError(field)(t, f, body)
		wantsNoSettingsCall(t, f, body)
	}
}

// monthlyContractCases son los casos de monthly_review (RN-58): las tres formas válidas, null, ausente, los 422 y el 400 de una clave desconocida. Cada 422 con error del dominio lo inyecta el fake; los que el borde corta solos no llegan al caso de uso.
func monthlyContractCases() []settingsContract {
	day := &settings.MonthlyReview{Kind: settings.MonthlyKindDay, Day: intPtr(28), Time: "09:00"}
	sunday := &settings.MonthlyReview{Kind: settings.MonthlyKindLastWeekday, Weekday: weekdayPtr(time.Sunday), Time: "10:00"}
	last := &settings.MonthlyReview{Kind: settings.MonthlyKindLastDay, Time: "23:59"}
	const (
		dayJSON    = `{"kind":"day","day":28,"time":"09:00"}`
		sundayJSON = `{"kind":"last_weekday","weekday":0,"time":"10:00"}`
		lastJSON   = `{"kind":"last_day","time":"23:59"}`
	)
	cases := []settingsContract{
		{name: "mensual obtener 200 con day", method: http.MethodGet, fake: &fakeSettings{st: monthlySettings(day)}, wantStatus: 200, check: checkMonthly(monthlyResponse(dayJSON), nil, false)},
		{name: "mensual obtener 200 con last_weekday domingo", method: http.MethodGet, fake: &fakeSettings{st: monthlySettings(sunday)}, wantStatus: 200, check: checkMonthly(monthlyResponse(sundayJSON), nil, false)},
		{name: "mensual obtener 200 con last_day", method: http.MethodGet, fake: &fakeSettings{st: monthlySettings(last)}, wantStatus: 200, check: checkMonthly(monthlyResponse(lastJSON), nil, false)},
		{name: "mensual guardar 200 day", method: http.MethodPut, body: putMonthly(dayJSON), fake: &fakeSettings{st: monthlySettings(day)}, wantStatus: 200, check: checkMonthly(monthlyResponse(dayJSON), day, true)},
		{name: "mensual guardar 200 last_weekday domingo", method: http.MethodPut, body: putMonthly(sundayJSON), fake: &fakeSettings{st: monthlySettings(sunday)}, wantStatus: 200, check: checkMonthly(monthlyResponse(sundayJSON), sunday, true)},
		{name: "mensual guardar 200 last_day", method: http.MethodPut, body: putMonthly(lastJSON), fake: &fakeSettings{st: monthlySettings(last)}, wantStatus: 200, check: checkMonthly(monthlyResponse(lastJSON), last, true)},
		{name: "mensual guardar 200 null la borra", method: http.MethodPut, body: putMonthly("null"), fake: &fakeSettings{st: monthlySettings(nil)}, wantStatus: 200, check: checkMonthly(monthlyResponse("null"), nil, true)},
		// Un null en un campo que no es del tipo se toma como ausente: el spec lo rechaza (additionalProperties), pero el borde lo acepta. Se fija para que un cambio de esto sea a propósito.
		{name: "mensual guardar 200 null en un campo de otro tipo es ausente", method: http.MethodPut, body: putMonthly(`{"kind":"last_day","day":null,"weekday":null,"time":"23:59"}`), fake: &fakeSettings{st: monthlySettings(last)}, invalidReq: true, wantStatus: 200, check: checkMonthly(monthlyResponse(lastJSON), last, true)},
		{name: "mensual guardar 200 ausente la conserva", method: http.MethodPut, body: settingsEmpty, fake: &fakeSettings{st: monthlySettings(day)}, wantStatus: 200, check: checkMonthly(monthlyResponse(dayJSON), nil, false)},
	}
	// Los que valida el dominio: el borde arma la entrada y el fake devuelve el error que daría el caso de uso.
	domain := []struct {
		name, body, field string
		err               error
	}{
		{"tipo desconocido", `{"kind":"first_monday","weekday":1,"time":"09:00"}`, "monthly_review.kind", settings.ErrInvalidMonthlyKind},
		{"sin tipo", `{"day":5,"time":"09:00"}`, "monthly_review.kind", settings.ErrInvalidMonthlyKind},
		{"day 0", `{"kind":"day","day":0,"time":"09:00"}`, "monthly_review.day", settings.ErrInvalidMonthlyDay},
		{"day 29", `{"kind":"day","day":29,"time":"09:00"}`, "monthly_review.day", settings.ErrInvalidMonthlyDay},
		{"day sin día", `{"kind":"day","time":"09:00"}`, "monthly_review.day", settings.ErrInvalidMonthlyDay},
		{"weekday 7", `{"kind":"last_weekday","weekday":7,"time":"09:00"}`, "monthly_review.weekday", settings.ErrInvalidMonthlyWeekday},
		{"weekday negativo", `{"kind":"last_weekday","weekday":-1,"time":"09:00"}`, "monthly_review.weekday", settings.ErrInvalidMonthlyWeekday},
		{"last_weekday sin weekday", `{"kind":"last_weekday","time":"09:00"}`, "monthly_review.weekday", settings.ErrInvalidMonthlyWeekday},
		{"hora 24:00", `{"kind":"last_day","time":"24:00"}`, "monthly_review.time", settings.ErrInvalidMonthlyTime},
		{"sin hora", `{"kind":"last_day"}`, "monthly_review.time", settings.ErrInvalidMonthlyTime},
		{"last_day con day de más", `{"kind":"last_day","day":5,"time":"09:00"}`, "monthly_review", settings.ErrInvalidMonthlyReview},
		{"last_day con weekday de más", `{"kind":"last_day","weekday":1,"time":"09:00"}`, "monthly_review", settings.ErrInvalidMonthlyReview},
		{"day con weekday de más", `{"kind":"day","day":5,"weekday":1,"time":"09:00"}`, "monthly_review", settings.ErrInvalidMonthlyReview},
		{"last_weekday con day de más", `{"kind":"last_weekday","day":5,"weekday":1,"time":"09:00"}`, "monthly_review", settings.ErrInvalidMonthlyReview},
	}
	for _, d := range domain {
		cases = append(cases, settingsContract{name: "mensual guardar 422 " + d.name, method: http.MethodPut, body: putMonthly(d.body), fake: &fakeSettings{err: d.err}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkSettingsFieldError(d.field)})
	}
	// Los que el borde corta solo: tipo de JSON equivocado o algo que no es un objeto. Ninguno llega al caso de uso.
	edge := []struct{ name, body, field string }{
		{"day decimal", `{"kind":"day","day":1.5,"time":"09:00"}`, "monthly_review.day"},
		{"day texto", `{"kind":"day","day":"5","time":"09:00"}`, "monthly_review.day"},
		{"weekday texto", `{"kind":"last_weekday","weekday":"lunes","time":"09:00"}`, "monthly_review.weekday"},
		{"tipo numérico", `{"kind":5,"time":"09:00"}`, "monthly_review.kind"},
		{"hora numérica", `{"kind":"last_day","time":930}`, "monthly_review.time"},
		{"texto en vez de objeto", `"último sábado"`, "monthly_review"},
		{"lista en vez de objeto", `[]`, "monthly_review"},
	}
	for _, e := range edge {
		cases = append(cases, settingsContract{name: "mensual guardar 422 " + e.name, method: http.MethodPut, body: putMonthly(e.body), fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkMonthlyField(e.field)})
	}
	// Una clave desconocida es 400, como en weekly_review y en el nivel de arriba: el spec la rechaza (#217).
	cases = append(cases, settingsContract{name: "mensual guardar 400 clave desconocida", method: http.MethodPut, body: putMonthly(`{"kind":"last_day","time":"09:00","zona":"Buenos Aires"}`), fake: &fakeSettings{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400, check: wantsNoSettingsCall})
	return cases
}

func TestContractSettings(t *testing.T) {
	t.Parallel()
	_, router := loadSpec(t)
	ctx := context.Background()

	tests := []settingsContract{
		{name: "obtener 200", method: http.MethodGet, fake: &fakeSettings{st: fullSettings()}, wantStatus: 200, check: checkFullSettingsBody},
		// Sin nada guardado, las cuatro en null.
		{name: "obtener 200 sin preferencias", method: http.MethodGet, fake: &fakeSettings{st: settings.Settings{MaxSecondaries: settings.DefaultMaxSecondaries, ReviewHistoryWeeks: 6}}, wantStatus: 200, check: checkEmptySettingsBody},
		{name: "guardar 200", method: http.MethodPut, body: settingsFull, fake: &fakeSettings{st: fullSettings()}, wantStatus: 200, check: func(t *testing.T, f *fakeSettings, body string) {
			checkFullSettingsBody(t, f, body)
			checkSettingsInput(t, f, body)
		}},
		{name: "guardar 200 vacío borra todo", method: http.MethodPut, body: settingsEmpty, fake: &fakeSettings{st: settings.Settings{MaxSecondaries: settings.DefaultMaxSecondaries, ReviewHistoryWeeks: 6}}, wantStatus: 200, check: func(t *testing.T, f *fakeSettings, body string) {
			checkEmptySettingsBody(t, f, body)
			checkEmptySettingsInput(t, f, body)
		}},
		{name: "historial decimal", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":null,"notebooklm_url":null,"review_history_weeks":1.5}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkSettingsFieldError("review_history_weeks")},
		{name: "historial fuera de rango", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":null,"notebooklm_url":null,"review_history_weeks":21}`, fake: &fakeSettings{err: settings.ErrInvalidReviewHistoryWeeks}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkSettingsFieldError("review_history_weeks")},
		{name: "guardar 422 max_secondaries no es entero", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":null,"notebooklm_url":null,"max_secondaries":"cinco"}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("max_secondaries")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		{name: "guardar 422 max_secondaries null", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":null,"notebooklm_url":null,"max_secondaries":null}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("max_secondaries")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		{name: "guardar 422 max_secondaries fuera de 0 a 25", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":null,"notebooklm_url":null,"max_secondaries":26}`, fake: &fakeSettings{err: settings.ErrInvalidMaxSecondaries}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkSettingsFieldError("max_secondaries")},
		{name: "guardar 422 plan de hoy o de mañana con más secundarias que el máximo", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":null,"notebooklm_url":null,"max_secondaries":1}`, fake: &fakeSettings{err: settings.ErrPlanExceedsMaxSecondaries}, wantProb: "plan-exceeds-max-secondaries", wantStatus: 422},
		{name: "guardar 404 segmento ajeno o inexistente", method: http.MethodPut, body: settingsFull, fake: &fakeSettings{err: settings.ErrSegmentNotFound}, wantProb: "segment-not-found", wantStatus: 404},
		{name: "guardar 422 default_segment_id no es uuid", method: http.MethodPut, body: `{"default_segment_id":"abc","weekly_review":null,"notebooklm_url":null}`, fake: &fakeSettings{}, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("default_segment_id")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		{name: "guardar 422 falta default_segment_id", method: http.MethodPut, body: `{"weekly_review":null,"notebooklm_url":null}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("default_segment_id")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		{name: "guardar 422 falta weekly_review", method: http.MethodPut, body: `{"default_segment_id":null,"notebooklm_url":null}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("weekly_review")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		{name: "guardar 422 weekly_review sin día", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":{"time":"18:30"},"notebooklm_url":null}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("weekly_review")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		{name: "guardar 422 weekly_review sin hora", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":{"weekday":1},"notebooklm_url":null}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("weekly_review")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		{name: "guardar 422 weekly_review no es objeto", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":"lunes","notebooklm_url":null}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("weekly_review")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		// Una clave de más dentro de weekly_review es 400, igual que en el nivel de arriba: el spec la rechaza (additionalProperties).
		{name: "guardar 400 clave de más en weekly_review", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":{"weekday":1,"time":"18:30","zona":"Buenos Aires"},"notebooklm_url":null}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400, check: wantsNoSettingsCall},
		{name: "guardar 422 falta notebooklm_url", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":null}`, fake: &fakeSettings{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeSettings, body string) {
			checkSettingsFieldError("notebooklm_url")(t, f, body)
			wantsNoSettingsCall(t, f, body)
		}},
		{name: "guardar 422 día fuera de rango", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":{"weekday":7,"time":"18:30"},"notebooklm_url":null}`, fake: &fakeSettings{err: settings.ErrInvalidWeekday}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkSettingsFieldError("weekly_review.weekday")},
		{name: "guardar 422 hora inválida", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":{"weekday":1,"time":"24:00"},"notebooklm_url":null}`, fake: &fakeSettings{err: settings.ErrInvalidReviewTime}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkSettingsFieldError("weekly_review.time")},
		{name: "guardar 422 enlace http", method: http.MethodPut, body: `{"default_segment_id":null,"weekly_review":null,"notebooklm_url":"http://notebooklm.google.com"}`, fake: &fakeSettings{err: settings.ErrInvalidNotebookLMURL}, wantProb: "validation-error", wantStatus: 422, check: checkSettingsFieldError("notebooklm_url")},
		{name: "guardar 400 JSON malformado", method: http.MethodPut, body: `{"default_segment_id":`, fake: &fakeSettings{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400, check: wantsNoSettingsCall},
		{name: "guardar 500 error inesperado", method: http.MethodPut, body: settingsFull, fake: &fakeSettings{err: errBoom}, wantProb: "internal-error", wantStatus: 500},
	}
	tests = append(tests, monthlyContractCases()...)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(testDeps(RouterDeps{Settings: tt.fake}))
			ctype := ""
			if tt.method == http.MethodPut {
				ctype = validJSON
			}
			rec := do(h, tt.method, settingsPath, ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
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
			reqIn := httptest.NewRequest(tt.method, settingsPath, strings.NewReader(tt.body))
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

// GET /settings devuelve solo las preferencias de quien firma el token: dos cuentas con preferencias distintas no se mezclan (RN-19).
func TestSettingsGetReturnsOnlyOwner(t *testing.T) {
	t.Parallel()
	seg := "0190a5d4-0000-7000-8000-000000000009"
	fake := &fakeSettings{byUser: map[string]settings.Settings{
		"user-1": {NotebookLMURL: ptrString(notebookURL), ReviewHistoryWeeks: 1},
		"user-2": {DefaultSegmentID: &seg, ReviewHistoryWeeks: 20},
	}}
	h := NewRouter(testDeps(RouterDeps{Settings: fake}))
	tests := []struct {
		name, token, owner string
		want               settingsBody
	}{
		{name: "token de user-1", token: bearerGood, owner: "user-1", want: settingsBody{NotebookLMURL: ptrString(notebookURL), ReviewHistoryWeeks: 1}},
		{name: "token de user-2", token: "Bearer otro", owner: "user-2", want: settingsBody{DefaultSegmentID: &seg, ReviewHistoryWeeks: 20}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(h, http.MethodGet, settingsPath, "", "", nil, map[string]string{"Authorization": tt.token})
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (%s), want 200", rec.Code, rec.Body.String())
			}
			var got settingsBody
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("body no decodifica: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("preferencias = %+v, want %+v", got, tt.want)
			}
			if fake.gotUser != tt.owner {
				t.Fatalf("user_id del caso de uso = %q, want %q", fake.gotUser, tt.owner)
			}
		})
	}
}

// Las dos rutas de preferencias exigen JWT: sin token o con token inválido no llega al caso de uso.
func TestSettingsRequireAuth(t *testing.T) {
	t.Parallel()
	routes := []struct{ method, body string }{
		{http.MethodGet, ""},
		{http.MethodPut, settingsEmpty},
	}
	for _, rt := range routes {
		for _, hdr := range []map[string]string{nil, {"Authorization": "Bearer firma-mala"}} {
			fake := &fakeSettings{}
			h := NewRouter(testDeps(RouterDeps{Settings: fake}))
			rec := do(h, rt.method, settingsPath, validJSON, rt.body, nil, hdr)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s sin token válido: status = %d, want 401", rt.method, rec.Code)
			}
			if rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("%s: falta WWW-Authenticate", rt.method)
			}
			if fake.calls != 0 {
				t.Fatalf("%s llegó al caso de uso sin auth", rt.method)
			}
		}
	}
}
