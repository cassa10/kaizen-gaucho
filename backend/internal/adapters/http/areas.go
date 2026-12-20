package http

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/go-chi/chi/v5"
)

type areaBody struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Emoji    string `json:"emoji"`
	Priority bool   `json:"priority"`
}

type scoreBody struct {
	ID       string    `json:"id"`
	Value    int       `json:"score"`
	ScoredAt time.Time `json:"scored_at"`
}
type areaSummary struct {
	areaBody
	Recent []scoreBody `json:"recent"`
}

func scoreBodies(scores []area.Score) []scoreBody {
	result := make([]scoreBody, len(scores))
	for i, s := range scores {
		result[i] = scoreBody(s)
	}
	return result
}

func registerAreas(mux chi.Router, logger *slog.Logger, svc inbound.Areas, creations Creations) {
	const path = "/api/v1/areas"
	fail := func(w http.ResponseWriter, r *http.Request, err error) {
		if field, ok := kanbanFieldError(err); ok {
			writeValidation(w, r, []fieldError{field})
			return
		}
		switch {
		case errors.Is(err, area.ErrNotFound):
			writeProblem(w, r, http.StatusNotFound, "area-not-found", "El área no existe.")
		case errors.Is(err, area.ErrScoreNotFound):
			writeProblem(w, r, http.StatusNotFound, "area-score-not-found", "La puntuación no existe.")
		case errors.Is(err, area.ErrScore):
			writeValidation(w, r, []fieldError{{Field: "score", Message: "Elegí un puntaje del 1 al 10."}})
		case errors.Is(err, area.ErrEmoji):
			writeValidation(w, r, []fieldError{{Field: "emoji", Message: "Elegí o pegá un solo emoji."}})
		default:
			errorWriter{logger: logger}.fail(w, r, err)
		}
	}
	mux.Get(path+"/emojis", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, area.EmojiGroups)
	})
	mux.Get(path, func(w http.ResponseWriter, r *http.Request) {
		areas, err := svc.List(r.Context(), userIDFrom(r.Context()))
		if err != nil {
			fail(w, r, err)
			return
		}
		list := make([]areaSummary, len(areas))
		for i, a := range areas {
			list[i] = areaSummary{areaBody(a.Area), scoreBodies(a.Recent)}
		}
		writeJSON(w, http.StatusOK, struct {
			Areas  []areaSummary `json:"areas"`
			Emojis []string      `json:"emojis"`
		}{list, area.Emojis})
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name     string `json:"name"`
			Color    string `json:"color"`
			Emoji    string `json:"emoji"`
			Priority bool   `json:"priority"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		a := area.Area{Name: in.Name, Color: in.Color, Emoji: in.Emoji, Priority: in.Priority}
		status := http.StatusCreated
		if r.Method == http.MethodPut {
			id, ok := canonicalUUID(chi.URLParam(r, "id"))
			if !ok {
				fail(w, r, area.ErrNotFound)
				return
			}
			a.ID = id
			status = http.StatusOK
		}
		saved, err := svc.Save(r.Context(), userIDFrom(r.Context()), a)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, status, areaBody(saved))
	}
	const scores = path + "/{id}/scores"
	mux.Get(scores, func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, area.ErrNotFound)
			return
		}
		history, err := svc.History(r.Context(), userIDFrom(r.Context()), id)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, scoreBodies(history))
	})
	mux.With(idempotent(creations)).Post(scores, func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, area.ErrNotFound)
			return
		}
		var in struct {
			Score int `json:"score"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		saved, err := svc.Rate(r.Context(), userIDFrom(r.Context()), id, in.Score)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, scoreBody(saved))
	})
	mux.Delete(scores+"/{scoreID}", func(w http.ResponseWriter, r *http.Request) {
		id, validArea := canonicalUUID(chi.URLParam(r, "id"))
		scoreID, validScore := canonicalUUID(chi.URLParam(r, "scoreID"))
		if !validArea || !validScore {
			fail(w, r, area.ErrScoreNotFound)
			return
		}
		if err := svc.DeleteScore(r.Context(), userIDFrom(r.Context()), id, scoreID); err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.With(idempotent(creations)).Post(path, save)
	mux.Put(path+"/{id}", save)
	mux.Delete(path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, area.ErrNotFound)
			return
		}
		if err := svc.Delete(r.Context(), userIDFrom(r.Context()), id); err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
