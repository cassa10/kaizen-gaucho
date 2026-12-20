package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/cassa10/kaizen-gaucho/backend/internal/app/monthlyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/go-chi/chi/v5"
)

type monthlyReviewHandler struct {
	errorWriter
	service *monthlyreview.Service
}

func registerMonthlyReviews(mux chi.Router, logger *slog.Logger, svc *monthlyreview.Service) {
	h := &monthlyReviewHandler{errorWriter: errorWriter{logger: logger}, service: svc}
	mux.Get("/api/v1/monthly-reviews", h.list)
	mux.Put("/api/v1/monthly-reviews/{month_start}", h.put)
}

func (h *monthlyReviewHandler) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.List(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.failMonthlyReview(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *monthlyReviewHandler) put(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StepsCompleted int `json:"steps_completed"`
	}
	if !readJSONBody(w, r, &body) {
		return
	}
	review, err := h.service.Put(r.Context(), userIDFrom(r.Context()), chi.URLParam(r, "month_start"), body.StepsCompleted)
	if err != nil {
		h.failMonthlyReview(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, review)
}

func (h *monthlyReviewHandler) failMonthlyReview(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, monthlyreview.ErrInvalidMonth):
		writeValidation(w, r, []fieldError{{Field: "month_start", Message: "Usá el primer día del mes en formato AAAA-MM-DD."}})
	case errors.Is(err, monthlyreview.ErrInvalidProgress):
		writeValidation(w, r, []fieldError{{Field: "steps_completed", Message: "Mandá una cantidad de pasos de 1 a 5."}})
	case errors.Is(err, monthlyreview.ErrNotDue):
		writeValidation(w, r, []fieldError{{Field: "month_start", Message: "La revisión de ese mes todavía no está pendiente."}})
	case errors.Is(err, identidad.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "not-found", "No encontramos la cuenta.")
	default:
		h.fail(w, r, err)
	}
}
