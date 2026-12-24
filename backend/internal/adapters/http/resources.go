package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/resource"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/go-chi/chi/v5"
)

type resourceBody struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Archived    bool   `json:"archived"`
}

func registerResources(mux chi.Router, logger *slog.Logger, svc inbound.Resources, creations Creations) {
	const path = "/api/v1/resources"
	fail := func(w http.ResponseWriter, r *http.Request, err error) {
		switch {
		case errors.Is(err, resource.ErrNotFound):
			writeProblem(w, r, http.StatusNotFound, "resource-not-found", "El recurso no existe.")
		case errors.Is(err, resource.ErrName):
			writeValidation(w, r, []fieldError{{Field: "name", Message: "Escribí entre 1 y 60 caracteres, sin caracteres NUL."}})
		case errors.Is(err, resource.ErrDescription):
			writeValidation(w, r, []fieldError{{Field: "description", Message: "La descripción admite hasta 500 caracteres, sin caracteres NUL."}})
		default:
			errorWriter{logger: logger}.fail(w, r, err)
		}
	}
	mux.Get(path, func(w http.ResponseWriter, r *http.Request) {
		list, err := svc.List(r.Context(), userIDFrom(r.Context()))
		if err != nil {
			fail(w, r, err)
			return
		}
		body := make([]resourceBody, len(list))
		for i, res := range list {
			body[i] = resourceBody(res)
		}
		writeJSON(w, http.StatusOK, struct {
			Resources []resourceBody `json:"resources"`
		}{body})
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		res := resource.Resource{Name: in.Name, Description: in.Description}
		status := http.StatusCreated
		if r.Method == http.MethodPut {
			id, ok := canonicalUUID(chi.URLParam(r, "id"))
			if !ok {
				fail(w, r, resource.ErrNotFound)
				return
			}
			res.ID = id
			status = http.StatusOK
		}
		saved, err := svc.Save(r.Context(), userIDFrom(r.Context()), res)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, status, resourceBody(saved))
	}
	// change responde 204 y sirve a las tres operaciones que solo reciben el id. Recibe la expresión de método del tipo, no svc.Método: tomar el método de una interfaz nil entra en pánico al registrar el router.
	change := func(op func(inbound.Resources, context.Context, string, string) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id, ok := canonicalUUID(chi.URLParam(r, "id"))
			if !ok {
				fail(w, r, resource.ErrNotFound)
				return
			}
			if err := op(svc, r.Context(), userIDFrom(r.Context()), id); err != nil {
				fail(w, r, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}
	mux.With(idempotent(creations)).Post(path, save)
	mux.Put(path+"/{id}", save)
	mux.Delete(path+"/{id}", change(inbound.Resources.Delete))
	mux.Put(path+"/{id}/archive", change(inbound.Resources.Archive))
	mux.Delete(path+"/{id}/archive", change(inbound.Resources.Unarchive))
}
