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

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

const (
	reviewsPath = "/api/v1/weekly-reviews"
	reviewWeek  = "2026-12-14"
	reviewPath  = reviewsPath + "/" + reviewWeek
	// reviewChecklistJSON alterna true y false en los pasos vecinos: un campo mal mapeado falla.
	reviewChecklistJSON = `{"inbox_empty":true,"projects_next_action":false,"waiting_reviewed":true,"reminders_reviewed":false,"paused_reviewed":true,"notes_placed":false,"goals_reviewed":true,"goals_have_actions":true}`
	// reviewFull trae dos metas, la primera con espacios en los extremos para ver que se mandan sin recortar (las recorta el caso de uso).
	reviewFull  = `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"  Terminar el informe  ","progress":40},{"title":"Salir a correr","progress":0}]}`
	reviewEmpty = `{"checklist":{"inbox_empty":false,"projects_next_action":false,"waiting_reviewed":false,"reminders_reviewed":false,"paused_reviewed":false,"notes_placed":false,"goals_reviewed":false,"goals_have_actions":false},"goals":[]}`

	goalUUID   = "11111111-1111-4111-8111-111111111111"
	actionUUID = "22222222-2222-4222-8222-222222222222"
	areaUUID   = "33333333-3333-4333-8333-333333333333"
	objUUID    = "44444444-4444-4444-8444-444444444444"
	// reviewLinked manda una meta existente con sus vínculos (ids en mayúsculas, que el borde canonicaliza) y una nueva con id null y listas en null.
	reviewLinked = `{"checklist":` + reviewChecklistJSON + `,"goals":[{"id":"` + goalUUID + `","title":"a","progress":1,"action_ids":["` + actionUUID + `","no-uuid"],"area_ids":["` + areaUUID + `"],"goal_ids":["` + objUUID + `"]},{"id":null,"title":"b","progress":2,"action_ids":null,"area_ids":null,"goal_ids":null}]}`
)

// reviewGoalJSON arma el cuerpo con una sola meta con esos campos de más.
func reviewGoalJSON(extra string) string {
	return `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"a","progress":1,` + extra + `}]}`
}

// fakeWeeklyReviews graba lo que recibe y devuelve lo configurado.
type fakeWeeklyReviews struct {
	list   inbound.WeeklyReviewList
	review weeklyreview.Review
	err    error

	calls       int
	currentOnly bool
	gotUser     string
	gotWeek     string
	gotIn       inbound.WeeklyReviewInput
}

func (f *fakeWeeklyReviews) List(_ context.Context, userID string, currentOnly bool) (inbound.WeeklyReviewList, error) {
	f.calls++
	f.currentOnly = currentOnly
	f.gotUser = userID
	return f.list, f.err
}

func (f *fakeWeeklyReviews) Put(_ context.Context, userID, weekStart string, in inbound.WeeklyReviewInput) (weeklyreview.Review, error) {
	f.calls++
	f.gotUser, f.gotWeek, f.gotIn = userID, weekStart, in
	return f.review, f.err
}

// weeklyReviewContract es una petición a la revisión semanal. La respuesta siempre se valida contra el spec; la petición, salvo que sea inválida a propósito.
type weeklyReviewContract struct {
	name       string
	method     string
	path       string
	body       string
	fake       *fakeWeeklyReviews
	invalidReq bool
	wantStatus int
	wantProb   string
	check      func(*testing.T, *fakeWeeklyReviews, string)
}

// fullChecklist son los pasos de reviewChecklistJSON.
var fullChecklist = weeklyreview.Checklist{InboxEmpty: true, WaitingReviewed: true, RemindersReviewed: new(false), PausedReviewed: true, NotesPlaced: new(false), GoalsReviewed: true, GoalsHaveActions: new(true)}

// fullReview es la revisión que devuelve el caso de uso para reviewFull: los títulos ya recortados.
func fullReview() weeklyreview.Review {
	return weeklyreview.Review{WeekStart: reviewWeek, Checklist: fullChecklist, Goals: []weeklyreview.Goal{
		{ID: goalUUID, Title: "Terminar el informe", Progress: 40, Actions: []weeklyreview.GoalAction{{ID: actionUUID, Title: "Escribir", ProjectTitle: new("Informe anual"), Done: true}, {ID: objUUID, Title: "Revisar"}}, AreaIDs: []string{areaUUID}, GoalIDs: []string{objUUID}},
		{ID: areaUUID, Title: "Salir a correr"},
	}}
}

// fullReviewBody es la respuesta esperada para fullReview, campo por campo.
func fullReviewBody() reviewBody {
	return reviewBody{
		WeekStart: reviewWeek,
		Checklist: reviewChecklistBody{InboxEmpty: true, WaitingReviewed: true, RemindersReviewed: new(false), PausedReviewed: true, NotesPlaced: new(false), GoalsReviewed: true, GoalsHaveActions: new(true)},
		Goals: []reviewGoalBody{
			{ID: goalUUID, Title: "Terminar el informe", Progress: 40, Actions: []reviewActionBody{{ID: actionUUID, Title: "Escribir", ProjectTitle: new("Informe anual"), Done: true}, {ID: objUUID, Title: "Revisar"}}, ActionsDone: 1, ActionsTotal: 2, AreaIDs: []string{areaUUID}, GoalIDs: []string{objUUID}},
			{ID: areaUUID, Title: "Salir a correr", Actions: []reviewActionBody{}, AreaIDs: []string{}, GoalIDs: []string{}},
		},
	}
}

// checkFullReviewBody exige que el PUT responda la revisión guardada.
func checkFullReviewBody(t *testing.T, _ *fakeWeeklyReviews, body string) {
	t.Helper()
	var got reviewBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if want := fullReviewBody(); !reflect.DeepEqual(got, want) {
		t.Fatalf("revisión = %+v, want %+v", got, want)
	}
}

// checkReviewListBody exige las dos semanas editables y las revisiones en el orden del caso de uso, la más reciente primero.
func checkReviewListBody(t *testing.T, _ *fakeWeeklyReviews, body string) {
	t.Helper()
	var got reviewListBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	older := reviewBody{WeekStart: "2026-12-07", Goals: []reviewGoalBody{}}
	want := reviewListBody{CurrentWeekStart: "2026-12-07", NextWeekStart: reviewWeek, Reviews: []reviewBody{fullReviewBody(), older}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("lista = %+v, want %+v", got, want)
	}
}

// listWithReviews devuelve dos revisiones: la próxima semana con metas y la actual sin ninguna (goals nil en el dominio).
func listWithReviews() inbound.WeeklyReviewList {
	return inbound.WeeklyReviewList{
		CurrentWeekStart: "2026-12-07",
		NextWeekStart:    reviewWeek,
		Reviews:          []weeklyreview.Review{fullReview(), {WeekStart: "2026-12-07"}},
	}
}

// checkEmptyReviewList exige reviews en [], no null: el cliente lo recorre siempre.
func checkEmptyReviewList(t *testing.T, _ *fakeWeeklyReviews, body string) {
	t.Helper()
	const want = `{"current_week_start":"2026-12-07","next_week_start":"2026-12-14","reviews":[]}`
	if strings.TrimSpace(body) != want {
		t.Fatalf("body = %s, want %s", body, want)
	}
}

// checkReviewInput exige que el caso de uso reciba el user_id del token, la semana de la ruta y el cuerpo sin recortar los títulos.
func checkReviewInput(t *testing.T, f *fakeWeeklyReviews, _ string) {
	t.Helper()
	want := inbound.WeeklyReviewInput{Checklist: fullChecklist, Goals: []weeklyreview.Goal{{Title: "  Terminar el informe  ", Progress: 40, Actions: []weeklyreview.GoalAction{}}, {Title: "Salir a correr", Actions: []weeklyreview.GoalAction{}}}}
	if f.gotUser != "user-1" || f.gotWeek != reviewWeek || !reflect.DeepEqual(f.gotIn, want) {
		t.Fatalf("user = %q, semana = %q, entrada = %+v; want user-1, %s y %+v", f.gotUser, f.gotWeek, f.gotIn, reviewWeek, want)
	}
}

// checkEmptyReviewInput exige que la revisión vacía llegue con los ocho pasos sin tildar y sin metas.
func checkEmptyReviewInput(t *testing.T, f *fakeWeeklyReviews, _ string) {
	t.Helper()
	if !reflect.DeepEqual(f.gotIn.Checklist, weeklyreview.Checklist{RemindersReviewed: new(false), NotesPlaced: new(false), GoalsHaveActions: new(false)}) || len(f.gotIn.Goals) != 0 {
		t.Fatalf("entrada = %+v, want vacía", f.gotIn)
	}
}

// checkReviewFieldErrors exige que el 422 señale exactamente esos campos: sin eso el cliente no sabe qué corregir.
func checkReviewFieldErrors(fields ...string) func(*testing.T, *fakeWeeklyReviews, string) {
	return func(t *testing.T, _ *fakeWeeklyReviews, body string) {
		t.Helper()
		var got struct {
			Errors []fieldError `json:"errors"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("body no decodifica: %v", err)
		}
		names := []string{}
		for _, e := range got.Errors {
			names = append(names, e.Field)
		}
		if !reflect.DeepEqual(names, fields) {
			t.Fatalf("errors = %v, want %v", names, fields)
		}
	}
}

// wantsNoReviewCall exige que la petición no llegue al caso de uso: el borde la rechaza.
func wantsNoReviewCall(t *testing.T, f *fakeWeeklyReviews, _ string) {
	t.Helper()
	if f.calls != 0 {
		t.Fatalf("llegó al caso de uso %d veces, want 0", f.calls)
	}
}

// rejectedAtEdge es un 422 que el borde decide: señala esos campos y no llega al caso de uso.
func rejectedAtEdge(fields ...string) func(*testing.T, *fakeWeeklyReviews, string) {
	return func(t *testing.T, f *fakeWeeklyReviews, body string) {
		checkReviewFieldErrors(fields...)(t, f, body)
		wantsNoReviewCall(t, f, body)
	}
}

func TestContractWeeklyReviews(t *testing.T) {
	t.Parallel()
	_, router := loadSpec(t)
	ctx := context.Background()

	tests := []weeklyReviewContract{
		{name: "solo la actual", method: http.MethodGet, path: reviewsPath + "?scope=current", fake: &fakeWeeklyReviews{list: inbound.WeeklyReviewList{CurrentWeekStart: "2026-12-07", NextWeekStart: reviewWeek}}, wantStatus: 200, check: func(t *testing.T, f *fakeWeeklyReviews, body string) {
			if !f.currentOnly {
				t.Fatal("se pidió también el historial")
			}
		}},
		{name: "alcance inválido", method: http.MethodGet, path: reviewsPath + "?scope=all", fake: &fakeWeeklyReviews{}, invalidReq: true, wantStatus: 422, wantProb: "validation-error", check: wantsNoReviewCall},
		{name: "listar 200", method: http.MethodGet, path: reviewsPath, fake: &fakeWeeklyReviews{list: listWithReviews()}, wantStatus: 200, check: func(t *testing.T, f *fakeWeeklyReviews, body string) {
			checkReviewListBody(t, f, body)
			if f.gotUser != "user-1" {
				t.Fatalf("user = %q, want user-1", f.gotUser)
			}
		}},
		// Sin revisiones guardadas: reviews en [] y las dos semanas igual.
		{name: "listar 200 sin revisiones", method: http.MethodGet, path: reviewsPath, fake: &fakeWeeklyReviews{list: inbound.WeeklyReviewList{CurrentWeekStart: "2026-12-07", NextWeekStart: reviewWeek}}, wantStatus: 200, check: checkEmptyReviewList},
		{name: "listar 404 usuario sin fila", method: http.MethodGet, path: reviewsPath, fake: &fakeWeeklyReviews{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "listar 500 error inesperado", method: http.MethodGet, path: reviewsPath, fake: &fakeWeeklyReviews{err: errBoom}, wantProb: "internal-error", wantStatus: 500},
		{name: "guardar 200", method: http.MethodPut, path: reviewPath, body: reviewFull, fake: &fakeWeeklyReviews{review: fullReview()}, wantStatus: 200, check: func(t *testing.T, f *fakeWeeklyReviews, body string) {
			checkFullReviewBody(t, f, body)
			checkReviewInput(t, f, body)
		}},
		// Sin metas: goals en [] en el cuerpo y en la respuesta (el spec no admite null).
		{name: "guardar 200 sin metas", method: http.MethodPut, path: reviewPath, body: reviewEmpty, fake: &fakeWeeklyReviews{review: weeklyreview.Review{WeekStart: reviewWeek}}, wantStatus: 200, check: func(t *testing.T, f *fakeWeeklyReviews, body string) {
			checkEmptyReviewInput(t, f, body)
			if !strings.Contains(body, `"goals":[]`) {
				t.Fatalf("body = %s, want goals en []", body)
			}
		}},
		// Listas ausentes o en null son vacías; un id de lista que no es uuid llega como "" y lo rechaza el caso de uso.
		{name: "guardar 200 con vínculos", method: http.MethodPut, path: reviewPath, body: reviewLinked, fake: &fakeWeeklyReviews{review: fullReview()}, wantStatus: 200, check: func(t *testing.T, f *fakeWeeklyReviews, _ string) {
			want := []weeklyreview.Goal{
				{ID: goalUUID, Title: "a", Progress: 1, Actions: []weeklyreview.GoalAction{{ID: actionUUID}, {ID: ""}}, AreaIDs: []string{areaUUID}, GoalIDs: []string{objUUID}},
				{Title: "b", Progress: 2, Actions: []weeklyreview.GoalAction{}},
			}
			if !reflect.DeepEqual(f.gotIn.Goals, want) {
				t.Fatalf("metas = %#v, want %#v", f.gotIn.Goals, want)
			}
		}},
		{name: "guardar 422 id de meta mal formado", method: http.MethodPut, path: reviewPath, body: reviewGoalJSON(`"id":"meta-1"`), fake: &fakeWeeklyReviews{}, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("goals.id")},
		{name: "guardar 422 id de meta vacío", method: http.MethodPut, path: reviewPath, body: reviewGoalJSON(`"id":""`), fake: &fakeWeeklyReviews{}, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("goals.id")},
		{name: "guardar 422 id de meta ajeno", method: http.MethodPut, path: reviewPath, body: reviewGoalJSON(`"id":"` + goalUUID + `"`), fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidGoalID}, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals.id")},
		{name: "guardar 422 acciones inválidas", method: http.MethodPut, path: reviewPath, body: reviewGoalJSON(`"action_ids":["` + actionUUID + `"]`), fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidGoalActions}, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals.action_ids")},
		{name: "guardar 422 áreas inválidas", method: http.MethodPut, path: reviewPath, body: reviewGoalJSON(`"area_ids":["` + areaUUID + `"]`), fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidGoalAreas}, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals.area_ids")},
		{name: "guardar 422 objetivos inválidos", method: http.MethodPut, path: reviewPath, body: reviewGoalJSON(`"goal_ids":["` + objUUID + `"]`), fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidGoalObjectives}, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals.goal_ids")},
		{name: "guardar 404 usuario sin fila", method: http.MethodPut, path: reviewPath, body: reviewFull, fake: &fakeWeeklyReviews{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		// La semana pasada o dos adelante: el caso de uso la rechaza (RN-49).
		{name: "guardar 422 semana no editable", method: http.MethodPut, path: reviewPath, body: reviewFull, fake: &fakeWeeklyReviews{err: weeklyreview.ErrWeekNotEditable}, wantProb: "week-not-editable", wantStatus: 422},
		// kin-openapi sí valida format date en la ruta: el spec ya rechaza la fecha y el servidor responde 422 igual.
		{name: "guardar 422 semana inválida", method: http.MethodPut, path: reviewsPath + "/2026-02-30", body: reviewFull, fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidWeekStart}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("week_start")},
		// Cuatro metas no cumplen maxItems 3 del spec: el servidor también lo rechaza.
		{name: "guardar 422 más de tres metas", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"a","progress":0},{"title":"b","progress":0},{"title":"c","progress":0},{"title":"d","progress":0}]}`, fake: &fakeWeeklyReviews{err: weeklyreview.ErrTooManyGoals}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals")},
		// Título solo de espacios: el spec no lo marca (minLength 1), lo decide el caso de uso.
		{name: "guardar 422 título vacío al recortar", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"   ","progress":10}]}`, fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidGoalTitle}, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals.title")},
		{name: "guardar 422 título de más de 200 caracteres", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"` + strings.Repeat("a", 201) + `","progress":10}]}`, fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidGoalTitle}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals.title")},
		{name: "guardar 422 avance mayor a 100", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"a","progress":101}]}`, fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidProgress}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals.progress")},
		{name: "guardar 422 avance negativo", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"a","progress":-1}]}`, fake: &fakeWeeklyReviews{err: weeklyreview.ErrInvalidProgress}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: checkReviewFieldErrors("goals.progress")},
		// El PUT es la revisión completa: sin checklist o goals el spec no se cumple y el servidor responde 422.
		{name: "guardar 422 falta checklist", method: http.MethodPut, path: reviewPath, body: `{"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist")},
		{name: "guardar 422 falta goals", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("goals")},
		{name: "guardar 422 goals null", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":null}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("goals")},
		{name: "guardar 422 falta todo", method: http.MethodPut, path: reviewPath, body: `{}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist", "goals")},
		// El spec exige los ocho pasos: uno ausente (o en null) no se toma como false.
		{name: "guardar 422 checklist parcial", method: http.MethodPut, path: reviewPath, body: `{"checklist":{"inbox_empty":true,"projects_next_action":false,"waiting_reviewed":true,"reminders_reviewed":true,"notes_placed":true,"goals_reviewed":true,"goals_have_actions":true},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.paused_reviewed")},
		{name: "guardar 422 paso en null", method: http.MethodPut, path: reviewPath, body: `{"checklist":{"inbox_empty":null,"projects_next_action":false,"waiting_reviewed":true,"reminders_reviewed":true,"paused_reviewed":false,"notes_placed":false,"goals_reviewed":true,"goals_have_actions":true},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.inbox_empty")},
		{name: "guardar 422 falta notes_placed", method: http.MethodPut, path: reviewPath, body: `{"checklist":{"inbox_empty":true,"projects_next_action":false,"waiting_reviewed":true,"reminders_reviewed":true,"paused_reviewed":false,"goals_reviewed":true,"goals_have_actions":true},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.notes_placed")},
		{name: "guardar 422 falta reminders_reviewed", method: http.MethodPut, path: reviewPath, body: `{"checklist":{"inbox_empty":true,"projects_next_action":false,"waiting_reviewed":true,"paused_reviewed":false,"notes_placed":false,"goals_reviewed":true,"goals_have_actions":true},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.reminders_reviewed")},
		{name: "guardar 422 notes_placed en null", method: http.MethodPut, path: reviewPath, body: `{"checklist":{"inbox_empty":true,"projects_next_action":false,"waiting_reviewed":true,"reminders_reviewed":true,"paused_reviewed":false,"notes_placed":null,"goals_reviewed":true,"goals_have_actions":true},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.notes_placed")},
		{name: "guardar 422 reminders_reviewed en null", method: http.MethodPut, path: reviewPath, body: `{"checklist":{"inbox_empty":true,"projects_next_action":false,"waiting_reviewed":true,"reminders_reviewed":null,"paused_reviewed":false,"notes_placed":false,"goals_reviewed":true,"goals_have_actions":true},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.reminders_reviewed")},
		{name: "guardar 422 falta goals_have_actions", method: http.MethodPut, path: reviewPath, body: `{"checklist":{"inbox_empty":true,"projects_next_action":false,"waiting_reviewed":true,"reminders_reviewed":true,"paused_reviewed":false,"notes_placed":false,"goals_reviewed":true},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.goals_have_actions")},
		{name: "guardar 422 goals_have_actions en null", method: http.MethodPut, path: reviewPath, body: `{"checklist":{"inbox_empty":true,"projects_next_action":false,"waiting_reviewed":true,"reminders_reviewed":true,"paused_reviewed":false,"notes_placed":false,"goals_reviewed":true,"goals_have_actions":null},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.goals_have_actions")},
		{name: "guardar 422 checklist vacío", method: http.MethodPut, path: reviewPath, body: `{"checklist":{},"goals":[]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("checklist.inbox_empty", "checklist.projects_next_action", "checklist.waiting_reviewed", "checklist.reminders_reviewed", "checklist.paused_reviewed", "checklist.notes_placed", "checklist.goals_reviewed", "checklist.goals_have_actions")},
		{name: "guardar 422 meta sin título", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"progress":10}]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("goals")},
		{name: "guardar 422 meta sin avance", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"a"}]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: rejectedAtEdge("goals")},
		{name: "guardar 400 JSON malformado", method: http.MethodPut, path: reviewPath, body: `{"checklist":`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400, check: wantsNoReviewCall},
		{name: "guardar 400 clave de más", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[],"nota":"x"}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400, check: wantsNoReviewCall},
		{name: "guardar 400 clave de más en una meta", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"a","progress":1,"nota":"x"}]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400, check: wantsNoReviewCall},
		{name: "guardar 400 avance decimal", method: http.MethodPut, path: reviewPath, body: `{"checklist":` + reviewChecklistJSON + `,"goals":[{"title":"a","progress":50.5}]}`, fake: &fakeWeeklyReviews{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400, check: wantsNoReviewCall},
		{name: "guardar 500 error inesperado", method: http.MethodPut, path: reviewPath, body: reviewFull, fake: &fakeWeeklyReviews{err: errBoom}, wantProb: "internal-error", wantStatus: 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(testDeps(RouterDeps{WeeklyReviews: tt.fake}))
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

// Los campos van en snake_case y siempre presentes: goals [] sin metas; una meta lleva todos sus campos, con las listas en [] sin vínculos, y la revisión week_start, checklist y goals.
func TestWeeklyReviewFields(t *testing.T) {
	t.Parallel()
	const want = `{"current_week_start":"2026-12-07","next_week_start":"2026-12-14","reviews":[` +
		`{"week_start":"2026-12-14","checklist":` + reviewChecklistJSON + `,"goals":[{"id":"` + goalUUID + `","title":"Terminar el informe","progress":40,"actions":[{"id":"` + actionUUID + `","title":"Escribir","project_title":"Informe anual","done":true},{"id":"` + objUUID + `","title":"Revisar","project_title":null,"done":false}],"actions_done":1,"actions_total":2,"area_ids":["` + areaUUID + `"],"goal_ids":["` + objUUID + `"]},{"id":"` + areaUUID + `","title":"Salir a correr","progress":0,"actions":[],"actions_done":0,"actions_total":0,"area_ids":[],"goal_ids":[]}]},` +
		`{"week_start":"2026-12-07","checklist":{"inbox_empty":false,"projects_next_action":false,"waiting_reviewed":false,"reminders_reviewed":null,"paused_reviewed":false,"notes_placed":null,"goals_reviewed":false,"goals_have_actions":null},"goals":[]}]}`
	h := NewRouter(testDeps(RouterDeps{WeeklyReviews: &fakeWeeklyReviews{list: listWithReviews()}}))
	rec := do(h, http.MethodGet, reviewsPath, "", "", nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}

// Las dos rutas de la revisión semanal exigen JWT: sin token o con token inválido no llega al caso de uso.
func TestWeeklyReviewsRequireAuth(t *testing.T) {
	t.Parallel()
	routes := []struct{ method, path, body string }{
		{http.MethodGet, reviewsPath, ""},
		{http.MethodPut, reviewPath, reviewEmpty},
	}
	for _, rt := range routes {
		for _, hdr := range []map[string]string{nil, {"Authorization": "Bearer firma-mala"}} {
			fake := &fakeWeeklyReviews{}
			h := NewRouter(testDeps(RouterDeps{WeeklyReviews: fake}))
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
