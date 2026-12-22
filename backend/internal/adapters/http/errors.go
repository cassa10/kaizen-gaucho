package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
)

// errorWriter lo embeben los handlers de las features del Usuario. El mapeo de errores es uno solo porque un caso de uso puede devolver errores de otro dominio: el Kanban devuelve los del Inbox.
type errorWriter struct {
	logger *slog.Logger
}

// fail traduce un error del Inbox, del Kanban, del plan del día, de las preferencias o de la revisión semanal a RFC 9457. Lo que no es de dominio se loguea con el error y el request_id, y la respuesta sale con mensaje fijo. El error no lleva el cuerpo del pedido: los wrappers del caso de uso usan textos fijos.
func (h errorWriter) fail(w http.ResponseWriter, r *http.Request, err error) {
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
	case errors.Is(err, kanban.ErrActionChanged):
		writeProblem(w, r, http.StatusConflict, "action-changed", "La acción cambió desde que la abriste. Volvé a abrirla para editarla.")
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
		h.logger.Error("request failed", "request_id", requestIDFrom(r.Context()), "err", err)
		writeProblem(w, r, http.StatusInternalServerError, "internal-error", "Error interno.")
	}
}
