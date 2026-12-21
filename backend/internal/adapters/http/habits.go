package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	habitapp "github.com/cassa10/kaizen-gaucho/backend/internal/app/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/go-chi/chi/v5"
)

type habitBody struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Frequency habit.Frequency `json:"frequency"`
	GoalDays  int             `json:"goal_days"`
}

func registerHabits(mux chi.Router, logger *slog.Logger, svc *habitapp.Service, creations Creations) {
	const path = "/api/v1/habits"
	errs := errorWriter{logger: logger}
	mux.Get(path, func(w http.ResponseWriter, r *http.Request) {
		habits, err := svc.List(r.Context(), userIDFrom(r.Context()))
		if err != nil {
			errs.fail(w, r, err)
			return
		}
		list := make([]habitBody, len(habits))
		for i, h := range habits {
			list[i] = habitBody(h)
		}
		writeJSON(w, http.StatusOK, struct {
			Habits []habitBody `json:"habits"`
		}{list})
	})
	mux.With(idempotent(creations)).Post(path, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name      string          `json:"name"`
			Frequency habit.Frequency `json:"frequency"`
			GoalDays  json.RawMessage `json:"goal_days"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		// Un objetivo ausente, nulo o no entero se informa junto con los otros campos inválidos.
		var days int
		if err := json.Unmarshal(in.GoalDays, &days); err != nil {
			days = 0
		}
		saved, err := svc.Create(r.Context(), userIDFrom(r.Context()), habit.Habit{
			Name: in.Name, Frequency: in.Frequency, GoalDays: days,
		})
		if err != nil {
			fields := habitFieldErrors(err, in.Frequency)
			if len(fields) != 0 {
				writeValidation(w, r, fields)
				return
			}
			errs.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, habitBody(saved))
	})
}

func habitFieldErrors(err error, frequency habit.Frequency) []fieldError {
	var fields []fieldError
	if errors.Is(err, inbox.ErrInvalidTitle) {
		fields = append(fields, fieldError{Field: "name", Message: "Escribí entre 1 y 200 caracteres."})
	}
	if errors.Is(err, habit.ErrFrequency) {
		fields = append(fields, fieldError{Field: "frequency", Message: "Elegí una frecuencia semanal o mensual."})
	}
	if errors.Is(err, habit.ErrGoalDays) {
		message := "Ingresá un objetivo entero de 1 a 31 días."
		if frequency == habit.Weekly {
			message = "Ingresá un objetivo entero de 1 a 7 días."
		}
		fields = append(fields, fieldError{Field: "goal_days", Message: message})
	}
	return fields
}
