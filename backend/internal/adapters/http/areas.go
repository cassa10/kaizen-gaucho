package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/go-chi/chi/v5"
)

type areaBody struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Emoji string `json:"emoji"`
}

func registerAreas(mux chi.Router, logger *slog.Logger, svc inbound.Areas) {
	const path = "/api/v1/areas"
	fail := func(w http.ResponseWriter, r *http.Request, err error) {
		if field, ok := kanbanFieldError(err); ok {
			writeValidation(w, r, []fieldError{field})
			return
		}
		switch {
		case errors.Is(err, area.ErrNotFound):
			writeProblem(w, r, http.StatusNotFound, "area-not-found", "El área no existe.")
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
		list := make([]areaBody, len(areas))
		for i, a := range areas {
			list[i] = areaBody(a)
		}
		writeJSON(w, http.StatusOK, struct {
			Areas  []areaBody `json:"areas"`
			Emojis []string   `json:"emojis"`
		}{list, area.Emojis})
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name  string `json:"name"`
			Color string `json:"color"`
			Emoji string `json:"emoji"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		a := area.Area{Name: in.Name, Color: in.Color, Emoji: in.Emoji}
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
	mux.Post(path, save)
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
