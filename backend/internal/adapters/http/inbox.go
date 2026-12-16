package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

type inboxHandler struct {
	logger        *slog.Logger
	svc           inbound.Inbox
	kanban        inbound.Kanban
	dailyPlans    inbound.DailyPlans
	settings      inbound.Settings
	weeklyReviews inbound.WeeklyReviews
}

// registerInbox monta las rutas del Inbox, del Kanban (E4), del plan del día, de las preferencias y de la revisión semanal. Todas exigen JWT y no se guardan en caché: son datos del Usuario.
func registerInbox(mux chi.Router, logger *slog.Logger, svc inbound.Inbox, kanbanSvc inbound.Kanban, dailyPlanSvc inbound.DailyPlans, settingsSvc inbound.Settings, weeklyReviewSvc inbound.WeeklyReviews) {
	h := &inboxHandler{logger: logger, svc: svc, kanban: kanbanSvc, dailyPlans: dailyPlanSvc, settings: settingsSvc, weeklyReviews: weeklyReviewSvc}
	mux.Get("/api/v1/inbox-items", h.list)
	mux.Post("/api/v1/inbox-items", h.capture)
	mux.Post("/api/v1/inbox-items/{id}/process", h.process)
	mux.Get("/api/v1/contexts", h.contexts)
	mux.Post("/api/v1/contexts", h.createContext)
	mux.Patch("/api/v1/contexts/{id}", h.updateContext)
	mux.Delete("/api/v1/contexts/{id}", h.deleteContext)
	mux.Get("/api/v1/segments", h.segments)
	mux.Post("/api/v1/segments", h.createSegment)
	mux.Patch("/api/v1/segments/{id}", h.renameSegment)
	mux.Delete("/api/v1/segments/{id}", h.deleteSegment)
	mux.Get("/api/v1/projects", h.projects)
	mux.Post("/api/v1/projects", h.createProject)
	mux.Put("/api/v1/projects/future-order", h.reorderFutureProjects)
	mux.Get("/api/v1/projects/{id}", h.getProject)
	mux.Patch("/api/v1/projects/{id}", h.updateProject)
	mux.Post("/api/v1/projects/{id}/postponements", h.postponeTargetDate)
	mux.Get("/api/v1/kanban", h.board)
	mux.Get("/api/v1/kanban/filters", h.filters)
	mux.Put("/api/v1/kanban/filters", h.saveFilters)
	mux.Post("/api/v1/next-actions", h.createNextAction)
	mux.Post("/api/v1/next-actions/{id}/done", h.completeNextAction)
	mux.Patch("/api/v1/next-actions/{id}", h.updateNextAction)
	mux.Get("/api/v1/today", h.today)
	mux.Get("/api/v1/reminders", h.reminders)
	mux.Get("/api/v1/someday", h.someday)
	mux.Post("/api/v1/next-actions/batch-done", h.batchDone)
	mux.Get("/api/v1/daily-plans/{date}", h.getDailyPlan)
	mux.Put("/api/v1/daily-plans/{date}", h.putDailyPlan)
	mux.Get("/api/v1/settings", h.getSettings)
	mux.Put("/api/v1/settings", h.putSettings)
	mux.Get("/api/v1/weekly-reviews", h.listWeeklyReviews)
	mux.Put("/api/v1/weekly-reviews/{week_start}", h.putWeeklyReview)
}

type inboxItemBody struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

type inboxListBody struct {
	Items []inboxItemBody `json:"items"`
	Count int             `json:"count"`
}

type processedItemBody struct {
	ID          string    `json:"id"`
	Outcome     string    `json:"outcome"`
	ProcessedAt time.Time `json:"processed_at"`
}

type contextBody struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	IsSystem bool   `json:"is_system"`
}

type listBody[T any] struct {
	Items []T `json:"items"`
}

type captureRequest struct {
	Title string `json:"title"`
}

type processRequest struct {
	Outcome         string  `json:"outcome"`
	SegmentID       string  `json:"segment_id"`
	ContextID       string  `json:"context_id"`
	ProjectStatus   string  `json:"project_status"`
	ReminderAt      string  `json:"reminder_at"`
	WarnBeforeHours *int    `json:"warn_before_hours"` // opcional: ausente llega nil y el dominio decide (reminder: 24; otro destino: 422)
	DelegatedTo     *string `json:"delegated_to"`      // opcional: solo Delegar (RN-37); ausente llega nil
	FollowUpDate    *string `json:"follow_up_date"`    // opcional: AAAA-MM-DD, solo Delegar (RN-37); ausente llega nil
}

func (h *inboxHandler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := make([]inboxItemBody, 0, len(items))
	for _, it := range items {
		body = append(body, toItemBody(it))
	}
	writeJSON(w, http.StatusOK, inboxListBody{Items: body, Count: len(body)})
}

func (h *inboxHandler) capture(w http.ResponseWriter, r *http.Request) {
	var body captureRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	item, err := h.svc.Capture(r.Context(), userIDFrom(r.Context()), body.Title)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toItemBody(item))
}

func (h *inboxHandler) process(w http.ResponseWriter, r *http.Request) {
	var body processRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	cmd := inbound.ProcessCommand{
		Outcome:         body.Outcome,
		SegmentID:       body.SegmentID,
		ContextID:       body.ContextID,
		ProjectStatus:   body.ProjectStatus,
		ReminderAt:      body.ReminderAt,
		WarnBeforeHours: body.WarnBeforeHours,
		DelegatedTo:     body.DelegatedTo,
		FollowUpDate:    body.FollowUpDate,
	}
	item, err := h.svc.Process(r.Context(), userIDFrom(r.Context()), routeParam(r, "id"), cmd)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// Un ítem procesado siempre trae processed_at: lo pone el dominio en la transición.
	writeJSON(w, http.StatusOK, processedItemBody{ID: item.ID, Outcome: string(item.Outcome), ProcessedAt: *item.ProcessedAt})
}

func (h *inboxHandler) contexts(w http.ResponseWriter, r *http.Request) {
	cs, err := h.svc.Contexts(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := listBody[contextBody]{Items: make([]contextBody, 0, len(cs))}
	for _, c := range cs {
		body.Items = append(body.Items, contextBody{ID: c.ID, Code: c.Code, Name: c.Name, Color: string(c.Color), IsSystem: c.IsSystem})
	}
	writeJSON(w, http.StatusOK, body)
}

// fail traduce un error del Inbox, del Kanban, del plan del día o de la revisión semanal a RFC 9457. Lo que no es de dominio se loguea con el error y el request_id, y la respuesta sale con mensaje fijo. El error no lleva el cuerpo del pedido: los wrappers del caso de uso usan textos fijos.
func (h *inboxHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	// errors.Join de errores de validación (CreateProject): un elemento por campo inválido.
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		var fields []fieldError
		for _, e := range joined.Unwrap() {
			if field, ok := kanbanFieldError(e); ok {
				fields = append(fields, field)
			}
		}
		if len(fields) > 0 {
			writeValidation(w, r, fields)
			return
		}
	}
	if field, ok := inboxFieldError(err); ok {
		writeValidation(w, r, []fieldError{field})
		return
	}
	if field, ok := kanbanFieldError(err); ok {
		writeValidation(w, r, []fieldError{field})
		return
	}
	if field, ok := dailyPlanFieldError(err); ok {
		writeValidation(w, r, []fieldError{field})
		return
	}
	if field, ok := settingsFieldError(err); ok {
		writeValidation(w, r, []fieldError{field})
		return
	}
	if field, ok := weeklyReviewFieldError(err); ok {
		writeValidation(w, r, []fieldError{field})
		return
	}
	var open kanban.OpenActionsError
	if errors.As(err, &open) {
		writeOpenActionsProblem(w, r, open.Count)
		return
	}
	if errors.Is(err, kanban.ErrReminderNotTodayable) {
		writeReminderNotTodayable(w, r, "today", "Para hoy")
		return
	}
	switch {
	case errors.Is(err, inbox.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "not-found", "El ítem no existe.")
	case errors.Is(err, inbox.ErrContextNotFound):
		// RN-19: un contexto ajeno responde igual que uno inexistente. Tipo propio: el cliente lo distingue del ítem ausente.
		writeProblem(w, r, http.StatusNotFound, "context-not-found", "El contexto no existe.")
	case errors.Is(err, inbox.ErrSegmentNotFound):
		// RN-19: un segmento ajeno responde igual que uno inexistente.
		writeProblem(w, r, http.StatusNotFound, "segment-not-found", "El segmento no existe.")
	case errors.Is(err, settings.ErrSegmentNotFound):
		// RN-19: un segmento de las preferencias ajeno responde igual que uno inexistente, como en el Inbox.
		writeProblem(w, r, http.StatusNotFound, "segment-not-found", "El segmento no existe.")
	case errors.Is(err, inbox.ErrProjectNotFound):
		// RN-19: un proyecto ajeno responde igual que uno inexistente.
		writeProblem(w, r, http.StatusNotFound, "project-not-found", "El proyecto no existe.")
	case errors.Is(err, inbox.ErrNextActionNotFound):
		// RN-19: una acción ajena responde igual que una inexistente.
		writeProblem(w, r, http.StatusNotFound, "next-action-not-found", "La acción no existe.")
	case errors.Is(err, inbox.ErrAlreadyProcessed):
		writeProblem(w, r, http.StatusConflict, "already-processed", "El ítem ya fue procesado.")
	case errors.Is(err, kanban.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "not-found", "El recurso no existe.")
	case errors.Is(err, kanban.ErrAlreadyDone):
		writeProblem(w, r, http.StatusConflict, "already-done", "La acción ya está hecha.")
	case errors.Is(err, kanban.ErrNoTargetDate):
		writeProblem(w, r, http.StatusConflict, "no-target-date", "El proyecto no tiene fecha objetivo: no hay nada que postergar.")
	case errors.Is(err, kanban.ErrSegmentInUse):
		writeProblem(w, r, http.StatusConflict, "segment-in-use", "El segmento lo usan proyectos o acciones.")
	case errors.Is(err, kanban.ErrLastSegment):
		writeProblem(w, r, http.StatusConflict, "last-segment", "Tiene que quedar al menos un segmento.")
	case errors.Is(err, kanban.ErrSystemContext):
		writeProblem(w, r, http.StatusConflict, "context-system", "Los contextos del sistema no se renombran ni se borran.")
	case errors.Is(err, kanban.ErrContextInUse):
		writeProblem(w, r, http.StatusConflict, "context-in-use", "Lo usan acciones: no se puede borrar.")
	case errors.Is(err, kanban.ErrNotAReminder):
		writeProblem(w, r, http.StatusUnprocessableEntity, "not-a-reminder", "La acción no es un recordatorio.")
	case errors.Is(err, dailyplan.ErrDateNotEditable):
		writeProblem(w, r, http.StatusUnprocessableEntity, "plan-date-not-editable", "Solo se edita el plan de hoy y el de mañana.")
	case errors.Is(err, weeklyreview.ErrWeekNotEditable):
		writeProblem(w, r, http.StatusUnprocessableEntity, "week-not-editable", "Solo se edita la revisión de la semana actual y la de la próxima.")
	case errors.Is(err, dailyplan.ErrActionNotPlannable):
		writeProblem(w, r, http.StatusUnprocessableEntity, "action-not-plannable", "Una acción hecha, un recordatorio, una delegada o de Algún día no se puede planear.")
	case errors.Is(err, dailyplan.ErrPlanFull):
		writeProblem(w, r, http.StatusUnprocessableEntity, "plan-full", "El plan del día no tiene lugar para otra acción secundaria.")
	case errors.Is(err, settings.ErrPlanExceedsMaxSecondaries):
		writeProblem(w, r, http.StatusUnprocessableEntity, "plan-exceeds-max-secondaries", "El plan de hoy o de mañana tiene más acciones secundarias que el máximo elegido.")
	default:
		h.logger.Error("inbox request failed", "request_id", requestIDFrom(r.Context()), "err", err)
		writeProblem(w, r, http.StatusInternalServerError, "internal-error", "Error interno.")
	}
}

// inboxFieldError dice qué campo del cuerpo causó un error de validación del Inbox (422). Devuelve false si el error no es de validación.
func inboxFieldError(err error) (fieldError, bool) {
	switch {
	case errors.Is(err, inbox.ErrInvalidTitle):
		return fieldError{Field: "title", Message: "Escribí entre 1 y 200 caracteres."}, true
	case errors.Is(err, inbox.ErrInvalidOutcome):
		return fieldError{Field: "outcome", Message: "Elegí un destino válido."}, true
	case errors.Is(err, inbox.ErrOutcomeNotInMVP):
		return fieldError{Field: "outcome", Message: "Ese destino todavía no está disponible."}, true
	case errors.Is(err, inbox.ErrSegmentRequired):
		return fieldError{Field: "segment_id", Message: "Elegí un segmento."}, true
	case errors.Is(err, inbox.ErrSegmentNotAllowed):
		return fieldError{Field: "segment_id", Message: "Este destino no lleva segmento."}, true
	case errors.Is(err, inbox.ErrContextRequired):
		return fieldError{Field: "context_id", Message: "Elegí un contexto."}, true
	case errors.Is(err, inbox.ErrContextNotAllowed):
		return fieldError{Field: "context_id", Message: "Este destino no lleva contexto."}, true
	case errors.Is(err, inbox.ErrProjectStatusRequired):
		return fieldError{Field: "project_status", Message: "Elegí el estado del proyecto: activo o en futuro."}, true
	case errors.Is(err, inbox.ErrProjectStatusNotAllowed):
		return fieldError{Field: "project_status", Message: "Este destino no lleva estado de proyecto."}, true
	case errors.Is(err, inbox.ErrInvalidProjectStatus):
		return fieldError{Field: "project_status", Message: "El estado del proyecto tiene que ser activo o en futuro."}, true
	case errors.Is(err, inbox.ErrReminderRequired):
		return fieldError{Field: "reminder_at", Message: "Elegí fecha y hora para el recordatorio."}, true
	case errors.Is(err, inbox.ErrReminderNotAllowed):
		return fieldError{Field: "reminder_at", Message: "Este destino no lleva fecha y hora de recordatorio."}, true
	case errors.Is(err, inbox.ErrInvalidReminder):
		return fieldError{Field: "reminder_at", Message: reminderAtMessage}, true
	case errors.Is(err, inbox.ErrWarnBeforeHoursNotAllowed):
		return fieldError{Field: "warn_before_hours", Message: "Este destino no lleva horas de aviso."}, true
	case errors.Is(err, inbox.ErrInvalidWarnBeforeHours):
		return fieldError{Field: "warn_before_hours", Message: warnBeforeHoursMessage}, true
	case errors.Is(err, inbox.ErrDelegatedToRequired):
		return fieldError{Field: "delegated_to", Message: "Delegar pide la persona."}, true
	case errors.Is(err, inbox.ErrFollowUpDateRequired):
		return fieldError{Field: "follow_up_date", Message: "Delegar pide la fecha de seguimiento."}, true
	case errors.Is(err, inbox.ErrDelegationNotAllowed):
		return fieldError{Field: "delegated_to", Message: "Solo Delegar lleva persona y fecha de seguimiento."}, true
	case errors.Is(err, inbox.ErrReminderNotDelegable):
		return fieldError{Field: "delegated_to", Message: "Un recordatorio no se delega."}, true
	case errors.Is(err, inbox.ErrInvalidDelegatedTo):
		return fieldError{Field: "delegated_to", Message: "Escribí entre 1 y 200 caracteres."}, true
	case errors.Is(err, inbox.ErrInvalidFollowUpDate):
		return fieldError{Field: "follow_up_date", Message: "La fecha de seguimiento tiene que ser AAAA-MM-DD."}, true
	}
	return fieldError{}, false
}

// Mensajes de reminder_at y warn_before_hours: los comparten /process y el PATCH de recordatorios.
const (
	reminderAtMessage      = "La fecha y hora tiene que estar en RFC 3339 con offset, por ejemplo 2026-12-15T10:30:00-03:00."
	warnBeforeHoursMessage = "Las horas de aviso tienen que ser un entero de 0 a 720."
)

// readJSONBody exige Content-Type application/json (defensa CSRF, ADR-0004 §11) y decodifica el cuerpo, sin campos desconocidos. Si algo falla, responde 400 (413 si el cuerpo pasa maxBodyBytes) y devuelve false.
func readJSONBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if !requireJSON(r) {
		writeProblem(w, r, http.StatusBadRequest, "invalid-content-type", "El Content-Type debe ser application/json.")
		return false
	}
	if err := decodeJSON(w, r, v); err != nil {
		writeBodyError(w, r, err)
		return false
	}
	return true
}

// decodeJSON lee un cuerpo de hasta maxBodyBytes y rechaza los campos que el spec no define.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// writeBodyError responde 413 si el cuerpo superó maxBodyBytes y 400 en cualquier otro fallo de lectura.
func writeBodyError(w http.ResponseWriter, r *http.Request, err error) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeProblem(w, r, http.StatusRequestEntityTooLarge, "payload-too-large", "El cuerpo supera el máximo de 1 MiB.")
		return
	}
	writeProblem(w, r, http.StatusBadRequest, "bad-request", "El cuerpo no es JSON válido.")
}

func toItemBody(it inbox.Item) inboxItemBody {
	return inboxItemBody{ID: it.ID, Title: it.Title, CreatedAt: it.CreatedAt}
}
