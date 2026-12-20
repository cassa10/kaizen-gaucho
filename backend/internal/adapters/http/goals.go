package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/go-chi/chi/v5"
)

// goalBody lleva quarter y year siempre: null en los objetivos que no son trimestrales.
type goalBody struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	AreaID  string `json:"area_id"`
	Horizon string `json:"horizon"`
	Quarter *int   `json:"quarter"`
	Year    *int   `json:"year"`
}

func toGoalBody(g goal.Goal) goalBody {
	return goalBody{ID: g.ID, Title: g.Title, AreaID: g.AreaID, Horizon: string(g.Horizon), Quarter: g.Quarter, Year: g.Year}
}

// goalFieldError dice qué campo causó un error de validación del objetivo (422). Devuelve false si el error no es de validación.
func goalFieldError(err error) (fieldError, bool) {
	switch {
	case errors.Is(err, goal.ErrArea):
		return fieldError{Field: "area_id", Message: "Elegí un área tuya."}, true
	case errors.Is(err, goal.ErrHorizon):
		return fieldError{Field: "horizon", Message: "Elegí trimestral, mediano plazo o largo plazo."}, true
	case errors.Is(err, goal.ErrQuarter):
		return fieldError{Field: "quarter", Message: "El trimestre va de 1 a 4 y solo en los objetivos trimestrales."}, true
	case errors.Is(err, goal.ErrYear):
		return fieldError{Field: "year", Message: "El año va de 2000 a 2100 y solo en los objetivos trimestrales."}, true
	}
	return inboxFieldError(err)
}

func registerGoals(mux chi.Router, logger *slog.Logger, svc inbound.Goals, creations Creations) {
	const path = "/api/v1/goals"
	fail := func(w http.ResponseWriter, r *http.Request, err error) {
		if errors.Is(err, goal.ErrNotFound) {
			writeProblem(w, r, http.StatusNotFound, "goal-not-found", "El objetivo no existe.")
			return
		}
		// La validación junta un error por campo inválido (errors.Join).
		errs := []error{err}
		var joined interface{ Unwrap() []error }
		if errors.As(err, &joined) {
			errs = joined.Unwrap()
		}
		var fields []fieldError
		for _, e := range errs {
			if field, ok := goalFieldError(e); ok {
				fields = append(fields, field)
			}
		}
		if len(fields) > 0 {
			writeValidation(w, r, fields)
			return
		}
		errorWriter{logger: logger}.fail(w, r, err)
	}
	mux.Get(path, func(w http.ResponseWriter, r *http.Request) {
		goals, err := svc.List(r.Context(), userIDFrom(r.Context()))
		if err != nil {
			fail(w, r, err)
			return
		}
		list := make([]goalBody, len(goals))
		for i, g := range goals {
			list[i] = toGoalBody(g)
		}
		writeJSON(w, http.StatusOK, struct {
			Goals []goalBody `json:"goals"`
		}{list})
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Title   string `json:"title"`
			AreaID  string `json:"area_id"`
			Horizon string `json:"horizon"`
			Quarter *int   `json:"quarter"`
			Year    *int   `json:"year"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		// Un area_id malformado queda vacío y la validación lo informa junto a los demás campos.
		areaID, _ := canonicalUUID(in.AreaID)
		g := goal.Goal{Title: in.Title, AreaID: areaID, Horizon: goal.Horizon(in.Horizon), Quarter: in.Quarter, Year: in.Year}
		status := http.StatusCreated
		if r.Method == http.MethodPut {
			id, ok := canonicalUUID(chi.URLParam(r, "id"))
			if !ok {
				fail(w, r, goal.ErrNotFound)
				return
			}
			g.ID = id
			status = http.StatusOK
		}
		saved, err := svc.Save(r.Context(), userIDFrom(r.Context()), g)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, status, toGoalBody(saved))
	}
	mux.With(idempotent(creations)).Post(path, save)
	mux.Put(path+"/{id}", save)
	mux.Delete(path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, goal.ErrNotFound)
			return
		}
		if err := svc.Delete(r.Context(), userIDFrom(r.Context()), id); err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
