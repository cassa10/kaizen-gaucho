package http

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/go-chi/chi/v5"
)

type visionBody struct {
	Year       int    `json:"year"`
	Text       string `json:"text"`
	UpdatedOn  string `json:"updated_on,omitempty"`
	RenewalDue bool   `json:"renewal_due"`
}

func registerVisions(mux chi.Router, logger *slog.Logger, svc inbound.AnnualVisions) {
	const path = "/api/v1/annual-vision"
	respond := func(w http.ResponseWriter, r *http.Request, v vision.Annual, err error) {
		switch {
		case errors.Is(err, vision.ErrWrongYear):
			writeValidation(w, r, []fieldError{{Field: "year", Message: "Solo podés editar la visión del año actual."}})
		case errors.Is(err, vision.ErrInvalidText):
			writeValidation(w, r, []fieldError{{Field: "text", Message: "Escribí tu visión anual."}})
		case err != nil:
			errorWriter{logger: logger}.fail(w, r, err)
		default:
			body := visionBody{Year: v.Year, Text: v.Text, RenewalDue: v.RenewalDue}
			if !v.UpdatedAt.IsZero() {
				body.UpdatedOn = v.UpdatedAt.Format(time.DateOnly)
			}
			writeJSON(w, http.StatusOK, body)
		}
	}
	mux.Get(path, func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.Current(r.Context(), userIDFrom(r.Context()))
		respond(w, r, v, err)
	})
	mux.Put(path, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Year int    `json:"year"`
			Text string `json:"text"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		v, err := svc.Put(r.Context(), userIDFrom(r.Context()), in.Year, in.Text)
		respond(w, r, v, err)
	})
}
