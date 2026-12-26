package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

type weeklyReviewHandler struct {
	errorWriter
	weeklyReviews inbound.WeeklyReviews
}

// registerWeeklyReviews monta las rutas de la revisión semanal (RN-48 a RN-50).
func registerWeeklyReviews(mux chi.Router, logger *slog.Logger, svc inbound.WeeklyReviews) {
	h := &weeklyReviewHandler{errorWriter: errorWriter{logger: logger}, weeklyReviews: svc}
	mux.Get("/api/v1/weekly-reviews", h.listWeeklyReviews)
	mux.Put("/api/v1/weekly-reviews/{week_start}", h.putWeeklyReview)
}

// reviewListBody son las revisiones guardadas y las dos semanas editables.
type reviewListBody struct {
	CurrentWeekStart string       `json:"current_week_start"`
	NextWeekStart    string       `json:"next_week_start"`
	Reviews          []reviewBody `json:"reviews"`
}

type reviewBody struct {
	WeekStart string              `json:"week_start"`
	Checklist reviewChecklistBody `json:"checklist"`
	Goals     []reviewGoalBody    `json:"goals"`
}

// reviewChecklistBody va en el mismo orden que weeklyreview.Checklist: se convierten con un cast.
type reviewChecklistBody struct {
	InboxEmpty         bool  `json:"inbox_empty"`
	ProjectsNextAction bool  `json:"projects_next_action"`
	WaitingReviewed    bool  `json:"waiting_reviewed"`
	RemindersReviewed  *bool `json:"reminders_reviewed"`
	PausedReviewed     bool  `json:"paused_reviewed"`
	NotesPlaced        *bool `json:"notes_placed"`
	GoalsReviewed      bool  `json:"goals_reviewed"`
	GoalsHaveActions   *bool `json:"goals_have_actions"`
}

type reviewGoalBody struct {
	ID           string             `json:"id"`
	Title        string             `json:"title"`
	Progress     int                `json:"progress"`
	Actions      []reviewActionBody `json:"actions"`
	ActionsDone  int                `json:"actions_done"`
	ActionsTotal int                `json:"actions_total"`
	AreaIDs      []string           `json:"area_ids"`
	GoalIDs      []string           `json:"goal_ids"`
}

// reviewActionBody va en el mismo orden que weeklyreview.GoalAction: se convierten con un cast.
type reviewActionBody struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	ProjectTitle *string `json:"project_title"`
	Done         bool    `json:"done"`
}

// reviewRequest: los dos campos son obligatorios (el PUT es la revisión completa de la semana).
type reviewRequest struct {
	Checklist *reviewChecklistRequest `json:"checklist"`
	Goals     []reviewGoalRequest     `json:"goals"`
}

// reviewChecklistRequest: el spec exige los ocho pasos; *bool distingue el ausente (o null) de false.
type reviewChecklistRequest struct {
	InboxEmpty         *bool `json:"inbox_empty"`
	ProjectsNextAction *bool `json:"projects_next_action"`
	WaitingReviewed    *bool `json:"waiting_reviewed"`
	RemindersReviewed  *bool `json:"reminders_reviewed"`
	PausedReviewed     *bool `json:"paused_reviewed"`
	NotesPlaced        *bool `json:"notes_placed"`
	GoalsReviewed      *bool `json:"goals_reviewed"`
	GoalsHaveActions   *bool `json:"goals_have_actions"`
}

// reviewGoalRequest: título y avance son obligatorios; los punteros distinguen el ausente del "" y del 0. Sin id (o null) la meta es nueva; una lista ausente o null es vacía.
type reviewGoalRequest struct {
	ID        *string  `json:"id"`
	Title     *string  `json:"title"`
	Progress  *int     `json:"progress"`
	ActionIDs []string `json:"action_ids"`
	AreaIDs   []string `json:"area_ids"`
	GoalIDs   []string `json:"goal_ids"`
}

// toGoal arma la meta con los ids en forma canónica (linkIDs). Devuelve false si trae un id de meta que no es un uuid: no puede pasar por meta nueva.
func (g reviewGoalRequest) toGoal() (weeklyreview.Goal, bool) {
	out := weeklyreview.Goal{Title: *g.Title, Progress: *g.Progress, AreaIDs: linkIDs(g.AreaIDs), GoalIDs: linkIDs(g.GoalIDs)}
	actionIDs := linkIDs(g.ActionIDs)
	out.Actions = make([]weeklyreview.GoalAction, len(actionIDs))
	for i, id := range actionIDs {
		out.Actions[i].ID = id
	}
	ok := true
	if g.ID != nil {
		out.ID, ok = canonicalUUID(*g.ID)
	}
	return out, ok
}

// toChecklist copia los pasos y suma un error por cada uno que falte.
func (r reviewChecklistRequest) toChecklist(errs []fieldError) (weeklyreview.Checklist, []fieldError) {
	var out weeklyreview.Checklist
	var remindersReviewed, notesPlaced, goalsHaveActions bool
	for _, c := range []struct {
		name string
		in   *bool
		out  *bool
	}{
		{"inbox_empty", r.InboxEmpty, &out.InboxEmpty},
		{"projects_next_action", r.ProjectsNextAction, &out.ProjectsNextAction},
		{"waiting_reviewed", r.WaitingReviewed, &out.WaitingReviewed},
		{"reminders_reviewed", r.RemindersReviewed, &remindersReviewed},
		{"paused_reviewed", r.PausedReviewed, &out.PausedReviewed},
		{"notes_placed", r.NotesPlaced, &notesPlaced},
		{"goals_reviewed", r.GoalsReviewed, &out.GoalsReviewed},
		{"goals_have_actions", r.GoalsHaveActions, &goalsHaveActions},
	} {
		if c.in == nil {
			errs = append(errs, fieldError{Field: "checklist." + c.name, Message: "Mandá el paso, true o false."})
			continue
		}
		*c.out = *c.in
	}
	out.RemindersReviewed = &remindersReviewed
	out.NotesPlaced = &notesPlaced
	out.GoalsHaveActions = &goalsHaveActions
	return out, errs
}

// listWeeklyReviews devuelve las revisiones guardadas del usuario y las semanas que puede editar.
func (h *weeklyReviewHandler) listWeeklyReviews(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	if scope != "" && scope != "current" {
		writeValidation(w, r, []fieldError{{Field: "scope", Message: "Usá current o dejá el parámetro sin enviar."}})
		return
	}
	list, err := h.weeklyReviews.List(r.Context(), userIDFrom(r.Context()), scope == "current")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := reviewListBody{CurrentWeekStart: list.CurrentWeekStart, NextWeekStart: list.NextWeekStart, Reviews: make([]reviewBody, 0, len(list.Reviews))}
	for _, rev := range list.Reviews {
		body.Reviews = append(body.Reviews, toReviewBody(rev))
	}
	writeJSON(w, http.StatusOK, body)
}

// putWeeklyReview guarda la revisión completa de la semana de la ruta. Los campos ausentes responden 422 antes del caso de uso; la semana y las metas las valida él.
func (h *weeklyReviewHandler) putWeeklyReview(w http.ResponseWriter, r *http.Request) {
	var body reviewRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	var errs []fieldError
	var in inbound.WeeklyReviewInput
	if body.Checklist == nil {
		errs = append(errs, fieldError{Field: "checklist", Message: "Mandá los ocho pasos de la revisión."})
	} else {
		in.Checklist, errs = body.Checklist.toChecklist(errs)
	}
	if body.Goals == nil {
		errs = append(errs, fieldError{Field: "goals", Message: "Mandá la lista de metas, vacía si no hay."})
	}
	in.Goals = make([]weeklyreview.Goal, 0, len(body.Goals))
	for _, g := range body.Goals {
		if g.Title == nil || g.Progress == nil {
			errs = append(errs, fieldError{Field: "goals", Message: "Mandá el título y el avance de cada meta."})
			break
		}
		goal, ok := g.toGoal()
		if !ok {
			errs = append(errs, fieldError{Field: "goals.id", Message: invalidGoalIDMessage})
			break
		}
		in.Goals = append(in.Goals, goal)
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	review, err := h.weeklyReviews.Put(r.Context(), userIDFrom(r.Context()), routeParam(r, "week_start"), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toReviewBody(review))
}

// toReviewBody arma la revisión de la respuesta. Goals va en [] sin metas (el spec no admite null en el array).
func toReviewBody(rev weeklyreview.Review) reviewBody {
	b := reviewBody{WeekStart: rev.WeekStart, Checklist: reviewChecklistBody(rev.Checklist), Goals: make([]reviewGoalBody, 0, len(rev.Goals))}
	for _, g := range rev.Goals {
		actions := make([]reviewActionBody, 0, len(g.Actions))
		for _, a := range g.Actions {
			actions = append(actions, reviewActionBody(a))
		}
		b.Goals = append(b.Goals, reviewGoalBody{
			ID: g.ID, Title: g.Title, Progress: g.Progress,
			Actions: actions, ActionsDone: g.ActionsDone(), ActionsTotal: len(g.Actions),
			AreaIDs: append([]string{}, g.AreaIDs...), GoalIDs: append([]string{}, g.GoalIDs...),
		})
	}
	return b
}

const invalidGoalIDMessage = "Esa meta no es de esta semana. Recargá y probá de nuevo."

// weeklyReviewFieldError dice qué campo causó un error de validación de la revisión semanal (422). Devuelve false si el error no es de validación. La semana no editable no está acá: tiene problem propio (fail).
func weeklyReviewFieldError(err error) (fieldError, bool) {
	switch {
	case errors.Is(err, weeklyreview.ErrInvalidWeekStart):
		return fieldError{Field: "week_start", Message: "El inicio de la semana tiene que ser AAAA-MM-DD, por ejemplo 2026-12-14."}, true
	case errors.Is(err, weeklyreview.ErrTooManyGoals):
		return fieldError{Field: "goals", Message: "Cargá hasta 3 metas."}, true
	case errors.Is(err, weeklyreview.ErrInvalidGoalTitle):
		return fieldError{Field: "goals.title", Message: "Escribí entre 1 y 200 caracteres."}, true
	case errors.Is(err, weeklyreview.ErrInvalidProgress):
		return fieldError{Field: "goals.progress", Message: "El avance tiene que ser un entero de 0 a 100."}, true
	case errors.Is(err, weeklyreview.ErrInvalidGoalID):
		return fieldError{Field: "goals.id", Message: invalidGoalIDMessage}, true
	case errors.Is(err, weeklyreview.ErrInvalidGoalActions):
		return fieldError{Field: "goals.action_ids", Message: "Elegí acciones tuyas, sin repetir."}, true
	case errors.Is(err, weeklyreview.ErrInvalidGoalAreas):
		return fieldError{Field: "goals.area_ids", Message: "Elegí áreas tuyas, sin repetir."}, true
	case errors.Is(err, weeklyreview.ErrInvalidGoalObjectives):
		return fieldError{Field: "goals.goal_ids", Message: "Elegí objetivos tuyos de las áreas de esa meta, sin repetir."}, true
	}
	return fieldError{}, false
}
