package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

type dailyPlanHandler struct {
	errorWriter
	dailyPlans inbound.DailyPlans
}

// registerDailyPlans monta las rutas del plan del día (RN-35).
func registerDailyPlans(mux chi.Router, logger *slog.Logger, svc inbound.DailyPlans) {
	h := &dailyPlanHandler{errorWriter: errorWriter{logger: logger}, dailyPlans: svc}
	mux.Get("/api/v1/daily-plans/{date}", h.getDailyPlan)
	mux.Put("/api/v1/daily-plans/{date}", h.putDailyPlan)
}

// dailyPlanBody es el plan del día: la fecha, la Roca y las secundarias con su estado y el ritual.
type dailyPlanBody struct {
	Date      string              `json:"date"`
	Rock      *dailyPlanItemBody  `json:"rock"`
	Secondary []dailyPlanItemBody `json:"secondary"`
	Ritual    dailyPlanRitualBody `json:"ritual"`
}

// dailyPlanItemBody va en el mismo orden que dailyplan.Item: se convierten con un cast.
type dailyPlanItemBody struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	ContextID string `json:"context_id"`
	Done      bool   `json:"done"`
	DueStatus string `json:"due_status"`
}

// dailyPlanRitualBody va en el mismo orden que dailyplan.Ritual: se convierten con un cast.
type dailyPlanRitualBody struct {
	Calendar         bool `json:"calendar"`
	FreeTime         bool `json:"free_time"`
	Inbox            bool `json:"inbox"`
	Waiting          bool `json:"waiting"`
	WeeklyPriorities bool `json:"weekly_priorities"`
	NextActions      bool `json:"next_actions"`
}

// dailyPlanRequest: los tres campos son obligatorios (el PUT es el plan completo); RawMessage distingue rock_id ausente de null.
type dailyPlanRequest struct {
	RockID       json.RawMessage         `json:"rock_id"`
	SecondaryIDs []string                `json:"secondary_ids"`
	Ritual       *dailyPlanRitualRequest `json:"ritual"`
}

// dailyPlanRitualRequest: el spec exige las seis casillas; *bool distingue la ausente (o null) de false.
type dailyPlanRitualRequest struct {
	Calendar         *bool `json:"calendar"`
	FreeTime         *bool `json:"free_time"`
	Inbox            *bool `json:"inbox"`
	Waiting          *bool `json:"waiting"`
	WeeklyPriorities *bool `json:"weekly_priorities"`
	NextActions      *bool `json:"next_actions"`
}

// toRitual copia las casillas y suma un error por cada una que falte.
func (r dailyPlanRitualRequest) toRitual(errs []fieldError) (dailyplan.Ritual, []fieldError) {
	var out dailyplan.Ritual
	for _, c := range []struct {
		name string
		in   *bool
		out  *bool
	}{
		{"calendar", r.Calendar, &out.Calendar},
		{"free_time", r.FreeTime, &out.FreeTime},
		{"inbox", r.Inbox, &out.Inbox},
		{"waiting", r.Waiting, &out.Waiting},
		{"weekly_priorities", r.WeeklyPriorities, &out.WeeklyPriorities},
		{"next_actions", r.NextActions, &out.NextActions},
	} {
		if c.in == nil {
			errs = append(errs, fieldError{Field: "ritual." + c.name, Message: "Mandá la casilla, true o false."})
			continue
		}
		*c.out = *c.in
	}
	return out, errs
}

// getDailyPlan devuelve el plan de la fecha de la ruta. La fecha la valida el caso de uso (dailyplan.ErrInvalidDate).
func (h *dailyPlanHandler) getDailyPlan(w http.ResponseWriter, r *http.Request) {
	view, err := h.dailyPlans.Get(r.Context(), userIDFrom(r.Context()), routeParam(r, "date"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDailyPlanBody(view))
}

// putDailyPlan guarda el plan completo de la fecha. Los ids malformados y los campos ausentes responden 422 antes del caso de uso; las reglas del plan las decide él.
func (h *dailyPlanHandler) putDailyPlan(w http.ResponseWriter, r *http.Request) {
	var body dailyPlanRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	var errs []fieldError
	var in inbound.DailyPlanInput
	in.RockID, errs = nullableUUID(errs, "rock_id", body.RockID)
	if body.SecondaryIDs == nil {
		errs = append(errs, fieldError{Field: "secondary_ids", Message: "Mandá la lista de secundarias, vacía si no hay."})
	}
	in.SecondaryIDs = make([]string, 0, len(body.SecondaryIDs))
	for _, raw := range body.SecondaryIDs {
		id, ok := canonicalUUID(raw)
		if !ok {
			errs = append(errs, uuidFieldError("secondary_ids"))
			break
		}
		in.SecondaryIDs = append(in.SecondaryIDs, id)
	}
	if body.Ritual == nil {
		errs = append(errs, fieldError{Field: "ritual", Message: "Mandá el ritual con sus seis pasos."})
	} else {
		in.Ritual, errs = body.Ritual.toRitual(errs)
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	view, err := h.dailyPlans.Put(r.Context(), userIDFrom(r.Context()), routeParam(r, "date"), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDailyPlanBody(view))
}

// toDailyPlanBody arma la respuesta. Secondary va en [] sin secundarias y rock en null sin Roca (el spec no admite null en el array).
func toDailyPlanBody(v dailyplan.View) dailyPlanBody {
	b := dailyPlanBody{Date: v.Date, Secondary: make([]dailyPlanItemBody, 0, len(v.Secondary)), Ritual: dailyPlanRitualBody(v.Ritual)}
	if v.Rock != nil {
		rock := dailyPlanItemBody(*v.Rock)
		b.Rock = &rock
	}
	for _, s := range v.Secondary {
		b.Secondary = append(b.Secondary, dailyPlanItemBody(s))
	}
	return b
}

// dailyPlanFieldError dice qué campo causó un error de validación del plan del día (422). Devuelve false si el error no es de validación.
func dailyPlanFieldError(err error) (fieldError, bool) {
	switch {
	case errors.Is(err, dailyplan.ErrInvalidDate):
		return fieldError{Field: "date", Message: "La fecha tiene que ser AAAA-MM-DD, por ejemplo 2026-12-15."}, true
	case errors.Is(err, dailyplan.ErrTooManySecondaries):
		return fieldError{Field: "secondary_ids", Message: "Elegí no más acciones secundarias que tu máximo."}, true
	case errors.Is(err, dailyplan.ErrDuplicateSecondary):
		return fieldError{Field: "secondary_ids", Message: "No repitas acciones secundarias."}, true
	case errors.Is(err, dailyplan.ErrRockAsSecondary):
		return fieldError{Field: "secondary_ids", Message: "La Roca no puede ser también secundaria."}, true
	case errors.Is(err, dailyplan.ErrFreeTimeWithoutCalendar):
		return fieldError{Field: "ritual.free_time", Message: "Tildá el calendario para anotar el tiempo libre."}, true
	}
	return fieldError{}, false
}
