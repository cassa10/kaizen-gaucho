package http

import (
	"context"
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
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Frequency    habit.Frequency `json:"frequency"`
	GoalDays     int             `json:"goal_days"`
	Weight       *int            `json:"weight"`
	Emoji        *string         `json:"emoji"`
	ReminderTime *string         `json:"reminder_time"`
}

type habitStreakBody struct {
	Current int  `json:"current"`
	Best    int  `json:"best"`
	Paused  bool `json:"paused"`
}

func registerHabits(mux chi.Router, logger *slog.Logger, svc *habitapp.Service, creations Creations) {
	const path = "/api/v1/habits"
	errs := errorWriter{logger: logger}
	listHabits := func(archived bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			today, err := svc.List(r.Context(), userIDFrom(r.Context()), archived)
			if err != nil {
				errs.fail(w, r, err)
				return
			}
			type trackingBody struct {
				habitBody
				CompletedToday bool                 `json:"completed_today"`
				CompletedDays  int                  `json:"completed_days"`
				NextGoal       *habitGoalChangeBody `json:"next_goal,omitempty"`
				Suggestion     *habitSuggestionBody `json:"suggestion,omitempty"`
			}
			list := make([]trackingBody, len(today.Habits))
			for i, h := range today.Habits {
				var nextGoal *habitGoalChangeBody
				if h.NextGoal != nil {
					nextGoal = &habitGoalChangeBody{h.NextGoal.StartsOn, h.NextGoal.Frequency, h.NextGoal.GoalDays}
				}
				var suggestion *habitSuggestionBody
				if h.Suggestion != nil {
					suggestion = &habitSuggestionBody{h.Suggestion.CompletedDays, h.Suggestion.ExpectedDays}
				}
				list[i] = trackingBody{habitBody(h.Habit), h.CompletedToday, h.CompletedDays, nextGoal, suggestion}
			}
			writeJSON(w, http.StatusOK, struct {
				Date   string         `json:"date"`
				Habits []trackingBody `json:"habits"`
			}{today.Date, list})
		}
	}
	mux.Get(path, listHabits(false))
	mux.Get(path+"/archived", listHabits(true))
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
			Streak     habitStreakBody   `json:"streak"`
			Weekly     []habitPeriodBody `json:"weekly"`
			Monthly    []habitPeriodBody `json:"monthly"`
		}{progress.HasRecords, habitStreakBody(progress.Streak), habitPeriods(progress.Weekly), habitPeriods(progress.Monthly)})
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
		in, ok := readHabit(w, r)
		if !ok {
			return
		}
		saved, err := svc.Create(r.Context(), userIDFrom(r.Context()), in)
		if err != nil {
			errs.habitSave(w, r, err, in.Frequency)
			return
		}
		writeJSON(w, http.StatusCreated, habitBody(saved))
	})
	mux.Put(path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			writeProblem(w, r, http.StatusNotFound, "habit-not-found", "No encontramos el hábito.")
			return
		}
		in, ok := readHabit(w, r)
		if !ok {
			return
		}
		in.ID = id
		if err := svc.Update(r.Context(), userIDFrom(r.Context()), in); err != nil {
			errs.habitSave(w, r, err, in.Frequency)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	changeLifecycle := func(change func(context.Context, string, string) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id, ok := canonicalUUID(chi.URLParam(r, "id"))
			if !ok {
				writeProblem(w, r, http.StatusNotFound, "habit-not-found", "No encontramos el hábito.")
				return
			}
			err := change(r.Context(), userIDFrom(r.Context()), id)
			switch {
			case errors.Is(err, habit.ErrNotFound):
				writeProblem(w, r, http.StatusNotFound, "habit-not-found", "No encontramos el hábito.")
			case err != nil:
				errs.fail(w, r, err)
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		}
	}
	mux.Put(path+"/{id}/archive", changeLifecycle(svc.Archive))
	mux.Delete(path+"/{id}/archive", changeLifecycle(svc.Unarchive))
	mux.Delete(path+"/{id}", changeLifecycle(svc.Delete))
}

func readHabit(w http.ResponseWriter, r *http.Request) (habit.Habit, bool) {
	var in struct {
		Name         string          `json:"name"`
		Frequency    habit.Frequency `json:"frequency"`
		GoalDays     json.RawMessage `json:"goal_days"`
		Weight       json.RawMessage `json:"weight"`
		Emoji        json.RawMessage `json:"emoji"`
		ReminderTime json.RawMessage `json:"reminder_time"`
	}
	if !readJSONBody(w, r, &in) {
		return habit.Habit{}, false
	}
	// Un objetivo ausente, nulo o no entero se informa junto con los otros campos inválidos.
	var days int
	if err := json.Unmarshal(in.GoalDays, &days); err != nil {
		days = 0
	}
	return habit.Habit{Name: in.Name, Frequency: in.Frequency, GoalDays: days, Weight: weightOf(in.Weight), Emoji: textOf(in.Emoji), ReminderTime: textOf(in.ReminderTime)}, true
}

// Un emoji o una hora de aviso ausente o nula es "sin valor". Uno que no es texto queda como su JSON, que nunca es válido, y se informa como inválido.
func textOf(raw json.RawMessage) *string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		text = string(raw)
	}
	return &text
}

// Un peso ausente o nulo es "sin peso". Uno que no es entero queda en 0 y se informa como inválido, igual que el objetivo.
func weightOf(raw json.RawMessage) *int {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var weight int
	if err := json.Unmarshal(raw, &weight); err != nil {
		weight = 0
	}
	return &weight
}

func (e errorWriter) habitSave(w http.ResponseWriter, r *http.Request, err error, frequency habit.Frequency) {
	fields := habitFieldErrors(err, frequency)
	switch {
	case errors.Is(err, habit.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "habit-not-found", "No encontramos el hábito.")
	case len(fields) != 0:
		writeValidation(w, r, fields)
	default:
		e.fail(w, r, err)
	}
}

type habitGoalChangeBody struct {
	StartsOn  string          `json:"starts_on"`
	Frequency habit.Frequency `json:"frequency"`
	GoalDays  int             `json:"goal_days"`
}

type habitSuggestionBody struct {
	CompletedDays int `json:"completed_days"`
	ExpectedDays  int `json:"expected_days"`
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
	if errors.Is(err, habit.ErrWeight) {
		fields = append(fields, fieldError{Field: "weight", Message: "Ingresá un peso entero de 1 a 100."})
	}
	if errors.Is(err, habit.ErrEmoji) {
		fields = append(fields, fieldError{Field: "emoji", Message: "Ingresá un solo emoji."})
	}
	if errors.Is(err, habit.ErrReminderTime) {
		fields = append(fields, fieldError{Field: "reminder_time", Message: "Ingresá una hora de 00:00 a 23:59."})
	}
	return fields
}
