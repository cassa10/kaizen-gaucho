package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

const (
	nextActionID    = "0190a5d4-0000-7000-8000-000000000003"
	otherActionID   = "0190a5d4-0000-7000-8000-000000000004"
	kanbanSegmentID = "0190a5d4-0000-7000-8000-000000000005"
	kanbanProjectID = "0190a5d4-0000-7000-8000-000000000006"
	otherProjectID  = "0190a5d4-0000-7000-8000-000000000008"
	postponementID  = "0190a5d4-0000-7000-8000-00000000000a"
	kanbanAreaID    = "0190a5d4-0000-7000-8000-00000000000b"
	kanbanGoalID    = "0190a5d4-0000-7000-8000-00000000000c"
)

// fakeKanban graba lo que recibe y devuelve lo configurado.
type fakeKanban struct {
	err     error
	groups  []kanban.Group
	segs    []inbox.Segment
	projs   []inbox.Project
	filter  kanban.Filter
	created inbox.Context
	project inbox.Project
	detail  inbox.ProjectDetail
	action  inbox.NextAction
	today   kanban.TodayView
	seg     inbox.Segment

	postponement inbox.Postponement

	reminders []kanban.ReminderView
	counts    kanban.ReminderCounts
	someday   []inbox.NextAction

	calls        int
	gotUser      string
	gotFilter    kanban.Filter
	gotAction    string
	gotContext   string
	gotIDs       []string
	gotName      string
	gotColor     string
	gotColorSent bool // el adaptador pasó color al caso de uso, aunque sea ""
	gotStatus    *inbox.ProjectStatus
	gotProject   inbound.CreateProjectCommand
	gotProjectID string
	gotTarget    inbox.ProjectStatus
	gotCloseOpen bool
	gotMoves     []reading.NoteMove
	gotCreate    inbound.CreateNextActionCommand
	gotInput     inbound.UpdateInput
	gotEdit      inbound.EditInput
	gotSegmentID string
	gotNewDate   string
	gotReason    string
	gotLinkAreas []string
	gotLinkGoals []string

	gotEditProject inbound.EditProjectCommand
}

func (f *fakeKanban) CreateNextAction(_ context.Context, userID string, cmd inbound.CreateNextActionCommand) (inbox.NextAction, error) {
	f.calls++
	f.gotUser, f.gotCreate = userID, cmd
	return f.action, f.err
}

func (f *fakeKanban) CompleteNextAction(_ context.Context, userID, actionID string) (inbox.NextAction, error) {
	f.calls++
	f.gotUser, f.gotAction = userID, actionID
	return f.action, f.err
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

func (f *fakeKanban) Projects(_ context.Context, userID string, status *inbox.ProjectStatus) ([]inbox.Project, error) {
	f.calls++
	f.gotUser, f.gotStatus = userID, status
	return f.projs, f.err
}

func (f *fakeKanban) CreateProject(_ context.Context, userID string, cmd inbound.CreateProjectCommand) (inbox.Project, error) {
	f.calls++
	f.gotUser, f.gotProject = userID, cmd
	return f.project, f.err
}

func (f *fakeKanban) ProjectDetail(_ context.Context, userID, projectID string) (inbox.ProjectDetail, error) {
	f.calls++
	f.gotUser, f.gotProjectID = userID, projectID
	return f.detail, f.err
}

func (f *fakeKanban) UpdateProjectStatus(_ context.Context, userID, projectID string, status inbox.ProjectStatus, closeOpen bool, moves []reading.NoteMove) (inbox.Project, error) {
	f.calls++
	f.gotUser, f.gotProjectID, f.gotTarget, f.gotCloseOpen, f.gotMoves = userID, projectID, status, closeOpen, moves
	return f.project, f.err
}

func (f *fakeKanban) EditProject(_ context.Context, userID, projectID string, cmd inbound.EditProjectCommand) (inbox.Project, error) {
	f.calls++
	f.gotUser, f.gotProjectID, f.gotEditProject = userID, projectID, cmd
	return f.project, f.err
}

func (f *fakeKanban) DeleteProject(_ context.Context, userID, projectID string) error {
	f.calls++
	f.gotUser, f.gotProjectID = userID, projectID
	return f.err
}

func (f *fakeKanban) PostponeTargetDate(_ context.Context, userID, projectID, newDate, reason string) (inbox.Postponement, error) {
	f.calls++
	f.gotUser, f.gotProjectID, f.gotNewDate, f.gotReason = userID, projectID, newDate, reason
	return f.postponement, f.err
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

func (f *fakeKanban) UpdateNextAction(_ context.Context, userID, actionID string, in inbound.UpdateInput) error {
	f.calls++
	f.gotUser, f.gotAction, f.gotInput = userID, actionID, in
	if in.ContextID != nil {
		f.gotContext = *in.ContextID
	}
	return f.err
}

func (f *fakeKanban) EditNextAction(_ context.Context, userID, actionID string, in inbound.EditInput) error {
	f.calls++
	f.gotUser, f.gotAction, f.gotEdit = userID, actionID, in
	return f.err
}

func (f *fakeKanban) Today(_ context.Context, userID string) (kanban.TodayView, error) {
	f.calls++
	f.gotUser = userID
	return f.today, f.err
}

func (f *fakeKanban) Reminders(_ context.Context, userID string) ([]kanban.ReminderView, error) {
	f.calls++
	f.gotUser = userID
	return f.reminders, f.err
}

func (f *fakeKanban) ReminderCounts(_ context.Context, userID string) (kanban.ReminderCounts, error) {
	f.calls++
	f.gotUser = userID
	return f.counts, f.err
}

func (f *fakeKanban) Someday(_ context.Context, userID string) ([]inbox.NextAction, error) {
	f.calls++
	f.gotUser = userID
	return f.someday, f.err
}

func (f *fakeKanban) BatchDone(_ context.Context, userID string, ids []string) error {
	f.calls++
	f.gotUser, f.gotIDs = userID, ids
	return f.err
}

func (f *fakeKanban) ReorderFutureProjects(_ context.Context, userID string, ids []string) error {
	f.calls++
	f.gotUser, f.gotIDs = userID, ids
	return f.err
}

func (f *fakeKanban) CreateContext(_ context.Context, userID, name string, color *string) (inbox.Context, error) {
	f.calls++
	f.gotUser, f.gotName, f.gotColor, f.gotColorSent = userID, name, "", color != nil
	if color != nil {
		f.gotColor = *color
	}
	return f.created, f.err
}

func (f *fakeKanban) UpdateContext(_ context.Context, userID, contextID string, name, color *string) (inbox.Context, error) {
	f.calls++
	f.gotUser, f.gotContext = userID, contextID
	if name != nil {
		f.gotName = *name
	}
	if color != nil {
		f.gotColor = *color
	}
	return f.created, f.err
}

func (f *fakeKanban) DeleteContext(_ context.Context, userID, contextID string) error {
	f.calls++
	f.gotUser, f.gotContext = userID, contextID
	return f.err
}

func (f *fakeKanban) CreateSegment(_ context.Context, userID, name string) (inbox.Segment, error) {
	f.calls++
	f.gotUser, f.gotName = userID, name
	return f.seg, f.err
}

func (f *fakeKanban) RenameSegment(_ context.Context, userID, segmentID, name string) (inbox.Segment, error) {
	f.calls++
	f.gotUser, f.gotSegmentID, f.gotName = userID, segmentID, name
	return f.seg, f.err
}

func (f *fakeKanban) DeleteSegment(_ context.Context, userID, segmentID string) error {
	f.calls++
	f.gotUser, f.gotSegmentID = userID, segmentID
	return f.err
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

// checkSegmentBody compara el segmento de la respuesta con el del fake: un id o un nombre mal mapeado falla.
func checkSegmentBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got segmentBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if want := (segmentBody{ID: f.seg.ID, Name: f.seg.Name}); got != want {
		t.Fatalf("segmento = %+v, want %+v", got, want)
	}
}

// checkProjectsBody compara los proyectos de la respuesta con los del fake: un intercambio de id y segment_id, o de actions_total y actions_done, falla.
func checkProjectsBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got projectListBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	want := make([]projectBody, 0, len(f.projs))
	for _, p := range f.projs {
		b := projectBody{ID: p.ID, SegmentID: p.SegmentID, Title: p.Title, Status: string(p.Status), Description: p.Description, AreaIDs: append([]string{}, p.AreaIDs...), GoalIDs: append([]string{}, p.GoalIDs...), ActionsTotal: p.ActionsTotal, ActionsDone: p.ActionsDone}
		if p.TargetDate != nil {
			d := p.TargetDate.UTC().Format(time.RFC3339)
			b.TargetDate = &d
		}
		want = append(want, b)
	}
	if !reflect.DeepEqual(got.Projects, want) {
		t.Fatalf("proyectos = %+v, want %+v", got.Projects, want)
	}
}

// wantPostponementBody es la postergación tal como sale en el JSON: las tres fechas en RFC 3339 UTC.
func wantPostponementBody(p inbox.Postponement) postponementBody {
	f := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	return postponementBody{ID: p.ID, PreviousDate: f(p.PreviousDate), NewDate: f(p.NewDate), Reason: p.Reason, PostponedAt: f(p.PostponedAt)}
}

// checkPostponementBody compara la postergación de la respuesta con la del fake, campo por campo: un intercambio de previous_date y new_date falla.
func checkPostponementBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got postponementBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if want := wantPostponementBody(f.postponement); got != want {
		t.Fatalf("postergación = %+v, want %+v", got, want)
	}
}

// checkProjectDetailBody compara el proyecto, las acciones y las postergaciones de la respuesta con los del fake. Un null en actions o en postponements falla: el spec exige array.
func checkProjectDetailBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got projectDetailBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	p := f.detail.Project
	wantProject := projectBody{ID: p.ID, SegmentID: p.SegmentID, Title: p.Title, Status: string(p.Status), Description: p.Description, AreaIDs: append([]string{}, p.AreaIDs...), GoalIDs: append([]string{}, p.GoalIDs...), ActionsTotal: p.ActionsTotal, ActionsDone: p.ActionsDone}
	if p.TargetDate != nil {
		d := p.TargetDate.UTC().Format(time.RFC3339)
		wantProject.TargetDate = &d
	}
	wantActions := make([]nextActionBody, 0, len(f.detail.Actions))
	for _, a := range f.detail.Actions {
		wantActions = append(wantActions, nextActionBody{ID: a.ID, Title: a.Title, ContextID: a.ContextID, SegmentID: a.SegmentID, ProjectID: a.ProjectID, SegmentName: a.SegmentName, Done: a.Done})
	}
	wantPostponements := make([]postponementBody, 0, len(f.detail.Postponements))
	for _, pp := range f.detail.Postponements {
		wantPostponements = append(wantPostponements, wantPostponementBody(pp))
	}
	if !reflect.DeepEqual(got.projectBody, wantProject) || !reflect.DeepEqual(got.Actions, wantActions) || !reflect.DeepEqual(got.Postponements, wantPostponements) {
		t.Fatalf("detalle = %+v, want %+v con acciones %+v y postergaciones %+v", got, wantProject, wantActions, wantPostponements)
	}
}

// checkUpdatedProjectBody compara el proyecto de la respuesta con el que devolvió el fake.
func checkUpdatedProjectBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got projectBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if want := toProjectBody(f.project); !reflect.DeepEqual(got, want) {
		t.Fatalf("proyecto = %+v, want %+v", got, want)
	}
}

// checkOpenActionsBody exige que el 409 lleve open_actions con el conteo del caso de uso (el fake devuelve Count 2).
func checkOpenActionsBody(t *testing.T, _ *fakeKanban, body string) {
	t.Helper()
	var got struct {
		OpenActions int `json:"open_actions"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if got.OpenActions != 2 {
		t.Fatalf("open_actions = %d, want 2", got.OpenActions)
	}
}

// checkDescriptionFieldError exige que el 422 señale el campo description: sin eso el cliente no sabe qué corregir.
func checkDescriptionFieldError(t *testing.T, _ *fakeKanban, body string) {
	t.Helper()
	var got struct {
		Errors []fieldError `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if len(got.Errors) != 1 || got.Errors[0].Field != "description" {
		t.Fatalf("errors = %+v, want un error en description", got.Errors)
	}
}

// checkTodayBody compara la vista de la respuesta con la del fake, campo por campo. Un null en actions falla: el spec exige array.
func checkTodayBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got todayBody
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if got.Date != f.today.Date {
		t.Fatalf("fecha = %q, want %q", got.Date, f.today.Date)
	}
	want := make([]todayActionBody, 0, len(f.today.Actions))
	for _, a := range f.today.Actions {
		want = append(want, todayActionBody{
			nextActionBody: nextActionBody{ID: a.ID, Title: a.Title, ContextID: a.ContextID, SegmentID: a.SegmentID, ProjectID: a.ProjectID, SegmentName: a.SegmentName, Done: a.Done, ActionDate: rfc3339Ptr(a.ActionDate)},
			UpdatedAt:      a.UpdatedAt.UTC(),
			DueStatus:      a.DueStatus,
		})
	}
	if !reflect.DeepEqual(got.Actions, want) {
		t.Fatalf("acciones = %+v, want %+v", got.Actions, want)
	}
	// En Espera: la delegada trae persona y fecha de seguimiento; el recordatorio, su hora y sus horas de aviso. Lo de la otra clase va en null.
	wantBodies := func(items []kanban.WaitingItem) []waitingBody {
		out := make([]waitingBody, 0, len(items))
		for _, w := range items {
			b := waitingBody{ID: w.ID, Title: w.Title, ContextID: w.ContextID, Kind: w.Kind, DelegatedTo: w.DelegatedTo, FollowUpDate: rfc3339Ptr(w.FollowUpDate), ActionDate: rfc3339Ptr(w.ActionDate), Description: w.Description, UpdatedAt: w.UpdatedAt, DueStatus: w.DueStatus}
			if w.Kind == kanban.WaitingReminder {
				at, warn := w.At, w.WarnBeforeHours
				b.ReminderAt, b.WarnBeforeHours = &at, &warn
			}
			if w.Kind == kanban.WaitingStale {
				days := w.DaysPending
				b.DaysPending = &days
			}
			out = append(out, b)
		}
		return out
	}
	if want := wantBodies(f.today.Waiting); !reflect.DeepEqual(got.Waiting, want) {
		t.Fatalf("en espera = %+v, want %+v", got.Waiting, want)
	}
	if want := wantBodies(f.today.WaitingTomorrow); !reflect.DeepEqual(got.WaitingTomorrow, want) {
		t.Fatalf("mañana = %+v, want %+v", got.WaitingTomorrow, want)
	}
	// Lo de la otra clase va en null en el JSON crudo: se compara con el literal null, sin repetir la regla de toWaitingBody. La clave tiene que estar (RawMessage ausente queda vacío).
	var raw struct {
		Waiting []struct {
			Kind         string          `json:"kind"`
			DelegatedTo  json.RawMessage `json:"delegated_to"`
			FollowUpDate json.RawMessage `json:"follow_up_date"`
			ReminderAt   json.RawMessage `json:"reminder_at"`
			ActionDate   json.RawMessage `json:"action_date"`
			DaysPending  json.RawMessage `json:"days_pending"`
		} `json:"waiting"`
	}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	for _, w := range raw.Waiting {
		switch w.Kind {
		case "delegated":
			if string(w.ReminderAt) != "null" {
				t.Fatalf("delegada reminder_at = %s, want null", w.ReminderAt)
			}
		case "reminder":
			if string(w.DelegatedTo) != "null" || string(w.FollowUpDate) != "null" {
				t.Fatalf("recordatorio delegated_to = %s, follow_up_date = %s, want null", w.DelegatedTo, w.FollowUpDate)
			}
		case "week":
			if string(w.ReminderAt) != "null" || string(w.DelegatedTo) != "null" || string(w.DaysPending) != "null" || string(w.ActionDate) == "null" {
				t.Fatalf("week reminder_at = %s, delegated_to = %s, days_pending = %s, action_date = %s, want null salvo action_date", w.ReminderAt, w.DelegatedTo, w.DaysPending, w.ActionDate)
			}
		case "stale":
			if string(w.ReminderAt) != "null" || string(w.DelegatedTo) != "null" || string(w.DaysPending) == "null" || string(w.ActionDate) == "null" {
				t.Fatalf("stale reminder_at = %s, delegated_to = %s, days_pending = %s, action_date = %s, want null salvo days_pending y action_date", w.ReminderAt, w.DelegatedTo, w.DaysPending, w.ActionDate)
			}
		}
	}
}

// wantsDelegationInput exige que el adaptador pase persona y fecha de Delegar al caso de uso tal como llegaron (RN-37).
func wantsDelegationInput(to, followUp string) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, _ string) {
		t.Helper()
		in := f.gotInput
		if in.DelegatedTo == nil || *in.DelegatedTo != to || in.FollowUpDate == nil || *in.FollowUpDate != followUp {
			t.Fatalf("entrada = %+v, want persona %q y fecha %q", in, to, followUp)
		}
	}
}

// wantsCreateDelegation exige que el alta pase la persona y la fecha de Delegar tal cual llegaron (RN-37): decidir si valen es del caso de uso.
func wantsCreateDelegation(to, followUp string) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, _ string) {
		t.Helper()
		cmd := f.gotCreate
		if cmd.DelegatedTo == nil || *cmd.DelegatedTo != to || cmd.FollowUpDate == nil || *cmd.FollowUpDate != followUp {
			t.Fatalf("comando = %+v, want persona %q y fecha %q", cmd, to, followUp)
		}
	}
}

// wantsTodayInput exige que el caso de uso reciba solo today, con ese valor y sin contexto.
func wantsTodayInput(value bool) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, _ string) {
		t.Helper()
		if f.gotInput.ContextID != nil || f.gotInput.Today == nil || *f.gotInput.Today != value {
			t.Fatalf("entrada = %+v, want solo today=%v", f.gotInput, value)
		}
	}
}

// wantsTomorrowInput exige que el caso de uso reciba solo tomorrow, con ese valor y sin contexto ni today.
func wantsTomorrowInput(value bool) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, _ string) {
		t.Helper()
		if f.gotInput.ContextID != nil || f.gotInput.Today != nil || f.gotInput.Tomorrow == nil || *f.gotInput.Tomorrow != value {
			t.Fatalf("entrada = %+v, want solo tomorrow=%v", f.gotInput, value)
		}
	}
}

// checkReminderNotTodayable exige que el 422 señale el campo field (today o tomorrow) y diga que el recordatorio no va a label ("Para hoy" o "Para mañana").
func checkReminderNotTodayable(field, label string) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, _ *fakeKanban, body string) {
		t.Helper()
		var got struct {
			Errors []fieldError `json:"errors"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("body no decodifica: %v", err)
		}
		if want := "Un recordatorio no va a " + label + "."; len(got.Errors) != 1 || got.Errors[0].Field != field || got.Errors[0].Message != want {
			t.Fatalf("errors = %+v, want un error en %s: %q", got.Errors, field, want)
		}
	}
}

// checkDelegationUpdateMessage exige que el 422 de un PATCH con solo campos de Delegar nombre context_id y diga que esos campos no cuentan como campo principal (RN-37).
func checkDelegationUpdateMessage(t *testing.T, _ *fakeKanban, body string) {
	t.Helper()
	var got struct {
		Errors []fieldError `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if len(got.Errors) != 1 || got.Errors[0].Field != "context_id" || !strings.Contains(got.Errors[0].Message, "Delegar") || !strings.Contains(got.Errors[0].Message, "no cuentan") {
		t.Fatalf("errors = %+v, want un error en context_id que diga que los campos de Delegar no cuentan", got.Errors)
	}
}

// checkContextFieldError exige que el 422 de un PATCH sin campos señale context_id, que es el campo que el mensaje nombra primero, y que el mensaje también nombre tomorrow, reminder y someday.
func checkContextFieldError(t *testing.T, _ *fakeKanban, body string) {
	t.Helper()
	var got struct {
		Errors []fieldError `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if len(got.Errors) != 1 || got.Errors[0].Field != "context_id" || !strings.Contains(got.Errors[0].Message, "tomorrow") || !strings.Contains(got.Errors[0].Message, "reminder") || !strings.Contains(got.Errors[0].Message, "someday") {
		t.Fatalf("errors = %+v, want un error en context_id que nombre tomorrow, reminder y someday", got.Errors)
	}
}

// checkBothInput exige que el caso de uso reciba context_id y today juntos: el 422 lo decide él, el adaptador no puede descartar ninguno.
func checkBothInput(t *testing.T, f *fakeKanban, _ string) {
	t.Helper()
	if f.gotInput.ContextID == nil || f.gotInput.Today == nil {
		t.Fatalf("entrada = %+v, want context_id y today", f.gotInput)
	}
}

// checkRemindersBody compara la lista de la respuesta con la del fake, campo por campo. Un null en items falla: el spec exige array.
func checkRemindersBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got listBody[reminderBody]
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	want := make([]reminderBody, 0, len(f.reminders))
	for _, r := range f.reminders {
		want = append(want, reminderBody{ID: r.ID, Title: r.Title, ContextID: r.ContextID, SegmentID: r.SegmentID, ProjectID: r.ProjectID, ReminderAt: r.ReminderAt, WarnBeforeHours: r.WarnBeforeHours, DueStatus: r.DueStatus})
	}
	if !reflect.DeepEqual(got.Items, want) {
		t.Fatalf("recordatorios = %+v, want %+v", got.Items, want)
	}
}

// checkReminderCountsBody exige exactamente las claves overdue y upcoming, con los números del fake, para el usuario de la sesión.
func checkReminderCountsBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	if f.gotUser != "user-1" {
		t.Fatalf("user = %q; want user-1", f.gotUser)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	// Se compara el literal crudo: un null no puede pasar por 0.
	want := map[string]string{"overdue": fmt.Sprint(f.counts.Overdue), "upcoming": fmt.Sprint(f.counts.Upcoming)}
	if len(got) != len(want) {
		t.Fatalf("claves = %d, want %d", len(got), len(want))
	}
	for key, literal := range want {
		if string(got[key]) != literal {
			t.Fatalf("%s = %s, want %s", key, got[key], literal)
		}
	}
}

// checkSomedayBody compara la lista de la respuesta con la del fake. Un null en items falla: el spec exige array.
func checkSomedayBody(t *testing.T, f *fakeKanban, body string) {
	t.Helper()
	var got listBody[nextActionBody]
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	want := make([]nextActionBody, 0, len(f.someday))
	for _, a := range f.someday {
		want = append(want, toNextActionBody(a))
	}
	if !reflect.DeepEqual(got.Items, want) {
		t.Fatalf("algún día = %+v, want %+v", got.Items, want)
	}
	for _, a := range got.Items {
		if !a.Someday {
			t.Fatalf("acción %s sin someday en la lista de Algún día", a.ID)
		}
	}
}

// wantsSomedayInput exige que el caso de uso reciba solo someday, con ese valor.
func wantsSomedayInput(value bool) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, _ string) {
		t.Helper()
		in := f.gotInput
		if in.ContextID != nil || in.Today != nil || in.Reminder != nil || in.Someday == nil || *in.Someday != value {
			t.Fatalf("entrada = %+v, want solo someday=%v", in, value)
		}
	}
}

// wantsReminderInput exige que el caso de uso reciba solo reminder, con esa fecha y esas horas de aviso.
func wantsReminderInput(at time.Time, warn int) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, _ string) {
		t.Helper()
		r := f.gotInput.Reminder
		if f.gotInput.ContextID != nil || f.gotInput.Today != nil || r == nil || !r.ReminderAt.Equal(at) || r.WarnBeforeHours != warn {
			t.Fatalf("entrada = %+v, reminder = %+v; want solo reminder %v con %d horas", f.gotInput, r, at, warn)
		}
	}
}

// wantsFieldError exige un 422 con un solo error, en ese campo, y que el caso de uso se haya llamado wantCalls veces (0: lo rechazó el adaptador).
// strPtr devuelve un puntero al texto, para los campos opcionales del pedido.
func strPtr(s string) *string { return &s }

func timePtr(t time.Time) *time.Time { return &t }

// wantsEditInput compara lo que llegó al caso de uso con el pedido esperado; el recordatorio se compara por instante.
func wantsEditInput(want inbound.EditInput) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, _ string) {
		t.Helper()
		got := f.gotEdit
		sameReminderAt := (got.ReminderAt == nil) == (want.ReminderAt == nil) && (want.ReminderAt == nil || got.ReminderAt.Equal(*want.ReminderAt))
		if got.Title != want.Title || got.Description != want.Description || !got.UpdatedAt.Equal(want.UpdatedAt) || !reflect.DeepEqual(got.ActionDate, want.ActionDate) || !reflect.DeepEqual(got.DelegatedTo, want.DelegatedTo) || !reflect.DeepEqual(got.FollowUpDate, want.FollowUpDate) || !sameReminderAt || !reflect.DeepEqual(got.WarnBeforeHours, want.WarnBeforeHours) {
			t.Fatalf("input = %+v, want %+v", got, want)
		}
	}
}

func wantsFieldError(field string, wantCalls int) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, body string) {
		t.Helper()
		var got struct {
			Errors []fieldError `json:"errors"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("body no decodifica: %v", err)
		}
		if len(got.Errors) != 1 || got.Errors[0].Field != field || f.calls != wantCalls {
			t.Fatalf("errors = %+v, llamadas = %d; want un error en %s y %d llamadas", got.Errors, f.calls, field, wantCalls)
		}
	}
}

// wantsFieldErrors exige que el 422 liste esos campos, en ese orden, y que el caso de uso se llame una vez.
func wantsFieldErrors(fields ...string) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, body string) {
		t.Helper()
		var got struct {
			Errors []fieldError `json:"errors"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("body no decodifica: %v", err)
		}
		var names []string
		for _, e := range got.Errors {
			names = append(names, e.Field)
		}
		if !reflect.DeepEqual(names, fields) || f.calls != 1 {
			t.Fatalf("errors = %v, llamadas = %d; want %v y 1 llamada", names, f.calls, fields)
		}
	}
}

// wantsFiltersBody compara los tres campos de los filtros guardados que salen en la respuesta: un show_paused mal mapeado falla.
func wantsFiltersBody(want kanbanFiltersBody) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, _ *fakeKanban, body string) {
		t.Helper()
		var got kanbanFiltersBody
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("body no decodifica: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("filtros = %+v, want %+v", got, want)
		}
	}
}

func TestContractKanban(t *testing.T) {
	t.Parallel()
	_, router := loadSpec(t)
	ctx := context.Background()

	group := kanban.Group{
		Context: inbox.Context{ID: contextID, Code: "rock", Name: "Roca", Color: inbox.ColorRed, IsSystem: true},
		Actions: []inbox.NextAction{{ID: nextActionID, Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo"}},
	}
	seg, proj := kanbanSegmentID, kanbanProjectID
	withProject := kanban.Group{
		Context: group.Context,
		Actions: []inbox.NextAction{{ID: nextActionID, Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj}},
	}
	const (
		actionPath      = "/api/v1/next-actions/" + nextActionID
		batchBody       = `{"ids":["` + nextActionID + `","` + otherActionID + `"]}`
		futureOrderBody = `{"ids":["` + otherProjectID + `","` + kanbanProjectID + `"]}`
		linkPath        = "/api/v1/projects/" + kanbanProjectID + "/link"
	)
	// Un contexto propio con nombre de 61 caracteres: el spec no marca el largo, el servidor responde 422 (tras recortar).
	longName := `{"name":"` + strings.Repeat("a", 61) + `"}`
	longProjectTitle := `{"title":"` + strings.Repeat("a", 121) + `","segment_id":"` + kanbanSegmentID + `"}`
	// El fake devuelve el proyecto armado: estado, descripción, fecha objetivo y conteo salen en la respuesta.
	desc, target := "Reservar en marzo", time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)
	area, goal := kanbanAreaID, kanbanGoalID
	fullProject := inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Viaje a Mendoza", Status: inbox.ProjectFuture, Description: &desc, AreaIDs: []string{area}, GoalIDs: []string{goal}, TargetDate: &target, ActionsTotal: 4, ActionsDone: 2}
	// Dos postergaciones del mismo proyecto, de la más vieja a la más nueva; las fechas son el inicio del día en Buenos Aires (UTC-3).
	ba := time.FixedZone("UTC-3", -3*60*60)
	firstPostponement := inbox.Postponement{ID: postponementID, PreviousDate: time.Date(2027, 3, 15, 0, 0, 0, 0, ba), NewDate: time.Date(2027, 3, 31, 0, 0, 0, 0, ba), Reason: "Se retrasó el proveedor", PostponedAt: time.Date(2027, 3, 10, 14, 30, 0, 0, time.UTC)}
	secondPostponement := inbox.Postponement{ID: otherActionID, PreviousDate: firstPostponement.NewDate, NewDate: time.Date(2027, 4, 15, 0, 0, 0, 0, ba), Reason: "Faltó presupuesto", PostponedAt: time.Date(2027, 3, 28, 9, 0, 0, 0, time.UTC)}
	const (
		postponePath = "/api/v1/projects/" + kanbanProjectID + "/postponements"
		postponeBody = `{"new_date":"2027-03-31","reason":"Se retrasó el proveedor"}`
	)
	longReason := `{"new_date":"2027-03-31","reason":"` + strings.Repeat("a", 501) + `"}`

	// Para hoy con una vencida y una de hoy: cada acción lleva action_date (inicio del día local) y due_status.
	today := "2026-12-08"
	todayAt, overdueAt := time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC), time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC)
	todayWithOverdue := kanban.TodayView{Date: today, Actions: []kanban.TodayAction{
		{NextAction: inbox.NextAction{ID: nextActionID, Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj, ActionDate: &overdueAt}, DueStatus: kanban.DueOverdue},
		{NextAction: inbox.NextAction{ID: otherActionID, Title: "De hoy", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ActionDate: &todayAt}, DueStatus: kanban.DueNone},
	}}

	// Recordatorios: uno vencido sin aviso, uno próximo con proyecto y uno lejano; reminder_at en UTC para comparar la respuesta tal cual.
	remindAt := time.Date(2026, 12, 15, 13, 30, 0, 0, time.UTC)
	reminders := []kanban.ReminderView{
		{ID: nextActionID, Title: "Renovar el seguro", ContextID: contextID, SegmentID: kanbanSegmentID, ReminderAt: remindAt.Add(-72 * time.Hour), WarnBeforeHours: 0, DueStatus: kanban.DueOverdue},
		{ID: otherActionID, Title: "Pagar el alquiler", ContextID: contextID, SegmentID: kanbanSegmentID, ProjectID: &proj, ReminderAt: remindAt, WarnBeforeHours: 48, DueStatus: kanban.DueUpcoming},
		{ID: kanbanProjectID, Title: "Turno del dentista", ContextID: contextID, SegmentID: kanbanSegmentID, ReminderAt: remindAt.Add(720 * time.Hour), WarnBeforeHours: 24, DueStatus: kanban.DueNone},
	}
	// En Espera: una delegada vencida con persona y un recordatorio próximo; cada uno tiene en null lo que es de la otra clase.
	delegatedTo := "Ana"
	waitingDescription := "Preguntar por el baño"
	waiting := []kanban.WaitingItem{
		{ID: nextActionID, Title: "Pedir el informe", ContextID: contextID, Kind: kanban.WaitingDelegated, DelegatedTo: &delegatedTo, FollowUpDate: &overdueAt, DateKey: overdueAt, DueStatus: kanban.DueOverdue},
		{ID: otherActionID, Title: "Pagar el alquiler", ContextID: contextID, Kind: kanban.WaitingReminder, DateKey: time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC), At: remindAt, WarnBeforeHours: 48, DueStatus: kanban.DueUpcoming},
		{ID: nextActionID, Title: "Llamar al plomero", ContextID: contextID, Kind: kanban.WaitingWeek, ActionDate: &todayAt, Description: &waitingDescription, UpdatedAt: &overdueAt, DateKey: todayAt, DueStatus: kanban.DueNone},
		{ID: otherActionID, Title: "Mandar el presupuesto", ContextID: contextID, Kind: kanban.WaitingStale, ActionDate: &overdueAt, UpdatedAt: &todayAt, DaysPending: 3, DateKey: overdueAt, DueStatus: kanban.DueOverdue},
	}
	const (
		remindBody  = `{"reminder":{"reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":48}}`
		noWarnBody  = `{"reminder":{"reminder_at":"2026-12-15T10:30:00-03:00"}}`
		noAtBody    = `{"reminder":{"warn_before_hours":48}}`
		badAtBody   = `{"reminder":{"reminder_at":"mañana","warn_before_hours":48}}`
		bigWarnBody = `{"reminder":{"reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":721}}`
	)

	tests := []kanbanContract{
		{name: "tablero 200", method: http.MethodGet, path: "/api/v1/kanban", fake: &fakeKanban{groups: []kanban.Group{group}}, wantStatus: 200},
		{name: "tablero 200 con filtros", method: http.MethodGet, path: "/api/v1/kanban?segment_id=" + kanbanSegmentID + "&project_id=" + kanbanProjectID, fake: &fakeKanban{groups: []kanban.Group{group}}, wantStatus: 200},
		// Una columna sin acciones sigue en el tablero, con actions en []: el spec exige array.
		{name: "tablero 200 columna vacía", method: http.MethodGet, path: "/api/v1/kanban", fake: &fakeKanban{groups: []kanban.Group{{Context: group.Context}}}, wantStatus: 200},
		{name: "tablero 200 acción con proyecto", method: http.MethodGet, path: "/api/v1/kanban", fake: &fakeKanban{groups: []kanban.Group{withProject}}, wantStatus: 200},
		{name: "tablero 404 segmento ajeno", method: http.MethodGet, path: "/api/v1/kanban?segment_id=" + kanbanSegmentID, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		// kin-openapi no valida format uuid en la petición: estos casos pasan el spec y el servidor responde 422.
		{name: "tablero 422 segment_id no es uuid", method: http.MethodGet, path: "/api/v1/kanban?segment_id=abc", fake: &fakeKanban{}, wantStatus: 422},
		// Mostrar pausados (RN-46): show_paused es opcional en la query (ausente es false) y solo admite true o false.
		{name: "tablero 200 con show_paused", method: http.MethodGet, path: "/api/v1/kanban?show_paused=true", fake: &fakeKanban{groups: []kanban.Group{group}}, wantStatus: 200},
		{name: "tablero 422 show_paused no es booleano", method: http.MethodGet, path: "/api/v1/kanban?show_paused=x", fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("show_paused", 0)},
		// En el spec, un booleano serializado en query usa true o false, no 1.
		{name: "tablero 422 show_paused es 1", method: http.MethodGet, path: "/api/v1/kanban?show_paused=1", fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("show_paused", 0)},
		{name: "tablero 422 show_paused repetido", method: http.MethodGet, path: "/api/v1/kanban?show_paused=true&show_paused=true", fake: &fakeKanban{}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("show_paused", 0)},
		{name: "filtros 200 sin filtro", method: http.MethodGet, path: "/api/v1/kanban/filters", fake: &fakeKanban{}, wantStatus: 200, check: wantsFiltersBody(kanbanFiltersBody{})},
		{name: "filtros 200 con filtro", method: http.MethodGet, path: "/api/v1/kanban/filters", fake: &fakeKanban{filter: kanban.Filter{SegmentID: &seg, ProjectID: &proj, ShowPaused: true}}, wantStatus: 200, check: wantsFiltersBody(kanbanFiltersBody{SegmentID: &seg, ProjectID: &proj, ShowPaused: true})},
		{name: "guardar filtros 200", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":"` + kanbanSegmentID + `","project_id":null,"show_paused":false}`, fake: &fakeKanban{}, wantStatus: 200},
		{name: "guardar filtros 200 sin filtro", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":null,"show_paused":false}`, fake: &fakeKanban{}, wantStatus: 200},
		{name: "guardar filtros 200 con show_paused", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":null,"show_paused":true}`, fake: &fakeKanban{}, wantStatus: 200, check: wantsFiltersBody(kanbanFiltersBody{ShowPaused: true})},
		// Los tres campos son obligatorios: sin show_paused, con null o con otro tipo el spec no se cumple y el servidor responde 422 en show_paused.
		{name: "guardar filtros 422 falta show_paused", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":null}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("show_paused", 0)},
		{name: "guardar filtros 422 show_paused null", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":null,"show_paused":null}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("show_paused", 0)},
		{name: "guardar filtros 422 show_paused no es booleano", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":null,"show_paused":"true"}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("show_paused", 0)},
		// Los campos obligatorios van todos: sin project_id el spec no se cumple y el servidor responde 422.
		{name: "guardar filtros 422 falta project_id", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"show_paused":false}`, fake: &fakeKanban{}, invalidReq: true, wantStatus: 422},
		{name: "guardar filtros 422 segment_id no es uuid", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":"abc","project_id":null,"show_paused":false}`, fake: &fakeKanban{}, wantStatus: 422},
		{name: "guardar filtros 404 proyecto ajeno", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":"` + kanbanProjectID + `","show_paused":false}`, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "mover 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{}, wantStatus: 204},
		{name: "mover 404 acción o contexto ajeno", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "mover 409 acción ya hecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{err: kanban.ErrAlreadyDone}, wantProb: "already-done", wantStatus: 409},
		{name: "mover 422 context_id no es uuid", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"abc"}`, fake: &fakeKanban{}, wantStatus: 422},
		{name: "mover 422 id no es uuid", method: http.MethodPatch, path: "/api/v1/next-actions/abc", ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{}, wantStatus: 422},
		{name: "mover 204 id en mayúsculas", method: http.MethodPatch, path: "/api/v1/next-actions/" + strings.ToUpper(nextActionID), ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{}, wantStatus: 204},
		{name: "mover 204 id como urn:uuid", method: http.MethodPatch, path: "/api/v1/next-actions/urn:uuid:" + nextActionID, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{}, wantStatus: 204},
		// Delegar (RN-37): persona y fecha van al caso de uso junto con context_id. Una fecha con otro formato o una persona de 201 caracteres no cumplen el spec.
		{name: "mover 204 a Delegar pasa persona y fecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `","delegated_to":"Ana","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsDelegationInput("Ana", "2026-12-20")},
		{name: "mover 422 a Delegar sin persona ni fecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `"}`, fake: &fakeKanban{err: inbox.ErrDelegatedToRequired}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("delegated_to", 1)},
		{name: "mover 422 a Delegar sin fecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `","delegated_to":"Ana"}`, fake: &fakeKanban{err: inbox.ErrFollowUpDateRequired}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("follow_up_date", 1)},
		{name: "mover 422 fecha de seguimiento con otro formato", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `","delegated_to":"Ana","follow_up_date":"20/12/2026"}`, fake: &fakeKanban{err: inbox.ErrInvalidFollowUpDate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("follow_up_date", 1)},
		{name: "mover 422 persona de 201 caracteres", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `","delegated_to":"` + strings.Repeat("a", 201) + `","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{err: inbox.ErrInvalidDelegatedTo}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("delegated_to", 1)},
		// Sin context_id la delegación no cuenta como campo principal: el caso de uso responde ErrInvalidUpdate y el adaptador tiene que pasar los campos igual.
		{name: "actualizar 422 campos de Delegar sin context_id", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"delegated_to":"Ana","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{err: kanban.ErrInvalidUpdate}, wantProb: "validation-error", wantStatus: 422, check: wantsDelegationInput("Ana", "2026-12-20")},
		{name: "actualizar 422 campos de Delegar sin context_id dice que no cuentan", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"delegated_to":"Ana","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{err: kanban.ErrInvalidUpdate}, wantProb: "validation-error", wantStatus: 422, check: checkDelegationUpdateMessage},
		{name: "fijar hoy 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":true}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsTodayInput(true)},
		{name: "quitar de hoy 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":false}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsTodayInput(false)},
		{name: "fijar hoy 422 recordatorio no va a hoy", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":true}`, fake: &fakeKanban{err: kanban.ErrReminderNotTodayable}, wantProb: "reminder-not-todayable", wantStatus: 422, check: checkReminderNotTodayable("today", "Para hoy")},
		{name: "fijar mañana 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"tomorrow":true}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsTomorrowInput(true)},
		{name: "quitar de mañana 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"tomorrow":false}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsTomorrowInput(false)},
		{name: "fijar mañana 422 recordatorio no va a mañana", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"tomorrow":true}`, fake: &fakeKanban{err: kanban.ErrReminderNotTodayable}, wantProb: "reminder-not-todayable", wantStatus: 422, check: checkReminderNotTodayable("tomorrow", "Para mañana")},
		{name: "fijar mañana 409 acción ya hecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"tomorrow":true}`, fake: &fakeKanban{err: kanban.ErrAlreadyDone}, wantProb: "already-done", wantStatus: 409},
		{name: "fijar mañana 404 acción ajena o inexistente", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"tomorrow":true}`, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "fijar hoy 422 acción delegada o de Algún día", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":true}`, fake: &fakeKanban{err: dailyplan.ErrActionNotPlannable}, wantProb: "action-not-plannable", wantStatus: 422},
		{name: "fijar mañana 422 acción delegada o de Algún día", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"tomorrow":true}`, fake: &fakeKanban{err: dailyplan.ErrActionNotPlannable}, wantProb: "action-not-plannable", wantStatus: 422},
		{name: "fijar hoy 422 plan de hoy sin lugar para secundarias", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":true}`, fake: &fakeKanban{err: dailyplan.ErrPlanFull}, wantProb: "plan-full", wantStatus: 422},
		{name: "fijar mañana 422 plan de mañana sin lugar para secundarias", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"tomorrow":true}`, fake: &fakeKanban{err: dailyplan.ErrPlanFull}, wantProb: "plan-full", wantStatus: 422},
		// today y tomorrow a la vez: el spec no lo rechaza, el caso de uso responde ErrInvalidUpdate. El check exige que el adaptador pase los dos campos.
		{name: "actualizar 422 today y tomorrow a la vez", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":true,"tomorrow":true}`, fake: &fakeKanban{err: kanban.ErrInvalidUpdate}, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeKanban, _ string) {
			t.Helper()
			if f.gotInput.Today == nil || f.gotInput.Tomorrow == nil {
				t.Fatalf("entrada = %+v, want today y tomorrow", f.gotInput)
			}
		}},
		{name: "fijar hoy 409 acción ya hecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":true}`, fake: &fakeKanban{err: kanban.ErrAlreadyDone}, wantProb: "already-done", wantStatus: 409},
		{name: "fijar hoy 404 acción ajena o inexistente", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":true}`, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		// Ni context_id ni today: el caso de uso responde ErrInvalidUpdate. El spec no lo marca como inválido (no lleva minProperties): la petición pasa y el 422 lo da el servidor.
		{name: "actualizar 422 sin campos", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{}`, fake: &fakeKanban{err: kanban.ErrInvalidUpdate}, wantProb: "validation-error", wantStatus: 422, check: checkContextFieldError},
		// Los dos a la vez tampoco: el spec no lo rechaza, el caso de uso responde ErrInvalidUpdate. El check exige que el adaptador pase los dos campos.
		{name: "actualizar 422 context_id y today a la vez", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"context_id":"` + contextID + `","today":true}`, fake: &fakeKanban{err: kanban.ErrInvalidUpdate}, wantProb: "validation-error", wantStatus: 422, check: checkBothInput},
		{name: "hoy 200 vacío", method: http.MethodGet, path: "/api/v1/today", fake: &fakeKanban{today: kanban.TodayView{Date: today}}, wantStatus: 200, check: checkTodayBody},
		{name: "hoy 200 con vencida", method: http.MethodGet, path: "/api/v1/today", fake: &fakeKanban{today: todayWithOverdue}, wantStatus: 200, check: checkTodayBody},
		{name: "hoy 200 con Mañana", method: http.MethodGet, path: "/api/v1/today", fake: &fakeKanban{today: kanban.TodayView{Date: today, WaitingTomorrow: waiting}}, wantStatus: 200, check: checkTodayBody},
		{name: "hoy 200 con En Espera", method: http.MethodGet, path: "/api/v1/today", fake: &fakeKanban{today: kanban.TodayView{Date: today, Waiting: waiting}}, wantStatus: 200, check: checkTodayBody},
		{name: "hoy 404 usuario sin fila", method: http.MethodGet, path: "/api/v1/today", fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "recordatorios 200", method: http.MethodGet, path: "/api/v1/reminders", fake: &fakeKanban{reminders: reminders}, wantStatus: 200, check: checkRemindersBody},
		// Sin recordatorios, items va en []: el spec no admite null.
		{name: "recordatorios 200 vacío", method: http.MethodGet, path: "/api/v1/reminders", fake: &fakeKanban{}, wantStatus: 200, check: checkRemindersBody},
		{name: "contadores de recordatorios 200", method: http.MethodGet, path: "/api/v1/reminders/counts", fake: &fakeKanban{counts: kanban.ReminderCounts{Overdue: 2, Upcoming: 3}}, wantStatus: 200, check: checkReminderCountsBody},
		// Sin recordatorios, los dos van en 0: el spec los exige enteros.
		{name: "contadores de recordatorios 200 en cero", method: http.MethodGet, path: "/api/v1/reminders/counts", fake: &fakeKanban{}, wantStatus: 200, check: checkReminderCountsBody},
		{name: "contadores de recordatorios 500", method: http.MethodGet, path: "/api/v1/reminders/counts", fake: &fakeKanban{err: errBoom}, wantProb: "internal-error", wantStatus: 500},
		{name: "algún día 200", method: http.MethodGet, path: "/api/v1/someday", fake: &fakeKanban{someday: []inbox.NextAction{{ID: nextActionID, Title: "Aprender a tocar el piano", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Personal", ProjectID: &proj, Someday: true}}}, wantStatus: 200, check: checkSomedayBody},
		// Sin acciones en Algún día, items va en []: el spec no admite null.
		{name: "algún día 200 vacío", method: http.MethodGet, path: "/api/v1/someday", fake: &fakeKanban{}, wantStatus: 200, check: checkSomedayBody},
		{name: "algún día 500", method: http.MethodGet, path: "/api/v1/someday", fake: &fakeKanban{err: errBoom}, wantProb: "internal-error", wantStatus: 500},
		{name: "marcar algún día 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"someday":true}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsSomedayInput(true)},
		{name: "reactivar 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"someday":false}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsSomedayInput(false)},
		{name: "algún día 404 acción ajena o inexistente", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"someday":true}`, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "algún día 409 acción ya hecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"someday":true}`, fake: &fakeKanban{err: kanban.ErrAlreadyDone}, wantProb: "already-done", wantStatus: 409},
		// someday y today a la vez: el spec no lo rechaza, el caso de uso responde ErrInvalidUpdate. El check exige que el adaptador pase los dos campos.
		{name: "actualizar 422 someday y today a la vez", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"someday":true,"today":true}`, fake: &fakeKanban{err: kanban.ErrInvalidUpdate}, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeKanban, _ string) {
			t.Helper()
			if f.gotInput.Someday == nil || f.gotInput.Today == nil {
				t.Fatalf("entrada = %+v, want someday y today", f.gotInput)
			}
		}},
		{name: "reprogramar 204", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: remindBody, fake: &fakeKanban{}, wantStatus: 204, check: wantsReminderInput(remindAt, 48)},
		// warn_before_hours 0 es un valor válido, no una ausencia; una fecha pasada también se acepta (RN-36).
		{name: "reprogramar 204 aviso 0 y fecha pasada", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"reminder":{"reminder_at":"2020-01-01T00:00:00Z","warn_before_hours":0}}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsReminderInput(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), 0)},
		{name: "reprogramar 404 acción ajena o inexistente", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: remindBody, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "reprogramar 409 acción ya hecha", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: remindBody, fake: &fakeKanban{err: kanban.ErrAlreadyDone}, wantProb: "already-done", wantStatus: 409},
		{name: "reprogramar 422 no es un recordatorio", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: remindBody, fake: &fakeKanban{err: kanban.ErrNotAReminder}, wantProb: "not-a-reminder", wantStatus: 422},
		// Las horas de aviso fuera de 0..720 no cumplen el spec; el caso de uso también las rechaza y el 422 señala el campo anidado.
		{name: "reprogramar 422 horas de aviso fuera de rango", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: bigWarnBody, fake: &fakeKanban{err: kanban.ErrInvalidWarnBeforeHours}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reminder.warn_before_hours", 1)},
		// warn_before_hours es obligatorio en el contrato: sin él el spec no se cumple y el adaptador responde 422 sin llegar al caso de uso.
		{name: "reprogramar 422 falta warn_before_hours", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: noWarnBody, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reminder.warn_before_hours", 0)},
		{name: "reprogramar 422 falta reminder_at", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: noAtBody, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reminder.reminder_at", 0)},
		{name: "reprogramar 422 fecha inválida", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: badAtBody, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reminder.reminder_at", 0)},
		{name: "reprogramar 422 fecha sin offset", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"reminder":{"reminder_at":"2026-12-15T10:30:00","warn_before_hours":48}}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reminder.reminder_at", 0)},
		// reminder y today a la vez: el spec no lo rechaza, el caso de uso responde ErrInvalidUpdate. El check exige que el adaptador pase los dos campos.
		{name: "actualizar 422 reminder y today a la vez", method: http.MethodPatch, path: actionPath, ctype: validJSON, body: `{"today":true,"reminder":{"reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":48}}`, fake: &fakeKanban{err: kanban.ErrInvalidUpdate}, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeKanban, _ string) {
			t.Helper()
			if f.gotInput.Today == nil || f.gotInput.Reminder == nil {
				t.Fatalf("entrada = %+v, want today y reminder", f.gotInput)
			}
		}},
		{name: "lote 200", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: batchBody, fake: &fakeKanban{}, wantStatus: 200},
		{name: "lote 200 ids en mayúsculas", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: `{"ids":["` + strings.ToUpper(nextActionID) + `","` + strings.ToUpper(otherActionID) + `"]}`, fake: &fakeKanban{}, wantStatus: 200},
		{name: "lote 404 acción ajena", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: batchBody, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "lote 422 acción no elegible", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: batchBody, fake: &fakeKanban{err: kanban.ErrBatchNotEligible}, wantStatus: 422},
		// Un solo id no cumple minItems 2 del spec: el servidor también lo rechaza.
		{name: "lote 422 cantidad fuera de rango", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: `{"ids":["` + nextActionID + `"]}`, fake: &fakeKanban{err: kanban.ErrInvalidBatch}, invalidReq: true, wantStatus: 422},
		{name: "lote 422 id no es uuid", method: http.MethodPost, path: "/api/v1/next-actions/batch-done", ctype: validJSON, body: `{"ids":["` + nextActionID + `","abc"]}`, fake: &fakeKanban{}, wantStatus: 422},
		{name: "crear contexto 201", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller"}`, fake: &fakeKanban{created: inbox.Context{ID: contextID, Code: kanban.CustomContextCode(contextID), Name: "Taller", Color: inbox.ColorStone}}, wantStatus: 201},
		{name: "crear contexto con color 201", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller","color":"celeste"}`, fake: &fakeKanban{created: inbox.Context{ID: contextID, Code: kanban.CustomContextCode(contextID), Name: "Taller", Color: inbox.ColorCeleste}}, wantStatus: 201},
		{name: "crear contexto 422 color fuera de la paleta", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller","color":"pink"}`, fake: &fakeKanban{err: kanban.ErrInvalidContextColor}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("color", 1)},
		// El spec no admite "" (enum sin vacío): la petición es inválida y el servidor la rechaza con 422 en color, sin dejarla en stone.
		{name: "crear contexto 422 color vacío", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller","color":""}`, fake: &fakeKanban{err: kanban.ErrInvalidContextColor}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("color", 1)},
		{name: "crear contexto 422 nombre vacío", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":""}`, fake: &fakeKanban{err: kanban.ErrInvalidContextName}, invalidReq: true, wantStatus: 422},
		{name: "crear contexto 422 nombre de 61 caracteres", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: longName, fake: &fakeKanban{err: kanban.ErrInvalidContextName}, wantStatus: 422},
		{name: "crear contexto 400 JSON malformado", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "renombrar contexto 200", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"name":"Taller"}`, fake: &fakeKanban{created: inbox.Context{ID: contextID, Code: kanban.CustomContextCode(contextID), Name: "Taller", Color: inbox.ColorStone}}, wantStatus: 200},
		{name: "cambiar color 200", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"color":"violet"}`, fake: &fakeKanban{created: inbox.Context{ID: contextID, Code: kanban.CustomContextCode(contextID), Name: "Taller", Color: inbox.ColorViolet}}, wantStatus: 200},
		{name: "cambiar color 422 fuera de la paleta", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"color":"pink"}`, fake: &fakeKanban{err: kanban.ErrInvalidContextColor}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("color", 1)},
		{name: "PATCH 422 sin nombre ni color", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{}`, fake: &fakeKanban{err: kanban.ErrInvalidContextUpdate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("name", 1)},
		{name: "renombrar contexto 404 ajeno o inexistente", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"name":"Taller"}`, fake: &fakeKanban{err: inbox.ErrContextNotFound}, wantProb: "context-not-found", wantStatus: 404},
		{name: "renombrar contexto 409 predefinido", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"name":"Taller"}`, fake: &fakeKanban{err: kanban.ErrSystemContext}, wantProb: "context-system", wantStatus: 409},
		{name: "renombrar contexto 422 nombre vacío", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"name":""}`, fake: &fakeKanban{err: kanban.ErrInvalidContextName}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("name", 1)},
		{name: "renombrar contexto 422 nombre de 61 caracteres", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: longName, fake: &fakeKanban{err: kanban.ErrInvalidContextName}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("name", 1)},
		{name: "renombrar contexto 400 campo desconocido", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"name":"Taller","extra":1}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "borrar contexto 204", method: http.MethodDelete, path: "/api/v1/contexts/" + contextID, fake: &fakeKanban{}, wantStatus: 204},
		{name: "borrar contexto 404 ajeno o inexistente", method: http.MethodDelete, path: "/api/v1/contexts/" + contextID, fake: &fakeKanban{err: inbox.ErrContextNotFound}, wantProb: "context-not-found", wantStatus: 404},
		{name: "borrar contexto 409 predefinido", method: http.MethodDelete, path: "/api/v1/contexts/" + contextID, fake: &fakeKanban{err: kanban.ErrSystemContext}, wantProb: "context-system", wantStatus: 409},
		{name: "borrar contexto 409 en uso", method: http.MethodDelete, path: "/api/v1/contexts/" + contextID, fake: &fakeKanban{err: kanban.ErrContextInUse}, wantProb: "context-in-use", wantStatus: 409},
		{name: "segmentos 200", method: http.MethodGet, path: "/api/v1/segments", fake: &fakeKanban{segs: []inbox.Segment{{ID: kanbanSegmentID, Name: "Trabajo", SortOrder: 1}}}, wantStatus: 200, check: checkSegmentsBody},
		// Sin segmentos, el array va en []: el spec no admite null.
		{name: "segmentos 200 vacío", method: http.MethodGet, path: "/api/v1/segments", fake: &fakeKanban{}, wantStatus: 200, check: checkSegmentsBody},
		{name: "crear segmento 201", method: http.MethodPost, path: "/api/v1/segments", ctype: validJSON, body: `{"name":"Laboral"}`, fake: &fakeKanban{seg: inbox.Segment{ID: kanbanSegmentID, Name: "Laboral"}}, wantStatus: 201, check: checkSegmentBody},
		{name: "crear segmento 422 nombre vacío", method: http.MethodPost, path: "/api/v1/segments", ctype: validJSON, body: `{"name":""}`, fake: &fakeKanban{err: kanban.ErrInvalidSegmentName}, invalidReq: true, wantStatus: 422},
		{name: "crear segmento 422 nombre de 61 caracteres", method: http.MethodPost, path: "/api/v1/segments", ctype: validJSON, body: longName, fake: &fakeKanban{err: kanban.ErrInvalidSegmentName}, wantStatus: 422},
		{name: "crear segmento 422 nombre repetido", method: http.MethodPost, path: "/api/v1/segments", ctype: validJSON, body: `{"name":"Personal"}`, fake: &fakeKanban{err: kanban.ErrSegmentNameTaken}, wantStatus: 422},
		{name: "crear segmento 400 JSON malformado", method: http.MethodPost, path: "/api/v1/segments", ctype: validJSON, body: `{"name":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "crear segmento 400 campo desconocido", method: http.MethodPost, path: "/api/v1/segments", ctype: validJSON, body: `{"name":"Laboral","extra":1}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "crear segmento 413 cuerpo demasiado grande", method: http.MethodPost, path: "/api/v1/segments", ctype: validJSON, body: `{"name":"` + strings.Repeat("a", maxBodyBytes) + `"}`, fake: &fakeKanban{}, wantProb: "payload-too-large", wantStatus: 413},
		{name: "renombrar segmento 200", method: http.MethodPatch, path: "/api/v1/segments/" + kanbanSegmentID, ctype: validJSON, body: `{"name":"Oficina"}`, fake: &fakeKanban{seg: inbox.Segment{ID: kanbanSegmentID, Name: "Oficina"}}, wantStatus: 200, check: checkSegmentBody},
		{name: "renombrar segmento 404 ajeno o inexistente", method: http.MethodPatch, path: "/api/v1/segments/" + kanbanSegmentID, ctype: validJSON, body: `{"name":"Oficina"}`, fake: &fakeKanban{err: inbox.ErrSegmentNotFound}, wantProb: "segment-not-found", wantStatus: 404},
		{name: "renombrar segmento 422 nombre vacío", method: http.MethodPatch, path: "/api/v1/segments/" + kanbanSegmentID, ctype: validJSON, body: `{"name":""}`, fake: &fakeKanban{err: kanban.ErrInvalidSegmentName}, invalidReq: true, wantStatus: 422},
		{name: "renombrar segmento 422 nombre repetido", method: http.MethodPatch, path: "/api/v1/segments/" + kanbanSegmentID, ctype: validJSON, body: `{"name":"Personal"}`, fake: &fakeKanban{err: kanban.ErrSegmentNameTaken}, wantStatus: 422},
		{name: "borrar segmento 204", method: http.MethodDelete, path: "/api/v1/segments/" + kanbanSegmentID, fake: &fakeKanban{}, wantStatus: 204},
		{name: "borrar segmento 404 ajeno o inexistente", method: http.MethodDelete, path: "/api/v1/segments/" + kanbanSegmentID, fake: &fakeKanban{err: inbox.ErrSegmentNotFound}, wantProb: "segment-not-found", wantStatus: 404},
		{name: "borrar segmento 409 en uso", method: http.MethodDelete, path: "/api/v1/segments/" + kanbanSegmentID, fake: &fakeKanban{err: kanban.ErrSegmentInUse}, wantProb: "segment-in-use", wantStatus: 409},
		{name: "borrar segmento 409 el último", method: http.MethodDelete, path: "/api/v1/segments/" + kanbanSegmentID, fake: &fakeKanban{err: kanban.ErrLastSegment}, wantProb: "last-segment", wantStatus: 409},
		{name: "proyectos 200", method: http.MethodGet, path: "/api/v1/projects", fake: &fakeKanban{projs: []inbox.Project{{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Renovar licencia", Status: inbox.ProjectActive, ActionsTotal: 3, ActionsDone: 1}}}, wantStatus: 200, check: checkProjectsBody},
		{name: "proyectos 200 con descripción y fecha", method: http.MethodGet, path: "/api/v1/projects", fake: &fakeKanban{projs: []inbox.Project{fullProject}}, wantStatus: 200, check: checkProjectsBody},
		{name: "proyectos 200 vacío", method: http.MethodGet, path: "/api/v1/projects", fake: &fakeKanban{}, wantStatus: 200, check: checkProjectsBody},
		{name: "proyectos 200 con status", method: http.MethodGet, path: "/api/v1/projects?status=future", fake: &fakeKanban{projs: []inbox.Project{fullProject}}, wantStatus: 200, check: checkProjectsBody},
		// status fuera del enum: el spec ya lo rechaza y el servidor responde 422 sin llegar al caso de uso.
		{name: "proyectos 422 status inválido", method: http.MethodGet, path: "/api/v1/projects?status=otro", fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "proyecto 200 con acciones", method: http.MethodGet, path: "/api/v1/projects/" + kanbanProjectID, fake: &fakeKanban{detail: inbox.ProjectDetail{Project: fullProject, Actions: []inbox.NextAction{{ID: nextActionID, Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj}, {ID: otherActionID, Title: "Ya hecha", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj, Done: true}}}}, wantStatus: 200, check: checkProjectDetailBody},
		// Sin acciones, actions va en []: el spec no admite null.
		{name: "proyecto 200 sin acciones", method: http.MethodGet, path: "/api/v1/projects/" + kanbanProjectID, fake: &fakeKanban{detail: inbox.ProjectDetail{Project: fullProject}}, wantStatus: 200, check: checkProjectDetailBody},
		{name: "proyecto 404 ajeno o inexistente", method: http.MethodGet, path: "/api/v1/projects/" + kanbanProjectID, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "actualizar proyecto 200", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"status":"future"}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Viaje a Mendoza", Status: inbox.ProjectFuture, ActionsTotal: 4, ActionsDone: 2}}, wantStatus: 200, check: checkUpdatedProjectBody},
		{name: "actualizar proyecto 200 cierre confirmado", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"status":"completed","close_open_actions":true}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Viaje a Mendoza", Status: inbox.ProjectCompleted, ActionsTotal: 4, ActionsDone: 4}}, wantStatus: 200, check: checkUpdatedProjectBody},
		{name: "actualizar proyecto 404 ajeno o inexistente", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"status":"archived"}`, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "actualizar proyecto 409 acciones abiertas sin confirmar", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"status":"completed"}`, fake: &fakeKanban{err: kanban.OpenActionsError{Count: 2}}, wantProb: "open-actions", wantStatus: 409, check: checkOpenActionsBody},
		// status fuera del enum: el spec ya lo rechaza y el servidor responde 422 sin llegar al caso de uso.
		{name: "actualizar proyecto 422 estado inválido", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"status":"otro"}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "actualizar proyecto 422 estado vacío", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"status":""}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "actualizar proyecto 422 sin estado", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "actualizar proyecto 200 destino que no cierra con confirmación", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"status":"active","close_open_actions":true}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Viaje a Mendoza", Status: inbox.ProjectActive, ActionsTotal: 1}}, wantStatus: 200, check: checkUpdatedProjectBody},
		// En Pausa (RN-46): paused es un estado válido para filtrar y para cambiar.
		{name: "proyectos 200 con status paused", method: http.MethodGet, path: "/api/v1/projects?status=paused", fake: &fakeKanban{projs: []inbox.Project{{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Viaje a Mendoza", Status: inbox.ProjectPaused}}}, wantStatus: 200, check: checkProjectsBody},
		{name: "actualizar proyecto 200 pausar", method: http.MethodPatch, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"status":"paused"}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Viaje a Mendoza", Status: inbox.ProjectPaused, ActionsTotal: 1}}, wantStatus: 200, check: checkUpdatedProjectBody},
		{name: "editar proyecto 200", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"Renovar la licencia","description":"Llamar a sistemas"}`, fake: &fakeKanban{project: fullProject}, wantStatus: 200, check: checkUpdatedProjectBody},
		{name: "editar proyecto 200 con description null", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"Renovar la licencia","description":null}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Renovar la licencia", Status: inbox.ProjectFuture, ActionsTotal: 4, ActionsDone: 2}}, wantStatus: 200, check: checkUpdatedProjectBody},
		{name: "editar proyecto 422 sin title", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"description":"Llamar a sistemas"}`, fake: &fakeKanban{err: kanban.ErrInvalidProjectTitle}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("title", 1)},
		{name: "editar proyecto 422 sin description", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"Renovar la licencia"}`, fake: &fakeKanban{err: kanban.ErrInvalidProjectDescription}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("description", 1)},
		{name: "editar proyecto 422 título y descripción inválidos", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"","description":"a\u0000"}`, fake: &fakeKanban{err: errors.Join(kanban.ErrInvalidProjectTitle, kanban.ErrInvalidProjectDescription)}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldErrors("title", "description")},
		{name: "editar proyecto 422 sin title ni description", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{}`, fake: &fakeKanban{err: errors.Join(kanban.ErrInvalidProjectTitle, kanban.ErrInvalidProjectDescription)}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldErrors("title", "description")},
		{name: "editar proyecto 400 campo desconocido", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"Renovar la licencia","description":null,"status":"active"}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "editar proyecto 400 description no es texto", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"Renovar la licencia","description":5}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "editar proyecto 400 JSON malformado", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "editar proyecto 404 ajeno o inexistente", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"Renovar la licencia","description":null}`, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "editar proyecto 404 id no es uuid", method: http.MethodPut, path: "/api/v1/projects/abc", ctype: validJSON, body: `{"title":"Renovar la licencia","description":null}`, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "borrar proyecto 204", method: http.MethodDelete, path: "/api/v1/projects/" + kanbanProjectID, fake: &fakeKanban{}, wantStatus: 204},
		{name: "borrar proyecto 404 ajeno o inexistente", method: http.MethodDelete, path: "/api/v1/projects/" + kanbanProjectID, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "borrar proyecto 404 id no es uuid", method: http.MethodDelete, path: "/api/v1/projects/abc", fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "proyecto 200 con postergaciones", method: http.MethodGet, path: "/api/v1/projects/" + kanbanProjectID, fake: &fakeKanban{detail: inbox.ProjectDetail{Project: fullProject, Postponements: []inbox.Postponement{firstPostponement, secondPostponement}}}, wantStatus: 200, check: checkProjectDetailBody},
		{name: "postergar 201", method: http.MethodPost, path: postponePath, ctype: validJSON, body: postponeBody, fake: &fakeKanban{postponement: firstPostponement}, wantStatus: 201, check: checkPostponementBody},
		{name: "postergar 404 proyecto ajeno o inexistente", method: http.MethodPost, path: postponePath, ctype: validJSON, body: postponeBody, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "postergar 409 sin fecha objetivo", method: http.MethodPost, path: postponePath, ctype: validJSON, body: postponeBody, fake: &fakeKanban{err: kanban.ErrNoTargetDate}, wantProb: "no-target-date", wantStatus: 409},
		{name: "postergar 422 fecha que no es posterior", method: http.MethodPost, path: postponePath, ctype: validJSON, body: postponeBody, fake: &fakeKanban{err: kanban.ErrInvalidPostponementDate}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("new_date", 1)},
		// El spec ya rechaza una fecha que no existe en el calendario; el servidor también (ErrInvalidNewDate) y la marca en new_date, no en target_date.
		{name: "postergar 422 fecha inválida", method: http.MethodPost, path: postponePath, ctype: validJSON, body: `{"new_date":"2027-02-30","reason":"Motivo"}`, fake: &fakeKanban{err: kanban.ErrInvalidNewDate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("new_date", 1)},
		// startOfDay falla con su causa: el caso de uso envuelve el sentinel con la causa (%w: %w) y el adaptador sigue respondiendo 422 en new_date.
		{name: "postergar 422 fecha inválida con causa envuelta", method: http.MethodPost, path: postponePath, ctype: validJSON, body: `{"new_date":"2027-02-30","reason":"Motivo"}`, fake: &fakeKanban{err: fmt.Errorf("%w: %w", kanban.ErrInvalidNewDate, errors.New("causa"))}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("new_date", 1)},
		// Un motivo de solo espacios cumple el spec (minLength 1 cuenta los espacios): lo rechaza el caso de uso tras recortar.
		{name: "postergar 422 motivo en blanco", method: http.MethodPost, path: postponePath, ctype: validJSON, body: `{"new_date":"2027-03-31","reason":"   "}`, fake: &fakeKanban{err: kanban.ErrInvalidPostponementReason}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reason", 1)},
		{name: "postergar 422 motivo vacío", method: http.MethodPost, path: postponePath, ctype: validJSON, body: `{"new_date":"2027-03-31","reason":""}`, fake: &fakeKanban{err: kanban.ErrInvalidPostponementReason}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reason", 1)},
		{name: "postergar 422 motivo de 501 caracteres", method: http.MethodPost, path: postponePath, ctype: validJSON, body: longReason, fake: &fakeKanban{err: kanban.ErrInvalidPostponementReason}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reason", 1)},
		// Con los dos campos inválidos, el caso de uso los devuelve juntos y el adaptador lista los dos.
		{name: "postergar 422 fecha y motivo inválidos", method: http.MethodPost, path: postponePath, ctype: validJSON, body: `{"new_date":"x","reason":""}`, fake: &fakeKanban{err: errors.Join(kanban.ErrInvalidNewDate, kanban.ErrInvalidPostponementReason)}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, _ *fakeKanban, body string) {
			t.Helper()
			var got struct {
				Errors []fieldError `json:"errors"`
			}
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("body no decodifica: %v", err)
			}
			if len(got.Errors) != 2 || got.Errors[0].Field != "new_date" || got.Errors[1].Field != "reason" {
				t.Fatalf("errors = %+v, want new_date y reason", got.Errors)
			}
		}},
		// Faltan campos obligatorios: el spec no se cumple y el caso de uso rechaza los vacíos.
		{name: "postergar 422 sin campos", method: http.MethodPost, path: postponePath, ctype: validJSON, body: `{}`, fake: &fakeKanban{err: errors.Join(kanban.ErrInvalidNewDate, kanban.ErrInvalidPostponementReason)}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "postergar 400 campo desconocido", method: http.MethodPost, path: postponePath, ctype: validJSON, body: `{"new_date":"2027-03-31","reason":"Motivo","extra":1}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "postergar 400 JSON malformado", method: http.MethodPost, path: postponePath, ctype: validJSON, body: `{"new_date":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "ordenar Bolsa 204", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: futureOrderBody, fake: &fakeKanban{}, wantStatus: 204},
		{name: "ordenar Bolsa 204 vacía", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: `{"ids":[]}`, fake: &fakeKanban{}, wantStatus: 204},
		// El spec pide ids únicos y el servidor también: el repo decide que repetir un id (o dejar uno afuera) no es la Bolsa.
		{name: "ordenar Bolsa 422 ids repetidos", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: `{"ids":["` + kanbanProjectID + `","` + kanbanProjectID + `"]}`, fake: &fakeKanban{err: kanban.ErrInvalidFutureOrder}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("ids", 1)},
		{name: "ordenar Bolsa 422 no es la Bolsa completa", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: futureOrderBody, fake: &fakeKanban{err: kanban.ErrInvalidFutureOrder}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("ids", 1)},
		{name: "ordenar Bolsa 422 id no es uuid", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: `{"ids":["` + kanbanProjectID + `","abc"]}`, fake: &fakeKanban{}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("ids", 0)},
		{name: "ordenar Bolsa 422 falta ids", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: `{}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("ids", 0)},
		{name: "ordenar Bolsa 422 ids null", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: `{"ids":null}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("ids", 0)},
		{name: "ordenar Bolsa 400 JSON malformado", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: `{"ids":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "crear proyecto 201 mínimo", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto","segment_id":"` + kanbanSegmentID + `"}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Armar el huerto", Status: inbox.ProjectActive}}, wantStatus: 201},
		{name: "crear proyecto 201 completo", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Viaje a Mendoza","segment_id":"` + kanbanSegmentID + `","status":"future","description":"Reservar en marzo","target_date":"2027-03-15"}`, fake: &fakeKanban{project: fullProject}, wantStatus: 201},
		{name: "crear proyecto 201 con null en los opcionales", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto","segment_id":"` + kanbanSegmentID + `","description":null,"target_date":null}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Armar el huerto", Status: inbox.ProjectActive}}, wantStatus: 201},
		{name: "crear proyecto 404 segmento ajeno", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto","segment_id":"` + kanbanSegmentID + `"}`, fake: &fakeKanban{err: inbox.ErrSegmentNotFound}, wantProb: "segment-not-found", wantStatus: 404},
		{name: "crear proyecto 422 título vacío", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"","segment_id":"` + kanbanSegmentID + `"}`, fake: &fakeKanban{err: kanban.ErrInvalidProjectTitle}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "crear proyecto 422 título de 121 caracteres", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: longProjectTitle, fake: &fakeKanban{err: kanban.ErrInvalidProjectTitle}, wantProb: "validation-error", wantStatus: 422},
		{name: "crear proyecto 422 descripción con NUL", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto","segment_id":"` + kanbanSegmentID + `","description":"a\u0000"}`, fake: &fakeKanban{err: kanban.ErrInvalidProjectDescription}, wantProb: "validation-error", wantStatus: 422, check: checkDescriptionFieldError},
		{name: "crear proyecto 422 estado completed", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto","segment_id":"` + kanbanSegmentID + `","status":"completed"}`, fake: &fakeKanban{err: kanban.ErrInvalidProjectStatus}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "crear proyecto 422 fecha inválida", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto","segment_id":"` + kanbanSegmentID + `","target_date":"2027-02-30"}`, fake: &fakeKanban{err: kanban.ErrInvalidTargetDate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		// Con la causa envuelta (%w: %w) el adaptador sigue respondiendo 422 en target_date.
		{name: "crear proyecto 422 fecha inválida con causa envuelta", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto","segment_id":"` + kanbanSegmentID + `","target_date":"2027-02-30"}`, fake: &fakeKanban{err: fmt.Errorf("%w: %w", kanban.ErrInvalidTargetDate, errors.New("causa"))}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("target_date", 1)},
		// Un segment_id ausente o malformado llega al caso de uso tal cual y responde 404, como en /process.
		{name: "crear proyecto 404 falta segment_id", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto"}`, fake: &fakeKanban{err: inbox.ErrSegmentNotFound}, invalidReq: true, wantProb: "segment-not-found", wantStatus: 404},
		{name: "crear proyecto 404 segment_id no es uuid", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Armar el huerto","segment_id":"abc"}`, fake: &fakeKanban{err: inbox.ErrSegmentNotFound}, wantProb: "segment-not-found", wantStatus: 404, check: func(t *testing.T, f *fakeKanban, _ string) {
			t.Helper()
			if f.gotProject.SegmentID != "abc" {
				t.Fatalf("segment_id = %q, want abc", f.gotProject.SegmentID)
			}
		}},
		// Un error por campo inválido: el caso de uso devuelve los errores juntos y el adaptador los lista todos.
		{name: "crear proyecto 422 un error por campo", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"","segment_id":"` + kanbanSegmentID + `","status":"completed","target_date":"x"}`, fake: &fakeKanban{err: errors.Join(kanban.ErrInvalidProjectTitle, kanban.ErrInvalidProjectStatus, kanban.ErrInvalidTargetDate)}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, _ *fakeKanban, body string) {
			t.Helper()
			var got struct {
				Errors []fieldError `json:"errors"`
			}
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("body no decodifica: %v", err)
			}
			if len(got.Errors) != 3 || got.Errors[0].Field != "title" || got.Errors[1].Field != "status" || got.Errors[2].Field != "target_date" {
				t.Fatalf("errors = %+v, want title, status y target_date", got.Errors)
			}
		}},
		{name: "vincular 200 área y objetivo", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":["` + kanbanAreaID + `"],"goal_ids":["` + kanbanGoalID + `"]}`, fake: &fakeKanban{project: fullProject}, wantStatus: 200, check: checkLinkArgs([]string{area}, []string{goal})},
		{name: "vincular 200 solo área", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":["` + kanbanAreaID + `"],"goal_ids":[]}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Viaje", Status: inbox.ProjectActive, AreaIDs: []string{area}}}, wantStatus: 200, check: checkLinkArgs([]string{area}, []string{})},
		{name: "vincular 200 quitar vínculo", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":[],"goal_ids":[]}`, fake: &fakeKanban{project: inbox.Project{ID: kanbanProjectID, SegmentID: kanbanSegmentID, Title: "Viaje", Status: inbox.ProjectActive}}, wantStatus: 200, check: checkLinkArgs([]string{}, []string{})},
		{name: "vincular 200 uuid en mayúsculas llega canónico", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":["` + strings.ToUpper(kanbanAreaID) + `"],"goal_ids":[]}`, fake: &fakeKanban{project: fullProject}, wantStatus: 200, check: checkLinkArgs([]string{area}, []string{})},
		{name: "vincular 404 proyecto ajeno o inexistente", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":[],"goal_ids":[]}`, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "vincular 404 id de proyecto no es uuid", method: http.MethodPut, path: "/api/v1/projects/abc/link", ctype: validJSON, body: `{"area_ids":[],"goal_ids":[]}`, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "vincular 422 área ajena", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":["` + kanbanAreaID + `"],"goal_ids":[]}`, fake: &fakeKanban{err: kanban.ErrInvalidLinkArea}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("area_ids", 1)},
		{name: "vincular 422 objetivo de otra área", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":["` + kanbanAreaID + `"],"goal_ids":["` + kanbanGoalID + `"]}`, fake: &fakeKanban{err: kanban.ErrInvalidLinkGoal}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("goal_ids", 1)},
		{name: "vincular 422 área y objetivo juntos, con la causa envuelta", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":["` + kanbanAreaID + `"],"goal_ids":["` + kanbanGoalID + `"]}`, fake: &fakeKanban{err: fmt.Errorf("vincular proyecto: %w", errors.Join(kanban.ErrInvalidLinkArea, kanban.ErrInvalidLinkGoal))}, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, _ *fakeKanban, body string) {
			t.Helper()
			var got struct {
				Errors []fieldError `json:"errors"`
			}
			if err := json.Unmarshal([]byte(body), &got); err != nil || len(got.Errors) != 2 || got.Errors[0].Field != "area_ids" || got.Errors[1].Field != "goal_ids" {
				t.Fatalf("errors = %+v (%v), want area_ids y goal_ids", got.Errors, err)
			}
		}},
		// Un id que no es uuid llega "" al caso de uso y un campo ausente, nil: él lo rechaza por campo.
		{name: "vincular area_ids no es uuid llega vacío", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":["abc"],"goal_ids":[]}`, fake: &fakeKanban{err: kanban.ErrInvalidLinkArea}, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeKanban, _ string) {
			t.Helper()
			if !slices.Equal(f.gotLinkAreas, []string{""}) || f.gotLinkGoals == nil {
				t.Fatalf("areas = %v, goals = %v", f.gotLinkAreas, f.gotLinkGoals)
			}
		}},
		{name: "vincular falta goal_ids llega nil", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":[]}`, fake: &fakeKanban{err: kanban.ErrInvalidLinkGoal}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: func(t *testing.T, f *fakeKanban, _ string) {
			t.Helper()
			if f.gotLinkAreas == nil || f.gotLinkGoals != nil {
				t.Fatalf("areas = %v, goals = %v", f.gotLinkAreas, f.gotLinkGoals)
			}
		}},
		{name: "vincular 400 campo desconocido", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":[],"goal_ids":[],"x":1}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "vincular 400 area_ids no es texto", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":[5],"goal_ids":[]}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "vincular 400 JSON malformado", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "vincular 413 cuerpo demasiado grande", method: http.MethodPut, path: linkPath, ctype: validJSON, body: `{"area_ids":["` + strings.Repeat("a", maxBodyBytes) + `"],"goal_ids":[]}`, fake: &fakeKanban{}, wantProb: "payload-too-large", wantStatus: 413},
		{name: "proyectos 422 status repetido", method: http.MethodGet, path: "/api/v1/projects?status=active&status=future", fake: &fakeKanban{}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("status", 0)},
		{name: "proyectos 422 status vacío", method: http.MethodGet, path: "/api/v1/projects?status=", fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("status", 0)},
		{name: "tablero 422 segment_id repetido", method: http.MethodGet, path: "/api/v1/kanban?segment_id=" + kanbanSegmentID + "&segment_id=" + kanbanSegmentID, fake: &fakeKanban{}, wantStatus: 422, check: wantsFieldError("segment_id", 0)},
		{name: "crear contexto 400 campo desconocido", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller","extra":1}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "crear contexto 413 cuerpo demasiado grande", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"` + strings.Repeat("a", maxBodyBytes) + `"}`, fake: &fakeKanban{}, wantProb: "payload-too-large", wantStatus: 413},
		{name: "crear proyecto 400 JSON malformado", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "crear acción 201", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Llamar al banco","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `"}`, fake: &fakeKanban{action: inbox.NextAction{ID: nextActionID, Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj}}, wantStatus: 201},
		{name: "crear acción 404 proyecto ajeno o inexistente", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Llamar al banco","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `"}`, fake: &fakeKanban{err: inbox.ErrProjectNotFound}, wantProb: "project-not-found", wantStatus: 404},
		{name: "crear acción 404 contexto ajeno o inexistente", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Llamar al banco","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `"}`, fake: &fakeKanban{err: inbox.ErrContextNotFound}, wantProb: "context-not-found", wantStatus: 404},
		{name: "crear acción 422 título vacío", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `"}`, fake: &fakeKanban{err: inbox.ErrInvalidTitle}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "crear acción 422 context_id no es uuid", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Llamar al banco","context_id":"abc","project_id":"` + kanbanProjectID + `"}`, fake: &fakeKanban{}, wantProb: "validation-error", wantStatus: 422},
		{name: "crear acción 422 falta project_id", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Llamar al banco","context_id":"` + contextID + `"}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "crear acción 201 en Delegar lleva persona y fecha", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Pedir el informe","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `","delegated_to":"Ana","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{action: inbox.NextAction{ID: nextActionID, Title: "Pedir el informe", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj}}, wantStatus: 201, check: wantsCreateDelegation("Ana", "2026-12-20")},
		{name: "crear acción 422 en Delegar sin persona ni fecha", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Pedir el informe","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `"}`, fake: &fakeKanban{err: inbox.ErrDelegatedToRequired}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("delegated_to", 1)},
		{name: "crear acción 422 en Delegar sin fecha", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Pedir el informe","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `","delegated_to":"Ana"}`, fake: &fakeKanban{err: inbox.ErrFollowUpDateRequired}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("follow_up_date", 1)},
		{name: "crear acción 422 campos de Delegar fuera de Delegar", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Pedir el informe","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `","delegated_to":"Ana","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{err: inbox.ErrDelegationNotAllowed}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("delegated_to", 1)},
		{name: "crear acción 422 fecha de seguimiento con otro formato", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":"Pedir el informe","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `","delegated_to":"Ana","follow_up_date":"20/12/2026"}`, fake: &fakeKanban{err: inbox.ErrInvalidFollowUpDate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("follow_up_date", 1)},
		{name: "crear acción 400 JSON malformado", method: http.MethodPost, path: "/api/v1/next-actions", ctype: validJSON, body: `{"title":`, fake: &fakeKanban{}, invalidReq: true, wantProb: "bad-request", wantStatus: 400},
		{name: "hecha 200", method: http.MethodPost, path: actionPath + "/done", fake: &fakeKanban{action: inbox.NextAction{ID: nextActionID, Title: "Llamar al banco", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", Done: true}}, wantStatus: 200},
		{name: "hecha 404 acción ajena o inexistente", method: http.MethodPost, path: actionPath + "/done", fake: &fakeKanban{err: inbox.ErrNextActionNotFound}, wantProb: "next-action-not-found", wantStatus: 404},
		{name: "editar 204 acción común con fecha y descripción", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"Nota","action_date":"2026-12-08"}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsEditInput(inbound.EditInput{UpdatedAt: time.Date(2026, 12, 8, 12, 34, 56, 123456000, time.UTC), Title: "Llamar al banco", Description: "Nota", ActionDate: strPtr("2026-12-08")})},
		{name: "editar 204 recordatorio sin descripción", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","action_date":null,"reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":6}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsEditInput(inbound.EditInput{UpdatedAt: time.Date(2026, 12, 8, 12, 34, 56, 123456000, time.UTC), Title: "Llamar al banco", ReminderAt: timePtr(time.Date(2026, 12, 15, 13, 30, 0, 0, time.UTC)), WarnBeforeHours: intPtr(6)})},
		// Delegar (RN-37): persona y seguimiento van al caso de uso tal como llegaron, sin action_date.
		{name: "editar 204 delegada pasa persona y seguimiento", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Pedir el informe","description":"","delegated_to":"Ana","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsEditInput(inbound.EditInput{UpdatedAt: time.Date(2026, 12, 8, 12, 34, 56, 123456000, time.UTC), Title: "Pedir el informe", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")})},
		{name: "editar 422 delegada sin persona", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Pedir el informe","description":"","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{err: inbox.ErrDelegatedToRequired}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("delegated_to", 1)},
		{name: "editar 422 delegada sin fecha de seguimiento", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Pedir el informe","description":"","delegated_to":"Ana"}`, fake: &fakeKanban{err: inbox.ErrFollowUpDateRequired}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("follow_up_date", 1)},
		{name: "editar 204 recordatorio con aviso de 0 horas pasa el 0", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":0}`, fake: &fakeKanban{}, wantStatus: 204, check: wantsEditInput(inbound.EditInput{UpdatedAt: time.Date(2026, 12, 8, 12, 34, 56, 123456000, time.UTC), Title: "Llamar al banco", ReminderAt: timePtr(time.Date(2026, 12, 15, 13, 30, 0, 0, time.UTC)), WarnBeforeHours: intPtr(0)})},
		{name: "editar 422 sin title", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","description":"Nota"}`, fake: &fakeKanban{err: inbox.ErrInvalidTitle}, invalidReq: true, wantProb: "validation-error", wantStatus: 422},
		{name: "editar 422 sin description", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco"}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("description", 0)},
		{name: "editar 422 campo description", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"Nota"}`, fake: &fakeKanban{err: kanban.ErrInvalidActionDescription}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("description", 1)},
		{name: "editar 422 campo action_date", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","action_date":"20/12/2026"}`, fake: &fakeKanban{err: kanban.ErrInvalidActionDate}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("action_date", 1)},
		{name: "editar 422 not-a-reminder", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":6}`, fake: &fakeKanban{err: kanban.ErrNotAReminder}, wantProb: "not-a-reminder", wantStatus: 422},
		{name: "editar 422 recordatorio sin warn_before_hours", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","reminder_at":"2026-12-15T10:30:00-03:00"}`, fake: &fakeKanban{err: kanban.ErrInvalidWarnBeforeHours}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("warn_before_hours", 1)},
		{name: "editar 422 aviso de 721 horas en campo plano", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":721}`, fake: &fakeKanban{err: kanban.ErrInvalidWarnBeforeHours}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("warn_before_hours", 1)},
		{name: "editar 422 recordatorio sin reminder_at", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","warn_before_hours":6}`, fake: &fakeKanban{err: inbox.ErrInvalidReminder}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reminder_at", 1)},
		{name: "editar 422 not-a-reminder con solo warn_before_hours", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","warn_before_hours":6}`, fake: &fakeKanban{err: kanban.ErrNotAReminder}, wantProb: "not-a-reminder", wantStatus: 422},
		{name: "editar 422 not-a-reminder con solo reminder_at", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","reminder_at":"2026-12-15T10:30:00-03:00"}`, fake: &fakeKanban{err: kanban.ErrNotAReminder}, wantProb: "not-a-reminder", wantStatus: 422},
		{name: "editar 422 recordatorio con action_date", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","action_date":"2026-12-08","reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":6}`, fake: &fakeKanban{err: kanban.ErrActionDateNotAllowed}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("action_date", 1)},
		{name: "editar 422 delegada con action_date", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Pedir el informe","description":"","action_date":"2026-12-08","delegated_to":"Ana","follow_up_date":"2026-12-20"}`, fake: &fakeKanban{err: kanban.ErrActionDateNotAllowed}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("action_date", 1)},
		{name: "editar 422 recordatorio con persona", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","delegated_to":"Ana","reminder_at":"2026-12-15T10:30:00-03:00","warn_before_hours":6}`, fake: &fakeKanban{err: inbox.ErrReminderNotDelegable}, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("delegated_to", 1)},
		{name: "editar 422 reminder_at sin offset", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":"","reminder_at":"2026-12-15T10:30:00","warn_before_hours":6}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("reminder_at", 0)},
		{name: "editar 409 ya hecha", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":""}`, fake: &fakeKanban{err: kanban.ErrAlreadyDone}, wantProb: "already-done", wantStatus: 409},
		{name: "editar 409 versión vieja", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":""}`, fake: &fakeKanban{err: kanban.ErrActionChanged}, wantProb: "action-changed", wantStatus: 409},
		{name: "editar 422 sin versión", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"title":"Llamar al banco","description":""}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("updated_at", 0)},
		{name: "editar 422 versión inválida", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"ayer","title":"Llamar al banco","description":""}`, fake: &fakeKanban{}, invalidReq: true, wantProb: "validation-error", wantStatus: 422, check: wantsFieldError("updated_at", 0)},
		{name: "editar 404 acción ajena o inexistente", method: http.MethodPut, path: actionPath, ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":""}`, fake: &fakeKanban{err: kanban.ErrNotFound}, wantProb: "not-found", wantStatus: 404},
		{name: "editar 422 id no es uuid", method: http.MethodPut, path: "/api/v1/next-actions/abc", ctype: validJSON, body: `{"updated_at":"2026-12-08T12:34:56.123456Z","title":"Llamar al banco","description":""}`, fake: &fakeKanban{}, wantProb: "validation-error", wantStatus: 422},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(testDeps(RouterDeps{Kanban: tt.fake}))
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
			name: "ordenar Bolsa canoniza los ids y los pasa en orden", method: http.MethodPut, path: "/api/v1/projects/future-order", ctype: validJSON, body: `{"ids":["{` + strings.ToUpper(otherProjectID) + `}","` + strings.ToUpper(kanbanProjectID) + `"]}`, wantStatus: 204,
			check: func(t *testing.T, f *fakeKanban, _ string) {
				if want := []string{otherProjectID, kanbanProjectID}; !reflect.DeepEqual(f.gotIDs, want) || f.gotUser != "user-1" {
					t.Fatalf("ids = %v, user = %q; want %v y user-1", f.gotIDs, f.gotUser, want)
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
			name: "guardar filtros canoniza project_id con llaves", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":"{` + strings.ToUpper(kanbanProjectID) + `}","show_paused":false}`, wantStatus: 200,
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
			h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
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
		{http.MethodGet, "/api/v1/projects/" + kanbanProjectID, ""},
		{http.MethodPatch, "/api/v1/projects/" + kanbanProjectID, `{"status":"completed"}`},
		{http.MethodPut, "/api/v1/projects/" + kanbanProjectID, `{"title":"Renovar la licencia","description":null}`},
		{http.MethodDelete, "/api/v1/projects/" + kanbanProjectID, ""},
		{http.MethodPut, "/api/v1/projects/future-order", `{"ids":["` + kanbanProjectID + `"]}`},
		{http.MethodPost, "/api/v1/projects/" + kanbanProjectID + "/postponements", `{"new_date":"2027-03-31","reason":"Motivo"}`},
		{http.MethodGet, "/api/v1/kanban/filters", ""},
		{http.MethodGet, "/api/v1/today", ""},
		{http.MethodGet, "/api/v1/reminders", ""},
		{http.MethodGet, "/api/v1/reminders/counts", ""},
		{http.MethodGet, "/api/v1/someday", ""},
		{http.MethodPut, "/api/v1/kanban/filters", `{"segment_id":null,"project_id":null,"show_paused":false}`},
		{http.MethodPatch, "/api/v1/next-actions/" + nextActionID, `{"context_id":"` + contextID + `"}`},
		{http.MethodPut, "/api/v1/next-actions/" + nextActionID, `{"title":"Llamar al banco","description":""}`},
		{http.MethodPost, "/api/v1/next-actions/batch-done", `{"ids":["` + nextActionID + `","` + otherActionID + `"]}`},
		{http.MethodPost, "/api/v1/contexts", `{"name":"Taller"}`},
		{http.MethodPatch, "/api/v1/contexts/" + contextID, `{"name":"Taller"}`},
		{http.MethodDelete, "/api/v1/contexts/" + contextID, ""},
		{http.MethodPost, "/api/v1/segments", `{"name":"Laboral"}`},
		{http.MethodPatch, "/api/v1/segments/" + kanbanSegmentID, `{"name":"Oficina"}`},
		{http.MethodDelete, "/api/v1/segments/" + kanbanSegmentID, ""},
		{http.MethodPost, "/api/v1/projects", `{"title":"Armar el huerto","segment_id":"` + kanbanSegmentID + `"}`},
		{http.MethodPut, "/api/v1/projects/" + kanbanProjectID + "/link", `{"area_ids":[],"goal_ids":[]}`},
		{http.MethodPost, "/api/v1/next-actions", `{"title":"Llamar al banco","context_id":"` + contextID + `","project_id":"` + kanbanProjectID + `"}`},
		{http.MethodPost, "/api/v1/next-actions/" + nextActionID + "/done", ""},
	}
	for _, rt := range routes {
		for _, hdr := range []map[string]string{nil, {"Authorization": "Bearer firma-mala"}} {
			fake := &fakeKanban{}
			h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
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

// project_id va siempre en cada acción: null si no tiene proyecto, uuid si tiene. segment_name va siempre. is_reminder va siempre: true en un recordatorio.
func TestKanbanActionFields(t *testing.T) {
	t.Parallel()
	proj := kanbanProjectID
	hoy := time.Date(2026, 12, 8, 0, 0, 0, 0, time.FixedZone("UTC-3", -3*60*60))
	tests := []struct {
		name   string
		action inbox.NextAction
		want   string
	}{
		{name: "delegada con seguimiento futuro", action: inbox.NextAction{Delegation: &inbox.Delegation{To: "Ana", FollowUp: hoy.AddDate(1, 0, 0)}}, want: `"delegated_to":"Ana","follow_up_date":"2027-12-08T03:00:00Z"`},
		{name: "para hoy sale en RFC 3339 UTC", action: inbox.NextAction{ID: nextActionID, Title: "Llamar", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ActionDate: &hoy}, want: `"action_date":"2026-12-08T03:00:00Z"`},
		{name: "sin proyecto", action: inbox.NextAction{ID: nextActionID, Title: "Llamar", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo"}, want: `"project_id":null,"segment_name":"Trabajo"`},
		{name: "con proyecto", action: inbox.NextAction{ID: nextActionID, Title: "Llamar", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", ProjectID: &proj}, want: `"project_id":"` + kanbanProjectID + `","segment_name":"Trabajo"`},
		{name: "acción normal", action: inbox.NextAction{ID: nextActionID, Title: "Llamar", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo"}, want: `"done":false,"is_reminder":false`},
		{name: "recordatorio", action: inbox.NextAction{ID: nextActionID, Title: "Renovar el seguro", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", IsReminder: true}, want: `"done":false,"is_reminder":true`},
		{name: "algún día", action: inbox.NextAction{ID: nextActionID, Title: "Aprender piano", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo", Someday: true}, want: `"is_reminder":false,"action_date":null,"someday":true`},
		{name: "no es algún día", action: inbox.NextAction{ID: nextActionID, Title: "Llamar", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo"}, want: `"action_date":null,"someday":false`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{groups: []kanban.Group{{Context: inbox.Context{ID: contextID, Code: "rock", Name: "Roca", Color: inbox.ColorRed, IsSystem: true}, Actions: []inbox.NextAction{tt.action}}}}
			h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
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

// description y target_date van siempre en cada proyecto: null si faltan; la fecha sale en RFC 3339 UTC, con la medianoche local convertida.
func TestKanbanProjectFields(t *testing.T) {
	t.Parallel()
	desc, target := "Reservar en marzo", time.Date(2027, 3, 15, 0, 0, 0, 0, time.FixedZone("UTC-3", -3*60*60))
	tests := []struct {
		name    string
		project inbox.Project
		want    string
	}{
		{name: "sin descripción ni fecha", project: inbox.Project{ID: kanbanProjectID, Status: inbox.ProjectActive}, want: `"description":null,"area_ids":[],"goal_ids":[],"target_date":null,"actions_total":0,"actions_done":0,"actions_someday":0`},
		{name: "con descripción y fecha", project: inbox.Project{ID: kanbanProjectID, Status: inbox.ProjectActive, Description: &desc, TargetDate: &target, ActionsTotal: 5, ActionsDone: 2, ActionsSomeday: 1}, want: `"description":"Reservar en marzo","area_ids":[],"goal_ids":[],"target_date":"2027-03-15T03:00:00Z","actions_total":5,"actions_done":2,"actions_someday":1`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{projs: []inbox.Project{tt.project}}
			h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
			rec := do(h, http.MethodGet, "/api/v1/projects", "", "", nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("body = %s, want %s", rec.Body.String(), tt.want)
			}
		})
	}
}

// description va en la respuesta solo si la tiene: con texto sale la clave; sin texto no aparece (omitempty), en acciones y en recordatorios.
func TestKanbanDescriptionKey(t *testing.T) {
	t.Parallel()
	note := "Llamar antes de las 10"
	board := func(a inbox.NextAction) []kanban.Group {
		return []kanban.Group{{Context: inbox.Context{ID: contextID, Code: "rock", Name: "Roca", Color: inbox.ColorRed, IsSystem: true}, Actions: []inbox.NextAction{a}}}
	}
	action := inbox.NextAction{ID: nextActionID, Title: "Llamar", ContextID: contextID, SegmentID: kanbanSegmentID, SegmentName: "Trabajo"}
	withAction := action
	withAction.Description = &note
	reminder := kanban.ReminderView{ID: nextActionID, Title: "Pagar el alquiler", ReminderAt: time.Date(2026, 12, 15, 13, 30, 0, 0, time.UTC), WarnBeforeHours: 48}
	withReminder := reminder
	withReminder.Description = &note
	want := `"description":"` + note + `"`
	tests := []struct {
		name string
		fake *fakeKanban
		path string
		want string // "" si la respuesta no debe traer la clave description
	}{
		{name: "acción con descripción", fake: &fakeKanban{groups: board(withAction)}, path: "/api/v1/kanban", want: want},
		{name: "acción sin descripción no trae la clave", fake: &fakeKanban{groups: board(action)}, path: "/api/v1/kanban"},
		{name: "recordatorio con descripción", fake: &fakeKanban{reminders: []kanban.ReminderView{withReminder}}, path: "/api/v1/reminders", want: want},
		{name: "recordatorio sin descripción no trae la clave", fake: &fakeKanban{reminders: []kanban.ReminderView{reminder}}, path: "/api/v1/reminders"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(testDeps(RouterDeps{Kanban: tt.fake}))
			rec := do(h, http.MethodGet, tt.path, "", "", nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if tt.want == "" {
				if strings.Contains(body, `"description"`) {
					t.Fatalf("body = %s, want sin la clave description", body)
				}
				return
			}
			if !strings.Contains(body, tt.want) {
				t.Fatalf("body = %s, want %s", body, tt.want)
			}
		})
	}
}

// reminder_at sale en UTC aunque el instante guardado esté en otra zona (ADR-0014): el frontend lo lleva a la zona del usuario.
func TestKanbanReminderAtIsUTC(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 15, 10, 30, 0, 0, time.FixedZone("UTC-3", -3*60*60))
	fake := &fakeKanban{reminders: []kanban.ReminderView{{ID: nextActionID, Title: "Pagar el alquiler", ReminderAt: at, WarnBeforeHours: 48}}}
	h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
	rec := do(h, http.MethodGet, "/api/v1/reminders", "", "", nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	// Se lee el string crudo: time.Time decodificado perdería si la respuesta trae Z o un offset.
	var got struct {
		Items []struct {
			ReminderAt string `json:"reminder_at"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body no decodifica: %v", err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("recordatorios = %d, want 1", len(got.Items))
	}
	raw := got.Items[0].ReminderAt
	if !strings.HasSuffix(raw, "Z") {
		t.Fatalf("reminder_at = %q, want sufijo Z", raw)
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err != nil || !parsed.Equal(at) {
		t.Fatalf("reminder_at = %q (err %v), want el instante %v", raw, err, at)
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
			name: "crear segmento pasa el nombre tal como llegó", method: http.MethodPost, path: "/api/v1/segments", ctype: validJSON, body: `{"name":" Laboral "}`, wantStatus: 201,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotName != " Laboral " || f.gotUser != "user-1" {
					t.Fatalf("nombre = %q, user = %q; want \" Laboral \" y user-1", f.gotName, f.gotUser)
				}
			},
		},
		{
			name: "renombrar segmento pasa el id del path y el nombre", method: http.MethodPatch, path: "/api/v1/segments/" + seg, ctype: validJSON, body: `{"name":"  Oficina  "}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotSegmentID != seg || f.gotName != "  Oficina  " || f.gotUser != "user-1" {
					t.Fatalf("segmento = %q, nombre = %q, user = %q", f.gotSegmentID, f.gotName, f.gotUser)
				}
			},
		},
		{
			name: "borrar segmento pasa el id del path", method: http.MethodDelete, path: "/api/v1/segments/" + seg, wantStatus: 204,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotSegmentID != seg || f.gotUser != "user-1" {
					t.Fatalf("segmento = %q, user = %q; want %q y user-1", f.gotSegmentID, f.gotUser, seg)
				}
			},
		},
		{
			name: "tablero pasa el segmento de la query", method: http.MethodGet, path: "/api/v1/kanban?segment_id=" + seg, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if want := (kanban.Filter{SegmentID: &seg}); !reflect.DeepEqual(f.gotFilter, want) {
					t.Fatalf("filtro = %+v, want %+v", f.gotFilter, want)
				}
			},
		},
		{
			name: "tablero pasa show_paused=true de la query", method: http.MethodGet, path: "/api/v1/kanban?show_paused=true", wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if want := (kanban.Filter{ShowPaused: true}); !reflect.DeepEqual(f.gotFilter, want) {
					t.Fatalf("filtro = %+v, want %+v", f.gotFilter, want)
				}
			},
		},
		{
			name: "tablero pasa show_paused=false de la query", method: http.MethodGet, path: "/api/v1/kanban?show_paused=false", wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if want := (kanban.Filter{}); !reflect.DeepEqual(f.gotFilter, want) {
					t.Fatalf("filtro = %+v, want %+v", f.gotFilter, want)
				}
			},
		},
		{
			name: "guardar filtros pasa null, uuid y show_paused en su campo", method: http.MethodPut, path: "/api/v1/kanban/filters", ctype: validJSON, body: `{"segment_id":null,"project_id":"` + proj + `","show_paused":true}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if want := (kanban.Filter{ProjectID: &proj, ShowPaused: true}); !reflect.DeepEqual(f.gotFilter, want) || f.gotUser != "user-1" {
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
				if f.gotName != "Taller" || f.gotColorSent {
					t.Fatalf("nombre = %q, color enviado = %v; want Taller y sin color (el servicio lo pone en stone)", f.gotName, f.gotColorSent)
				}
			},
		},
		{
			name: "crear contexto pasa el color vacío sin cambiarlo", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller","color":""}`, wantStatus: 201,
			check: func(t *testing.T, f *fakeKanban) {
				if !f.gotColorSent || f.gotColor != "" {
					t.Fatalf("color enviado = %v, color = %q; want \"\" explícito (el servicio lo rechaza)", f.gotColorSent, f.gotColor)
				}
			},
		},
		{
			name: "crear contexto con color pasa nombre y color", method: http.MethodPost, path: "/api/v1/contexts", ctype: validJSON, body: `{"name":"Taller","color":"celeste"}`, wantStatus: 201,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotName != "Taller" || f.gotColor != "celeste" {
					t.Fatalf("nombre = %q, color = %q; want Taller y celeste", f.gotName, f.gotColor)
				}
			},
		},
		{
			name: "cambiar color pasa el id del path y el color, sin nombre", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"color":"violet"}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotContext != contextID || f.gotColor != "violet" || f.gotName != "" {
					t.Fatalf("contexto = %q, color = %q, nombre = %q; want %q, violet y vacío", f.gotContext, f.gotColor, f.gotName, contextID)
				}
			},
		},
		{
			name: "renombrar contexto pasa el id del path y el nombre", method: http.MethodPatch, path: "/api/v1/contexts/" + contextID, ctype: validJSON, body: `{"name":"  Taller  "}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotContext != contextID || f.gotName != "  Taller  " || f.gotUser != "user-1" {
					t.Fatalf("contexto = %q, nombre = %q, user = %q", f.gotContext, f.gotName, f.gotUser)
				}
			},
		},
		{
			name: "borrar contexto pasa el id del path", method: http.MethodDelete, path: "/api/v1/contexts/" + contextID, wantStatus: 204,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotContext != contextID || f.gotUser != "user-1" {
					t.Fatalf("contexto = %q, user = %q; want %q y user-1", f.gotContext, f.gotUser, contextID)
				}
			},
		},
		{
			name: "postergar pasa el id del path, la fecha y el motivo tal como llegaron", method: http.MethodPost, path: "/api/v1/projects/" + proj + "/postponements", ctype: validJSON, body: `{"new_date":"2027-03-31","reason":"  Se retrasó  "}`, wantStatus: 201,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotProjectID != proj || f.gotNewDate != "2027-03-31" || f.gotReason != "  Se retrasó  " || f.gotUser != "user-1" {
					t.Fatalf("proyecto = %q, fecha = %q, motivo = %q, user = %q; want %q, 2027-03-31, \"  Se retrasó  \" y user-1", f.gotProjectID, f.gotNewDate, f.gotReason, f.gotUser, proj)
				}
			},
		},
		{
			name: "proyectos pasa el status paused de la query", method: http.MethodGet, path: "/api/v1/projects?status=paused", wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotStatus == nil || *f.gotStatus != inbox.ProjectPaused {
					t.Fatalf("status = %v, want paused", f.gotStatus)
				}
			},
		},
		{
			name: "proyectos sin status no filtra", method: http.MethodGet, path: "/api/v1/projects", wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotStatus != nil || f.gotUser != "user-1" {
					t.Fatalf("status = %v, user = %q; want nil y user-1", f.gotStatus, f.gotUser)
				}
			},
		},
		{
			name: "proyectos pasa el status de la query", method: http.MethodGet, path: "/api/v1/projects?status=archived", wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotStatus == nil || *f.gotStatus != inbox.ProjectArchived {
					t.Fatalf("status = %v, want archived", f.gotStatus)
				}
			},
		},
		{
			name: "editar proyecto pasa el id del path, el título y la descripción tal como llegaron", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"  Renovar la licencia  ","description":"  Llamar a sistemas  "}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				want := inbound.EditProjectCommand{Title: "  Renovar la licencia  ", Description: strPtr("  Llamar a sistemas  ")}
				if !reflect.DeepEqual(f.gotEditProject, want) || f.gotProjectID != kanbanProjectID || f.gotUser != "user-1" {
					t.Fatalf("comando = %+v, proyecto = %q, user = %q; want %+v, el id del path y user-1", f.gotEditProject, f.gotProjectID, f.gotUser, want)
				}
			},
		},
		{
			name: "editar proyecto con description null la pasa vacía, que la quita", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"Renovar la licencia","description":null}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				want := inbound.EditProjectCommand{Title: "Renovar la licencia", Description: strPtr("")}
				if !reflect.DeepEqual(f.gotEditProject, want) {
					t.Fatalf("comando = %+v, want %+v", f.gotEditProject, want)
				}
			},
		},
		{
			name: "editar proyecto sin description la pasa ausente, que el caso de uso rechaza", method: http.MethodPut, path: "/api/v1/projects/" + kanbanProjectID, ctype: validJSON, body: `{"title":"Renovar la licencia"}`, wantStatus: 200,
			check: func(t *testing.T, f *fakeKanban) {
				if want := (inbound.EditProjectCommand{Title: "Renovar la licencia"}); !reflect.DeepEqual(f.gotEditProject, want) {
					t.Fatalf("comando = %+v, want %+v", f.gotEditProject, want)
				}
			},
		},
		{
			name: "borrar proyecto pasa el id del path", method: http.MethodDelete, path: "/api/v1/projects/" + kanbanProjectID, wantStatus: 204,
			check: func(t *testing.T, f *fakeKanban) {
				if f.gotProjectID != kanbanProjectID || f.gotUser != "user-1" {
					t.Fatalf("proyecto = %q, user = %q; want %q y user-1", f.gotProjectID, f.gotUser, kanbanProjectID)
				}
			},
		},
		{
			name: "crear proyecto pasa los campos y canoniza el segmento", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"  Viaje  ","segment_id":"` + strings.ToUpper(seg) + `","status":"future","description":"Reservar","target_date":"2027-03-15"}`, wantStatus: 201,
			check: func(t *testing.T, f *fakeKanban) {
				future, date := "future", "2027-03-15"
				want := inbound.CreateProjectCommand{Title: "  Viaje  ", SegmentID: seg, Status: &future, Description: "Reservar", TargetDate: &date}
				if !reflect.DeepEqual(f.gotProject, want) || f.gotUser != "user-1" {
					t.Fatalf("comando = %+v, user = %q; want %+v y user-1", f.gotProject, f.gotUser, want)
				}
			},
		},
		{
			name: "crear proyecto sin opcionales los pasa ausentes", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Viaje","segment_id":"` + seg + `","status":null,"target_date":null}`, wantStatus: 201,
			check: func(t *testing.T, f *fakeKanban) {
				if want := (inbound.CreateProjectCommand{Title: "Viaje", SegmentID: seg}); !reflect.DeepEqual(f.gotProject, want) {
					t.Fatalf("comando = %+v, want %+v", f.gotProject, want)
				}
			},
		},
		{
			name: "crear proyecto con status y fecha vacíos los pasa explícitos", method: http.MethodPost, path: "/api/v1/projects", ctype: validJSON, body: `{"title":"Viaje","segment_id":"` + seg + `","status":"","target_date":""}`, wantStatus: 201,
			check: func(t *testing.T, f *fakeKanban) {
				empty := ""
				if want := (inbound.CreateProjectCommand{Title: "Viaje", SegmentID: seg, Status: &empty, TargetDate: &empty}); !reflect.DeepEqual(f.gotProject, want) {
					t.Fatalf("comando = %+v, want %+v", f.gotProject, want)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeKanban{created: inbox.Context{ID: contextID, Code: kanban.CustomContextCode(contextID), Name: "Taller"}}
			h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
			rec := do(h, tt.method, tt.path, tt.ctype, tt.body, nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			tt.check(t, fake)
		})
	}
}

// POST /projects exige Content-Type JSON: otro tipo es 400 y no llega al caso de uso.
func TestKanbanCreateProjectRejectsNonJSON(t *testing.T) {
	t.Parallel()
	fake := &fakeKanban{}
	h := NewRouter(testDeps(RouterDeps{Kanban: fake}))
	rec := do(h, http.MethodPost, "/api/v1/projects", "text/plain", `{"title":"Armar el huerto","segment_id":"`+kanbanSegmentID+`"}`, nil, map[string]string{"Authorization": bearerGood})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
	if fake.calls != 0 {
		t.Fatalf("la petición mala llegó al caso de uso")
	}
}

func (f *fakeKanban) LinkProject(_ context.Context, userID, projectID string, areaIDs, goalIDs []string) (inbox.Project, error) {
	f.calls++
	f.gotUser, f.gotProjectID, f.gotLinkAreas, f.gotLinkGoals = userID, projectID, areaIDs, goalIDs
	return f.project, f.err
}

// checkLinkArgs exige que el caso de uso reciba exactamente esos ids y devuelva el proyecto del fake con su vínculo.
func checkLinkArgs(wantAreas, wantGoals []string) func(*testing.T, *fakeKanban, string) {
	return func(t *testing.T, f *fakeKanban, body string) {
		t.Helper()
		if f.calls != 1 || f.gotUser != "user-1" || !reflect.DeepEqual(f.gotLinkAreas, wantAreas) || !reflect.DeepEqual(f.gotLinkGoals, wantGoals) || f.gotProjectID != kanbanProjectID {
			t.Fatalf("llamadas = %d, areas = %v, goals = %v, proyecto = %q", f.calls, f.gotLinkAreas, f.gotLinkGoals, f.gotProjectID)
		}
		var got projectBody
		if err := json.Unmarshal([]byte(body), &got); err != nil || !slices.Equal(got.AreaIDs, f.project.AreaIDs) || !slices.Equal(got.GoalIDs, f.project.GoalIDs) {
			t.Fatalf("body = %s (%v)", body, err)
		}
	}
}
