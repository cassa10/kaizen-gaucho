package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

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
		today, err := svc.List(r.Context(), userIDFrom(r.Context()))
		if err != nil {
			errs.fail(w, r, err)
			return
		}
		type trackingBody struct {
			habitBody
			CompletedToday bool `json:"completed_today"`
			CompletedDays  int  `json:"completed_days"`
		}
		list := make([]trackingBody, len(today.Habits))
		for i, h := range today.Habits {
			list[i] = trackingBody{habitBody(h.Habit), h.CompletedToday, h.CompletedDays}
		}
		writeJSON(w, http.StatusOK, struct {
			Date   string         `json:"date"`
			Habits []trackingBody `json:"habits"`
		}{today.Date, list})
	})
	mux.Get(path+"/{id}/progress", func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			writeProblem(w, r, http.StatusNotFound, "habit-not-found", "No encontramos el hábito.")
			return
		}
		progress, err := svc.Progress(r.Context(), userIDFrom(r.Context()), id)
		if errors.Is(err, habit.ErrNotFound) {
			writeProblem(w, r, http.StatusNotFound, "habit-not-found", "No encontramos el hábito.")
			return
		}
		if err != nil {
			errs.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			HasRecords bool              `json:"has_records"`
			Weekly     []habitPeriodBody `json:"weekly"`
			Monthly    []habitPeriodBody `json:"monthly"`
		}{progress.HasRecords, habitPeriods(progress.Weekly), habitPeriods(progress.Monthly)})
	})
	mux.Put(path+"/{id}/today", func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			writeProblem(w, r, http.StatusNotFound, "habit-not-found", "No encontramos el hábito.")
			return
		}
		var in struct {
			Date      string `json:"date"`
			Completed *bool  `json:"completed"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		var fields []fieldError
		if date, err := time.Parse(time.DateOnly, in.Date); err != nil || date.Year() < 1 {
			fields = append(fields, fieldError{Field: "date", Message: "Usá una fecha con formato AAAA-MM-DD."})
		}
		if in.Completed == nil {
			fields = append(fields, fieldError{Field: "completed", Message: "Indicá si cumpliste el hábito."})
		}
		if len(fields) != 0 {
			writeValidation(w, r, fields)
			return
		}
		err := svc.SetToday(r.Context(), userIDFrom(r.Context()), id, in.Date, *in.Completed)
		switch {
		case errors.Is(err, habit.ErrNotFound):
			writeProblem(w, r, http.StatusNotFound, "habit-not-found", "No encontramos el hábito.")
		case errors.Is(err, habitapp.ErrDayChanged):
			writeProblem(w, r, http.StatusConflict, "habit-day-changed", "La fecha del listado ya no es hoy en tu cuenta.")
		case err != nil:
			errs.fail(w, r, err)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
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

type habitPeriodBody struct {
	StartsOn      string `json:"starts_on"`
	CompletedDays int    `json:"completed_days"`
	GoalDays      *int   `json:"goal_days"`
	InProgress    bool   `json:"in_progress"`
}

func habitPeriods(periods []habit.Period) []habitPeriodBody {
	result := make([]habitPeriodBody, len(periods))
	for i, p := range periods {
		result[i] = habitPeriodBody{p.StartsOn, p.CompletedDays, p.GoalDays, p.InProgress}
	}
	return result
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
