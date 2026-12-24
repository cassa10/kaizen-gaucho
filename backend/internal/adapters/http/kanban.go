package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

type kanbanHandler struct {
	errorWriter
	kanban inbound.Kanban
}

// registerKanban monta las rutas del Kanban (E4): contextos, segmentos, proyectos, acciones, Hoy, recordatorios y Algún día.
func registerKanban(mux chi.Router, logger *slog.Logger, svc inbound.Kanban, creations Creations) {
	h := &kanbanHandler{errorWriter: errorWriter{logger: logger}, kanban: svc}
	mux.With(idempotent(creations)).Post("/api/v1/contexts", h.createContext)
	mux.Patch("/api/v1/contexts/{id}", h.updateContext)
	mux.Delete("/api/v1/contexts/{id}", h.deleteContext)
	mux.Get("/api/v1/segments", h.segments)
	mux.With(idempotent(creations)).Post("/api/v1/segments", h.createSegment)
	mux.Patch("/api/v1/segments/{id}", h.renameSegment)
	mux.Delete("/api/v1/segments/{id}", h.deleteSegment)
	mux.Get("/api/v1/projects", h.projects)
	mux.With(idempotent(creations)).Post("/api/v1/projects", h.createProject)
	mux.Put("/api/v1/projects/future-order", h.reorderFutureProjects)
	mux.Get("/api/v1/projects/{id}", h.getProject)
	mux.Patch("/api/v1/projects/{id}", h.updateProject)
	mux.Put("/api/v1/projects/{id}", h.editProject)
	mux.Delete("/api/v1/projects/{id}", h.deleteProject)
	mux.Put("/api/v1/projects/{id}/link", h.linkProject)
	mux.Post("/api/v1/projects/{id}/postponements", h.postponeTargetDate)
	mux.Get("/api/v1/kanban", h.board)
	mux.Get("/api/v1/kanban/filters", h.filters)
	mux.Put("/api/v1/kanban/filters", h.saveFilters)
	mux.With(idempotent(creations)).Post("/api/v1/next-actions", h.createNextAction)
	mux.Post("/api/v1/next-actions/{id}/done", h.completeNextAction)
	mux.Patch("/api/v1/next-actions/{id}", h.updateNextAction)
	mux.Put("/api/v1/next-actions/{id}", h.editNextAction)
	mux.Get("/api/v1/today", h.today)
	mux.Get("/api/v1/reminders", h.reminders)
	mux.Get("/api/v1/reminders/counts", h.reminderCounts)
	mux.Get("/api/v1/someday", h.someday)
	mux.Post("/api/v1/next-actions/batch-done", h.batchDone)
}

type kanbanBoardBody struct {
	Groups []kanbanGroupBody `json:"groups"`
}

type kanbanGroupBody struct {
	Context contextBody        `json:"context"`
	Actions []kanbanActionBody `json:"actions"`
}

type kanbanActionBody struct {
	nextActionBody
	UpdatedAt time.Time `json:"updated_at"`
}

type nextActionBody struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Description  *string `json:"description,omitempty"`
	ContextID    string  `json:"context_id"`
	SegmentID    string  `json:"segment_id"`
	ProjectID    *string `json:"project_id"`
	SegmentName  string  `json:"segment_name"`
	Done         bool    `json:"done"`
	IsReminder   bool    `json:"is_reminder"`
	ActionDate   *string `json:"action_date"`
	Someday      bool    `json:"someday"`
	DelegatedTo  string  `json:"delegated_to,omitempty"`
	FollowUpDate *string `json:"follow_up_date,omitempty"`
}

type segmentBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type segmentListBody struct {
	Segments []segmentBody `json:"segments"`
}

type projectBody struct {
	ID             string  `json:"id"`
	SegmentID      string  `json:"segment_id"`
	Title          string  `json:"title"`
	Status         string  `json:"status"`
	Description    *string `json:"description"`
	AreaID         *string `json:"area_id"`
	GoalID         *string `json:"goal_id"`
	TargetDate     *string `json:"target_date"`
	ActionsTotal   int     `json:"actions_total"`
	ActionsDone    int     `json:"actions_done"`
	ActionsSomeday int     `json:"actions_someday"`
}

type projectListBody struct {
	Projects []projectBody `json:"projects"`
}

// postponementBody es una postergación de la fecha objetivo (RN-47). Las tres fechas salen en RFC 3339 UTC, como target_date.
type postponementBody struct {
	ID           string `json:"id"`
	PreviousDate string `json:"previous_date"`
	NewDate      string `json:"new_date"`
	Reason       string `json:"reason"`
	PostponedAt  string `json:"postponed_at"`
}

// projectDetailBody suma las acciones y las postergaciones a los campos de projectBody (embebido: el mapeo JSON es el mismo).
type projectDetailBody struct {
	projectBody
	Actions       []nextActionBody   `json:"actions"`
	Postponements []postponementBody `json:"postponements"`
}

type kanbanFiltersBody struct {
	SegmentID  *string `json:"segment_id"`
	ProjectID  *string `json:"project_id"`
	ShowPaused bool    `json:"show_paused"`
}

// kanbanFiltersRequest: los tres campos son obligatorios; RawMessage distingue ausente de null. show_paused solo admite true o false.
type kanbanFiltersRequest struct {
	SegmentID  json.RawMessage `json:"segment_id"`
	ProjectID  json.RawMessage `json:"project_id"`
	ShowPaused json.RawMessage `json:"show_paused"`
}

// updateNextActionRequest: los cinco campos son opcionales, y delegated_to y follow_up_date van solo con context_id (RN-37). Ausente y null llegan nil; que venga exactamente uno lo decide el caso de uso (kanban.ErrInvalidUpdate).
type updateNextActionRequest struct {
	ContextID    *string          `json:"context_id"`
	Today        *bool            `json:"today"`
	Tomorrow     *bool            `json:"tomorrow"`
	Reminder     *reminderRequest `json:"reminder"`
	Someday      *bool            `json:"someday"`
	DelegatedTo  *string          `json:"delegated_to"`
	FollowUpDate *string          `json:"follow_up_date"`
}

// reminderRequest: los dos campos son obligatorios. reminder_at ausente llega vacío y warn_before_hours ausente llega nil (0 es un valor válido).
type reminderRequest struct {
	ReminderAt      string `json:"reminder_at"`
	WarnBeforeHours *int   `json:"warn_before_hours"`
}

// editNextActionRequest exige title, description y la versión updated_at que leyó el cliente (RN-60).
type editNextActionRequest struct {
	Title           string  `json:"title"`
	Description     *string `json:"description"`
	UpdatedAt       string  `json:"updated_at"`
	ActionDate      *string `json:"action_date"`
	DelegatedTo     *string `json:"delegated_to"`
	FollowUpDate    *string `json:"follow_up_date"`
	ReminderAt      *string `json:"reminder_at"`
	WarnBeforeHours *int    `json:"warn_before_hours"`
}

// reminderBody es un recordatorio abierto de la lista, con su vencimiento.
type reminderBody struct {
	ID              string    `json:"id"`
	Title           string    `json:"title"`
	Description     *string   `json:"description,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
	ContextID       string    `json:"context_id"`
	SegmentID       string    `json:"segment_id"`
	ProjectID       *string   `json:"project_id"`
	ReminderAt      time.Time `json:"reminder_at"`
	WarnBeforeHours int       `json:"warn_before_hours"`
	DueStatus       string    `json:"due_status"`
}

// reminderCountsBody son los recordatorios abiertos vencidos y próximos del usuario (RN-62). Siempre enteros, nunca null.
type reminderCountsBody struct {
	Overdue  int `json:"overdue"`
	Upcoming int `json:"upcoming"`
}

// todayBody es la vista "Para hoy": la fecha local del usuario, sus acciones y Recordatorios / En Espera de hoy y de mañana.
type todayBody struct {
	Date            string            `json:"date"`
	Actions         []todayActionBody `json:"actions"`
	Waiting         []waitingBody     `json:"waiting"`
	WaitingTomorrow []waitingBody     `json:"waiting_tomorrow"`
}

// todayActionBody suma el vencimiento a la acción (embebida: el mapeo JSON es el mismo).
type todayActionBody struct {
	nextActionBody
	UpdatedAt time.Time `json:"updated_at"`
	DueStatus string    `json:"due_status"`
}

// waitingBody es un ítem de En Espera. Lo de la otra clase va en null: persona y fecha de seguimiento solo en delegadas; hora y horas de aviso solo en recordatorios; action_date en week y stale; days_pending solo en stale.
type waitingBody struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	ContextID       string     `json:"context_id"`
	Kind            string     `json:"kind"`
	DelegatedTo     *string    `json:"delegated_to"`
	FollowUpDate    *string    `json:"follow_up_date"`
	ReminderAt      *time.Time `json:"reminder_at"`
	WarnBeforeHours *int       `json:"warn_before_hours"`
	ActionDate      *string    `json:"action_date"`
	DaysPending     *int       `json:"days_pending"`
	Description     *string    `json:"description,omitempty"`
	UpdatedAt       *time.Time `json:"updated_at"`
	DueStatus       string     `json:"due_status"`
}

type batchDoneRequest struct {
	IDs []string `json:"ids"`
}

type batchDoneBody struct {
	DoneIDs []string `json:"done_ids"`
}

type reorderProjectsRequest struct {
	IDs []string `json:"ids"`
}

// contextCreateRequest: el nombre es obligatorio; el color, opcional. Ausente y null llegan nil y quedan en el por defecto; "" llega explícito y es inválido (RN-51).
type contextCreateRequest struct {
	Name  string  `json:"name"`
	Color *string `json:"color"`
}

// contextUpdateRequest: nombre y color son opcionales. Ausente y null llegan nil; que venga alguno lo decide el caso de uso (kanban.ErrInvalidContextUpdate).
type contextUpdateRequest struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

// segmentRequest es el nombre de un segmento: lo usan el alta y el renombrado.
type segmentRequest struct {
	Name string `json:"name"`
}

// updateProjectRequest: status es obligatorio; close_open_actions ausente es false (RN-31); notes es opcional (RN-72).
type updateProjectRequest struct {
	Status           string `json:"status"`
	CloseOpenActions bool   `json:"close_open_actions"`
	Notes            []struct {
		ID    string `json:"id"`
		Place struct {
			Type reading.PlaceType `json:"type"`
			ID   *string           `json:"id"`
		} `json:"place"`
	} `json:"notes"`
}

// editProjectRequest: title y description son obligatorios. Un title ausente llega vacío y el caso de uso lo rechaza (422). description va como RawMessage: ausente llega nil y el caso de uso lo rechaza (422); null la quita, como en el alta (RN-67).
type editProjectRequest struct {
	Title       string          `json:"title"`
	Description json.RawMessage `json:"description"`
}

// postponeRequest: los dos campos son obligatorios. Ausentes llegan vacíos y el caso de uso los rechaza (422).
type postponeRequest struct {
	NewDate string `json:"new_date"`
	Reason  string `json:"reason"`
}

// createNextActionRequest: los tres campos son obligatorios; un id ausente no es uuid y responde 422. delegated_to y follow_up_date van solo con el contexto Delegar (RN-37); ausente llega nil.
type createNextActionRequest struct {
	Title        string  `json:"title"`
	ContextID    string  `json:"context_id"`
	ProjectID    string  `json:"project_id"`
	DelegatedTo  *string `json:"delegated_to"`
	FollowUpDate *string `json:"follow_up_date"`
}

// createProjectRequest: status, description y target_date son opcionales. En status y target_date, ausente y null llegan nil al caso de uso y "" llega explícito (es inválido); description ausente o null llega vacía.
type createProjectRequest struct {
	Title       string  `json:"title"`
	SegmentID   string  `json:"segment_id"`
	Status      *string `json:"status"`
	Description string  `json:"description"`
	TargetDate  *string `json:"target_date"`
}

func (h *kanbanHandler) board(w http.ResponseWriter, r *http.Request) {
	var errs []fieldError
	var f kanban.Filter
	q := r.URL.Query()
	f.SegmentID, errs = optionalUUIDQuery(errs, q, "segment_id")
	f.ProjectID, errs = optionalUUIDQuery(errs, q, "project_id")
	f.ShowPaused, errs = optionalBoolQuery(errs, q, "show_paused")
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	groups, err := h.kanban.Board(r.Context(), userIDFrom(r.Context()), f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := kanbanBoardBody{Groups: make([]kanbanGroupBody, 0, len(groups))}
	for _, g := range groups {
		actions := make([]kanbanActionBody, 0, len(g.Actions))
		for _, a := range g.Actions {
			actions = append(actions, kanbanActionBody{nextActionBody: toNextActionBody(a), UpdatedAt: a.UpdatedAt.UTC()})
		}
		body.Groups = append(body.Groups, kanbanGroupBody{Context: toContextBody(g.Context), Actions: actions})
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *kanbanHandler) segments(w http.ResponseWriter, r *http.Request) {
	segs, err := h.kanban.Segments(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := segmentListBody{Segments: make([]segmentBody, 0, len(segs))}
	for _, s := range segs {
		body.Segments = append(body.Segments, segmentBody{ID: s.ID, Name: s.Name})
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *kanbanHandler) projects(w http.ResponseWriter, r *http.Request) {
	var status *inbox.ProjectStatus
	if vals := r.URL.Query()["status"]; len(vals) > 0 {
		s, err := kanban.ParseProjectStatusFilter(vals[0])
		if len(vals) > 1 { // repetido: inválido, no se queda con el primero
			err = kanban.ErrInvalidProjectStatus
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		status = &s
	}
	projs, err := h.kanban.Projects(r.Context(), userIDFrom(r.Context()), status)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := projectListBody{Projects: make([]projectBody, 0, len(projs))}
	for _, p := range projs {
		body.Projects = append(body.Projects, toProjectBody(p))
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *kanbanHandler) getProject(w http.ResponseWriter, r *http.Request) {
	d, err := h.kanban.ProjectDetail(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	actions := make([]nextActionBody, 0, len(d.Actions))
	for _, a := range d.Actions {
		actions = append(actions, toNextActionBody(a))
	}
	postponements := make([]postponementBody, 0, len(d.Postponements))
	for _, p := range d.Postponements {
		postponements = append(postponements, toPostponementBody(p))
	}
	writeJSON(w, http.StatusOK, projectDetailBody{projectBody: toProjectBody(d.Project), Actions: actions, Postponements: postponements})
}

// postponeTargetDate pospone la fecha objetivo del proyecto con un motivo (RN-47). La fecha y el motivo van al caso de uso tal cual llegaron: él los valida y responde 422 por campo.
func (h *kanbanHandler) postponeTargetDate(w http.ResponseWriter, r *http.Request) {
	var body postponeRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	p, err := h.kanban.PostponeTargetDate(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"), body.NewDate, body.Reason)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toPostponementBody(p))
}

// updateProject cambia el estado del proyecto. Acepta los cinco estados, como el filtro del listado (el alta solo admite active y future).
func (h *kanbanHandler) updateProject(w http.ResponseWriter, r *http.Request) {
	var body updateProjectRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	status, err := kanban.ParseProjectStatusFilter(body.Status)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var moves []reading.NoteMove
	for _, n := range body.Notes {
		// Un id que no es uuid queda vacío: el dominio lo rechaza.
		id, _ := canonicalUUID(n.ID)
		if n.Place.ID != nil {
			target, _ := canonicalUUID(*n.Place.ID)
			n.Place.ID = &target
		}
		moves = append(moves, reading.NoteMove{ID: id, Place: reading.Place{Type: n.Place.Type, ID: n.Place.ID}})
	}
	p, err := h.kanban.UpdateProjectStatus(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"), status, body.CloseOpenActions, moves)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toProjectBody(p))
}

// editProject reemplaza título y descripción del proyecto, en cualquier estado (RN-67). Un campo inválido o ausente responde 422 por campo, juntos; una descripción que no es texto ni null responde 400.
func (h *kanbanHandler) editProject(w http.ResponseWriter, r *http.Request) {
	var body editProjectRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	cmd := inbound.EditProjectCommand{Title: body.Title}
	if body.Description != nil {
		var desc *string
		if err := json.Unmarshal(body.Description, &desc); err != nil {
			writeBodyError(w, r, err)
			return
		}
		if desc == nil { // null: la quita
			desc = new(string)
		}
		cmd.Description = desc
	}
	p, err := h.kanban.EditProject(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"), cmd)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toProjectBody(p))
}

// deleteProject borra el proyecto en cualquier estado (RN-67). Sus acciones quedan sin proyecto y no cambian.
func (h *kanbanHandler) deleteProject(w http.ResponseWriter, r *http.Request) {
	if err := h.kanban.DeleteProject(r.Context(), userIDFrom(r.Context()), routeParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *kanbanHandler) createProject(w http.ResponseWriter, r *http.Request) {
	var body createProjectRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	// Un segment_id ausente o malformado pasa tal cual: el repo lo trata como inexistente y responde 404, como /process.
	segmentID, ok := canonicalUUID(body.SegmentID)
	if !ok {
		segmentID = body.SegmentID
	}
	cmd := inbound.CreateProjectCommand{Title: body.Title, SegmentID: segmentID, Status: body.Status, Description: body.Description, TargetDate: body.TargetDate}
	p, err := h.kanban.CreateProject(r.Context(), userIDFrom(r.Context()), cmd)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toProjectBody(p))
}

// reorderFutureProjects guarda el orden de la Bolsa (RN-44). Un id que no es uuid responde 422 antes del caso de uso; que ids sea exactamente la Bolsa del usuario lo decide el caso de uso (kanban.ErrInvalidFutureOrder, 422).
func (h *kanbanHandler) reorderFutureProjects(w http.ResponseWriter, r *http.Request) {
	var body reorderProjectsRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	// ids ausente o null llega nil; [] (Bolsa vacía) no.
	if body.IDs == nil {
		writeValidation(w, r, []fieldError{{Field: "ids", Message: "Mandá ids, con todos los proyectos de la Bolsa."}})
		return
	}
	ids := make([]string, 0, len(body.IDs))
	for _, raw := range body.IDs {
		id, ok := canonicalUUID(raw)
		if !ok {
			writeValidation(w, r, []fieldError{uuidFieldError("ids")})
			return
		}
		ids = append(ids, id)
	}
	if err := h.kanban.ReorderFutureProjects(r.Context(), userIDFrom(r.Context()), ids); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// createNextAction crea la acción en un proyecto del usuario. Los ids malformados responden 422 antes del caso de uso; el título y la delegación los valida el caso de uso.
func (h *kanbanHandler) createNextAction(w http.ResponseWriter, r *http.Request) {
	var body createNextActionRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	var errs []fieldError
	ctxID, ok := canonicalUUID(body.ContextID)
	if !ok {
		errs = append(errs, uuidFieldError("context_id"))
	}
	projID, ok := canonicalUUID(body.ProjectID)
	if !ok {
		errs = append(errs, uuidFieldError("project_id"))
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	cmd := inbound.CreateNextActionCommand{Title: body.Title, ContextID: ctxID, ProjectID: projID, DelegatedTo: body.DelegatedTo, FollowUpDate: body.FollowUpDate}
	a, err := h.kanban.CreateNextAction(r.Context(), userIDFrom(r.Context()), cmd)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toNextActionBody(a))
}

// completeNextAction marca hecha la acción. No lleva cuerpo; si ya estaba hecha responde 200 con la acción sin cambios. Un id que no es uuid responde 404, como en GET /projects/{id}.
func (h *kanbanHandler) completeNextAction(w http.ResponseWriter, r *http.Request) {
	a, err := h.kanban.CompleteNextAction(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toNextActionBody(a))
}

func (h *kanbanHandler) filters(w http.ResponseWriter, r *http.Request) {
	f, err := h.kanban.Filters(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, kanbanFiltersBody{SegmentID: f.SegmentID, ProjectID: f.ProjectID, ShowPaused: f.ShowPaused})
}

func (h *kanbanHandler) saveFilters(w http.ResponseWriter, r *http.Request) {
	var body kanbanFiltersRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	var errs []fieldError
	var f kanban.Filter
	f.SegmentID, errs = nullableUUID(errs, "segment_id", body.SegmentID)
	f.ProjectID, errs = nullableUUID(errs, "project_id", body.ProjectID)
	f.ShowPaused, errs = requiredBool(errs, "show_paused", body.ShowPaused)
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	if err := h.kanban.SaveFilters(r.Context(), userIDFrom(r.Context()), f); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, kanbanFiltersBody{SegmentID: f.SegmentID, ProjectID: f.ProjectID, ShowPaused: f.ShowPaused})
}

// today devuelve "Para hoy" con la fecha del usuario. Sin acciones, actions y waiting van en [] (el spec no admite null).
func (h *kanbanHandler) today(w http.ResponseWriter, r *http.Request) {
	view, err := h.kanban.Today(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := todayBody{Date: view.Date, Actions: make([]todayActionBody, 0, len(view.Actions)), Waiting: make([]waitingBody, 0, len(view.Waiting)), WaitingTomorrow: make([]waitingBody, 0, len(view.WaitingTomorrow))}
	for _, a := range view.Actions {
		body.Actions = append(body.Actions, todayActionBody{nextActionBody: toNextActionBody(a.NextAction), UpdatedAt: a.UpdatedAt.UTC(), DueStatus: a.DueStatus})
	}
	for _, wi := range view.Waiting {
		body.Waiting = append(body.Waiting, toWaitingBody(wi))
	}
	for _, wi := range view.WaitingTomorrow {
		body.WaitingTomorrow = append(body.WaitingTomorrow, toWaitingBody(wi))
	}
	writeJSON(w, http.StatusOK, body)
}

// toWaitingBody mapea un ítem de En Espera. reminder_at y warn_before_hours van solo en recordatorios y days_pending solo en stale: en el resto son null.
func toWaitingBody(w kanban.WaitingItem) waitingBody {
	b := waitingBody{ID: w.ID, Title: w.Title, ContextID: w.ContextID, Kind: w.Kind, DelegatedTo: w.DelegatedTo, FollowUpDate: rfc3339Ptr(w.FollowUpDate), ActionDate: rfc3339Ptr(w.ActionDate), Description: w.Description, DueStatus: w.DueStatus}
	if w.UpdatedAt != nil {
		at := w.UpdatedAt.UTC()
		b.UpdatedAt = &at
	}
	if w.Kind == kanban.WaitingReminder {
		at, warn := w.At.UTC(), w.WarnBeforeHours
		b.ReminderAt, b.WarnBeforeHours = &at, &warn
	}
	if w.Kind == kanban.WaitingStale {
		days := w.DaysPending
		b.DaysPending = &days
	}
	return b
}

// reminders devuelve los recordatorios abiertos con su vencimiento, en el orden que dio el caso de uso. Sin recordatorios, items va en [] (el spec no admite null).
func (h *kanbanHandler) reminders(w http.ResponseWriter, r *http.Request) {
	rs, err := h.kanban.Reminders(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := listBody[reminderBody]{Items: make([]reminderBody, 0, len(rs))}
	for _, rm := range rs {
		body.Items = append(body.Items, reminderBody{ID: rm.ID, Title: rm.Title, Description: rm.Description, UpdatedAt: rm.UpdatedAt.UTC(), ContextID: rm.ContextID, SegmentID: rm.SegmentID, ProjectID: rm.ProjectID, ReminderAt: rm.ReminderAt.UTC(), WarnBeforeHours: rm.WarnBeforeHours, DueStatus: rm.DueStatus})
	}
	writeJSON(w, http.StatusOK, body)
}

// reminderCounts devuelve cuántos recordatorios abiertos están vencidos y cuántos próximos (RN-62). Solo los números: el marco no pide la lista.
func (h *kanbanHandler) reminderCounts(w http.ResponseWriter, r *http.Request) {
	c, err := h.kanban.ReminderCounts(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, reminderCountsBody{Overdue: c.Overdue, Upcoming: c.Upcoming})
}

// someday devuelve las acciones abiertas en Algún día (RN-45), en el orden que dio el caso de uso. Sin acciones, items va en [] (el spec no admite null).
func (h *kanbanHandler) someday(w http.ResponseWriter, r *http.Request) {
	as, err := h.kanban.Someday(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := listBody[nextActionBody]{Items: make([]nextActionBody, 0, len(as))}
	for _, a := range as {
		body.Items = append(body.Items, toNextActionBody(a))
	}
	writeJSON(w, http.StatusOK, body)
}

// updateNextAction cambia el contexto, fija/quita la acción de "Para hoy" o de "Para mañana", reprograma un recordatorio o la manda a Algún día o la reactiva. Lo que llega va al caso de uso tal cual, la delegación incluida; que venga exactamente uno lo decide él (kanban.ErrInvalidUpdate). En reminder, la fecha y las horas de aviso son obligatorias: un faltante o una fecha mal formada responden 422 acá.
func (h *kanbanHandler) updateNextAction(w http.ResponseWriter, r *http.Request) {
	var body updateNextActionRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	var errs []fieldError
	id, ok := canonicalUUID(routeParam(r, "id"))
	if !ok {
		errs = append(errs, uuidFieldError("id"))
	}
	in := inbound.UpdateInput{Today: body.Today, Tomorrow: body.Tomorrow, Someday: body.Someday, DelegatedTo: body.DelegatedTo, FollowUpDate: body.FollowUpDate}
	if body.ContextID != nil {
		ctxID, ok := canonicalUUID(*body.ContextID)
		if !ok {
			errs = append(errs, uuidFieldError("context_id"))
		}
		in.ContextID = &ctxID
	}
	if rm := body.Reminder; rm != nil {
		at, err := time.Parse(time.RFC3339, rm.ReminderAt)
		if err != nil {
			errs = append(errs, fieldError{Field: "reminder.reminder_at", Message: reminderAtMessage})
		}
		var warn int
		if rm.WarnBeforeHours == nil {
			errs = append(errs, fieldError{Field: "reminder.warn_before_hours", Message: warnBeforeHoursMessage})
		} else {
			warn = *rm.WarnBeforeHours
		}
		in.Reminder = &inbound.ReminderInput{ReminderAt: at, WarnBeforeHours: warn}
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	if err := h.kanban.UpdateNextAction(r.Context(), userIDFrom(r.Context()), id, in); err != nil {
		// Con tomorrow el 422 del recordatorio señala ese campo; fail lo señala en today.
		if body.Tomorrow != nil && errors.Is(err, kanban.ErrReminderNotTodayable) {
			writeReminderNotTodayable(w, r, "tomorrow", "Para mañana")
			return
		}
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// editNextAction valida el formato del pedido. El caso de uso compara la versión y decide qué campos admite cada tipo de acción (RN-60).
func (h *kanbanHandler) editNextAction(w http.ResponseWriter, r *http.Request) {
	var body editNextActionRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	var errs []fieldError
	id, ok := canonicalUUID(routeParam(r, "id"))
	if !ok {
		errs = append(errs, uuidFieldError("id"))
	}
	in := inbound.EditInput{Title: body.Title, ActionDate: body.ActionDate, DelegatedTo: body.DelegatedTo, FollowUpDate: body.FollowUpDate, WarnBeforeHours: body.WarnBeforeHours}
	if body.Description == nil {
		errs = append(errs, fieldError{Field: "description", Message: "Mandá description, aunque sea vacía para borrarla."})
	} else {
		in.Description = *body.Description
	}
	if at, err := time.Parse(time.RFC3339, body.UpdatedAt); err != nil {
		errs = append(errs, fieldError{Field: "updated_at", Message: "Mandá el updated_at que leíste, en RFC 3339."})
	} else {
		in.UpdatedAt = at
	}
	if body.ReminderAt != nil {
		if at, err := time.Parse(time.RFC3339, *body.ReminderAt); err != nil {
			errs = append(errs, fieldError{Field: "reminder_at", Message: reminderAtMessage})
		} else {
			in.ReminderAt = &at
		}
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	if err := h.kanban.EditNextAction(r.Context(), userIDFrom(r.Context()), id, in); err != nil {
		// El 422 de warn_before_hours va en el campo plano del PUT; kanbanFieldError lo nombra reminder.warn_before_hours para PATCH.
		if errors.Is(err, kanban.ErrInvalidWarnBeforeHours) {
			writeValidation(w, r, []fieldError{{Field: "warn_before_hours", Message: warnBeforeHoursMessage}})
			return
		}
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeReminderNotTodayable responde el 422 de un recordatorio que se quiso fijar para hoy o para mañana: código propio y el campo (today o tomorrow) en errors[], como la validación. label es el nombre de la columna, "Para hoy" o "Para mañana".
func writeReminderNotTodayable(w http.ResponseWriter, r *http.Request, field, label string) {
	msg := "Un recordatorio no va a " + label + "."
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(validationProblem{
		problem: newProblem(r, http.StatusUnprocessableEntity, "reminder-not-todayable", msg),
		Errors:  []fieldError{{Field: field, Message: msg}},
	})
}

func (h *kanbanHandler) batchDone(w http.ResponseWriter, r *http.Request) {
	var body batchDoneRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	ids := make([]string, 0, len(body.IDs))
	for _, raw := range body.IDs {
		id, ok := canonicalUUID(raw)
		if !ok {
			writeValidation(w, r, []fieldError{uuidFieldError("ids")})
			return
		}
		ids = append(ids, id)
	}
	if err := h.kanban.BatchDone(r.Context(), userIDFrom(r.Context()), ids); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchDoneBody{DoneIDs: ids})
}

func (h *kanbanHandler) createContext(w http.ResponseWriter, r *http.Request) {
	var body contextCreateRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	c, err := h.kanban.CreateContext(r.Context(), userIDFrom(r.Context()), body.Name, body.Color)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toContextBody(c))
}

func (h *kanbanHandler) updateContext(w http.ResponseWriter, r *http.Request) {
	var body contextUpdateRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	c, err := h.kanban.UpdateContext(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"), body.Name, body.Color)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toContextBody(c))
}

func (h *kanbanHandler) deleteContext(w http.ResponseWriter, r *http.Request) {
	if err := h.kanban.DeleteContext(r.Context(), userIDFrom(r.Context()), routeParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *kanbanHandler) createSegment(w http.ResponseWriter, r *http.Request) {
	var body segmentRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	s, err := h.kanban.CreateSegment(r.Context(), userIDFrom(r.Context()), body.Name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, segmentBody{ID: s.ID, Name: s.Name})
}

func (h *kanbanHandler) renameSegment(w http.ResponseWriter, r *http.Request) {
	var body segmentRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	s, err := h.kanban.RenameSegment(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"), body.Name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, segmentBody{ID: s.ID, Name: s.Name})
}

func (h *kanbanHandler) deleteSegment(w http.ResponseWriter, r *http.Request) {
	if err := h.kanban.DeleteSegment(r.Context(), userIDFrom(r.Context()), routeParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// optionalUUIDQuery: un filtro ausente no filtra; si viene, tiene que ser uuid y una sola vez.
func optionalUUIDQuery(errs []fieldError, q url.Values, field string) (*string, []fieldError) {
	if !q.Has(field) {
		return nil, errs
	}
	id, ok := canonicalUUID(q.Get(field))
	if !ok || len(q[field]) > 1 {
		return nil, append(errs, uuidFieldError(field))
	}
	return &id, errs
}

// optionalBoolQuery: un flag ausente es false; si viene, tiene que ser true o false y una sola vez.
func optionalBoolQuery(errs []fieldError, q url.Values, field string) (bool, []fieldError) {
	if !q.Has(field) {
		return false, errs
	}
	if v := q.Get(field); len(q[field]) == 1 && (v == "true" || v == "false") {
		return v == "true", errs
	}
	return false, append(errs, boolFieldError(field))
}

// requiredBool lee un campo obligatorio que va como true o false. Ausente, null o de otro tipo suma un error.
func requiredBool(errs []fieldError, field string, raw json.RawMessage) (bool, []fieldError) {
	var v *bool
	if json.Unmarshal(raw, &v) == nil && v != nil {
		return *v, errs
	}
	return false, append(errs, boolFieldError(field))
}

func boolFieldError(field string) fieldError {
	return fieldError{Field: field, Message: "Tiene que ser true o false."}
}

// nullableUUID lee un campo obligatorio que va como uuid o null. Ausente o no uuid suma un error.
func nullableUUID(errs []fieldError, field string, raw json.RawMessage) (*string, []fieldError) {
	if string(raw) == "null" {
		return nil, errs
	}
	var v string
	if json.Unmarshal(raw, &v) == nil {
		if id, ok := canonicalUUID(v); ok {
			return &id, errs
		}
	}
	return nil, append(errs, uuidFieldError(field))
}

func uuidFieldError(field string) fieldError {
	return fieldError{Field: field, Message: "Tiene que ser un identificador válido."}
}

// canonicalUUID devuelve el uuid en minúsculas y con guiones. Se canoniza en el borde: uuid.Parse acepta formas (urn:uuid:, llaves, mayúsculas) que el servicio compara como string y Postgres puede rechazar.
func canonicalUUID(s string) (string, bool) {
	u, err := uuid.Parse(s)
	if err != nil {
		return "", false
	}
	return u.String(), true
}

func toContextBody(c inbox.Context) contextBody {
	return contextBody{ID: c.ID, Code: c.Code, Name: c.Name, Color: string(c.Color), IsSystem: c.IsSystem}
}

func toNextActionBody(a inbox.NextAction) nextActionBody {
	body := nextActionBody{ID: a.ID, Title: a.Title, Description: a.Description, ContextID: a.ContextID, SegmentID: a.SegmentID, ProjectID: a.ProjectID, SegmentName: a.SegmentName, Done: a.Done, IsReminder: a.IsReminder, ActionDate: rfc3339Ptr(a.ActionDate), Someday: a.Someday}
	if d := a.Delegation; d != nil {
		body.DelegatedTo = d.To
		body.FollowUpDate = rfc3339Ptr(&d.FollowUp)
	}
	return body
}

func toProjectBody(p inbox.Project) projectBody {
	return projectBody{ID: p.ID, SegmentID: p.SegmentID, Title: p.Title, Status: string(p.Status), Description: p.Description, AreaID: p.AreaID, GoalID: p.GoalID, TargetDate: rfc3339Ptr(p.TargetDate), ActionsTotal: p.ActionsTotal, ActionsDone: p.ActionsDone, ActionsSomeday: p.ActionsSomeday}
}

func toPostponementBody(p inbox.Postponement) postponementBody {
	return postponementBody{ID: p.ID, PreviousDate: *rfc3339Ptr(&p.PreviousDate), NewDate: *rfc3339Ptr(&p.NewDate), Reason: p.Reason, PostponedAt: *rfc3339Ptr(&p.PostponedAt)}
}

// rfc3339Ptr devuelve el instante en UTC como RFC 3339, o nil. Las fechas de calendario salen así (ADR-0014, decisión 5): el frontend las formatea con la zona del usuario.
func rfc3339Ptr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// kanbanFieldError dice qué campo causó un error de validación del Kanban (422). Devuelve false si el error no es de validación.
func kanbanFieldError(err error) (fieldError, bool) {
	switch {
	case errors.Is(err, kanban.ErrInvalidContextName), errors.Is(err, kanban.ErrInvalidSegmentName):
		return fieldError{Field: "name", Message: "Escribí entre 1 y 60 caracteres."}, true
	case errors.Is(err, reading.ErrNoteMoves):
		return fieldError{Field: "notes", Message: "Una de las notas o su nuevo lugar ya no está disponible. Revisá la lista y probá de nuevo."}, true
	case errors.Is(err, kanban.ErrInvalidContextColor):
		return fieldError{Field: "color", Message: "Elegí uno de los siete colores de la paleta."}, true
	case errors.Is(err, kanban.ErrInvalidContextUpdate):
		return fieldError{Field: "name", Message: "Enviá un nombre, un color o los dos."}, true
	case errors.Is(err, kanban.ErrSegmentNameTaken):
		return fieldError{Field: "name", Message: "Ya tenés un segmento con ese nombre."}, true
	case errors.Is(err, kanban.ErrInvalidLinkArea):
		return fieldError{Field: "area_id", Message: "Elegí un área tuya."}, true
	case errors.Is(err, kanban.ErrInvalidLinkGoal):
		return fieldError{Field: "goal_id", Message: "Elegí un objetivo tuyo de esa área."}, true
	case errors.Is(err, kanban.ErrInvalidBatch):
		return fieldError{Field: "ids", Message: "Elegí de 2 a 10 acciones, sin repetir."}, true
	case errors.Is(err, kanban.ErrBatchNotEligible):
		return fieldError{Field: "ids", Message: "Solo podés marcar como hechas acciones pendientes del contexto Menos de 10 min."}, true
	case errors.Is(err, kanban.ErrInvalidFutureOrder):
		return fieldError{Field: "ids", Message: "Mandá todos los proyectos de la Bolsa, una sola vez cada uno."}, true
	case errors.Is(err, kanban.ErrInvalidProjectTitle):
		return fieldError{Field: "title", Message: "Escribí entre 1 y 200 caracteres."}, true
	case errors.Is(err, kanban.ErrInvalidProjectStatus):
		return fieldError{Field: "status", Message: "El estado del proyecto no es válido."}, true
	case errors.Is(err, kanban.ErrInvalidProjectDescription):
		return fieldError{Field: "description", Message: "La descripción admite hasta 5000 caracteres, sin caracteres NUL."}, true
	case errors.Is(err, kanban.ErrInvalidActionDescription):
		return fieldError{Field: "description", Message: "La descripción admite hasta 5000 caracteres, sin caracteres NUL."}, true
	case errors.Is(err, kanban.ErrInvalidActionDate):
		return fieldError{Field: "action_date", Message: "La fecha tiene que ser AAAA-MM-DD, por ejemplo 2026-12-15."}, true
	case errors.Is(err, kanban.ErrActionDateNotAllowed):
		return fieldError{Field: "action_date", Message: "Solo una acción común puede ir a Para hoy o a Para mañana."}, true
	case errors.Is(err, kanban.ErrInvalidTargetDate):
		return fieldError{Field: "target_date", Message: "La fecha tiene que ser AAAA-MM-DD, por ejemplo 2026-12-15."}, true
	case errors.Is(err, kanban.ErrInvalidNewDate):
		return fieldError{Field: "new_date", Message: "La nueva fecha tiene que ser AAAA-MM-DD, por ejemplo 2026-12-15."}, true
	case errors.Is(err, kanban.ErrInvalidPostponementDate):
		return fieldError{Field: "new_date", Message: "La nueva fecha tiene que ser posterior a la fecha objetivo actual."}, true
	case errors.Is(err, kanban.ErrInvalidPostponementReason):
		return fieldError{Field: "reason", Message: "Escribí el motivo, de 1 a 500 caracteres y sin caracteres NUL."}, true
	case errors.Is(err, kanban.ErrInvalidUpdate):
		return fieldError{Field: "context_id", Message: "Enviá context_id, today, tomorrow, reminder o someday, uno solo. La persona y la fecha de Delegar van solo con context_id y no cuentan como campo."}, true
	case errors.Is(err, kanban.ErrInvalidWarnBeforeHours):
		return fieldError{Field: "reminder.warn_before_hours", Message: warnBeforeHoursMessage}, true
	}
	return fieldError{}, false
}

// linkField es un campo del vínculo: en el cuerpo es obligatorio, pero puede ser null. set distingue el null del ausente.
type linkField struct {
	set bool
	val *string
}

func (f *linkField) UnmarshalJSON(b []byte) error {
	f.set = true
	return json.Unmarshal(b, &f.val)
}

// id devuelve el uuid canónico, nil si el campo es null, y "" si falta o no es un uuid: el caso de uso lo rechaza (422).
func (f linkField) id() *string {
	if !f.set {
		return new(string)
	}
	if f.val == nil {
		return nil
	}
	id, _ := canonicalUUID(*f.val)
	return &id
}

// linkProjectRequest: area_id y goal_id son obligatorios, null incluido.
type linkProjectRequest struct {
	AreaID linkField `json:"area_id"`
	GoalID linkField `json:"goal_id"`
}

// linkProject reemplaza el vínculo del proyecto con un área y un objetivo (RN-57). Un id que no es uuid responde 422 por campo, junto con el resto.
func (h *kanbanHandler) linkProject(w http.ResponseWriter, r *http.Request) {
	var body linkProjectRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	p, err := h.kanban.LinkProject(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"), body.AreaID.id(), body.GoalID.id())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toProjectBody(p))
}
