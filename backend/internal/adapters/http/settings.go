package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// Los handlers de las preferencias (RN-39 y RN-40) son métodos del inboxHandler: comparten el JWT, la caché y el mapeo de errores de fail.

// settingsBody son las preferencias del usuario. Lo no configurado va en null.
type settingsBody struct {
	DefaultSegmentID *string           `json:"default_segment_id"`
	WeeklyReview     *weeklyReviewBody `json:"weekly_review"`
	NotebookLMURL    *string           `json:"notebooklm_url"`
}

type weeklyReviewBody struct {
	Weekday int    `json:"weekday"`
	Time    string `json:"time"`
}

// settingsRequest: los tres campos son obligatorios (el PUT reemplaza las preferencias); RawMessage distingue ausente de null.
type settingsRequest struct {
	DefaultSegmentID json.RawMessage `json:"default_segment_id"`
	WeeklyReview     json.RawMessage `json:"weekly_review"`
	NotebookLMURL    json.RawMessage `json:"notebooklm_url"`
}

// weeklyReviewRequest: los dos campos son obligatorios; *int y *string distinguen la ausencia del 0 (domingo) y del "".
type weeklyReviewRequest struct {
	Weekday *int    `json:"weekday"`
	Time    *string `json:"time"`
}

// getSettings devuelve las preferencias del usuario. Sin nada guardado, todo en null.
func (h *inboxHandler) getSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.settings.Get(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSettingsBody(st))
}

// putSettings reemplaza las preferencias. Lo que falta o tiene otro tipo responde 422 antes del caso de uso; el día, la hora, el enlace y el segmento los valida él.
func (h *inboxHandler) putSettings(w http.ResponseWriter, r *http.Request) {
	var body settingsRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	var errs []fieldError
	var in inbound.SettingsInput
	in.DefaultSegmentID, errs = nullableUUID(errs, "default_segment_id", body.DefaultSegmentID)
	var err error
	in.WeeklyReview, errs, err = weeklyReviewFrom(errs, body.WeeklyReview)
	if err != nil {
		writeBodyError(w, r, err)
		return
	}
	in.NotebookLMURL, errs = nullableString(errs, "notebooklm_url", body.NotebookLMURL)
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	st, err := h.settings.Save(r.Context(), userIDFrom(r.Context()), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSettingsBody(st))
}

// weeklyReviewFrom lee la Revisión semanal: null es sin revisión; un objeto tiene que traer weekday y time. Una clave de más es error de formato del cuerpo (400, como en el nivel de arriba); un tipo malo o un objeto ausente son 422 en weekly_review.
func weeklyReviewFrom(errs []fieldError, raw json.RawMessage) (*settings.WeeklyReview, []fieldError, error) {
	if string(raw) == "null" {
		return nil, errs, nil
	}
	var body weeklyReviewRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(&body)
	var typeErr *json.UnmarshalTypeError
	if err != nil && !errors.As(err, &typeErr) && !errors.Is(err, io.EOF) {
		return nil, errs, err
	}
	if err != nil || body.Weekday == nil || body.Time == nil {
		return nil, append(errs, fieldError{Field: "weekly_review", Message: "Mandá el día y la hora de la revisión, o null."}), nil
	}
	return &settings.WeeklyReview{Weekday: time.Weekday(*body.Weekday), Time: *body.Time}, errs, nil
}

// nullableString lee un texto o null: null llega como "" (sin valor). Ausente o de otro tipo responde 422.
func nullableString(errs []fieldError, field string, raw json.RawMessage) (string, []fieldError) {
	if string(raw) == "null" {
		return "", errs
	}
	var v string
	if json.Unmarshal(raw, &v) != nil {
		return "", append(errs, fieldError{Field: field, Message: "Tiene que ser texto o null."})
	}
	return v, errs
}

func toSettingsBody(st settings.Settings) settingsBody {
	b := settingsBody{DefaultSegmentID: st.DefaultSegmentID, NotebookLMURL: st.NotebookLMURL}
	if st.WeeklyReview != nil {
		b.WeeklyReview = &weeklyReviewBody{Weekday: int(st.WeeklyReview.Weekday), Time: st.WeeklyReview.Time}
	}
	return b
}

// settingsFieldError dice qué campo de las preferencias causó un error de validación (422). Devuelve false si el error no es de validación. El segmento ajeno no está acá: es 404 (fail).
func settingsFieldError(err error) (fieldError, bool) {
	switch {
	case errors.Is(err, settings.ErrInvalidWeekday):
		return fieldError{Field: "weekly_review.weekday", Message: "El día tiene que ser de 0 (domingo) a 6 (sábado)."}, true
	case errors.Is(err, settings.ErrInvalidReviewTime):
		return fieldError{Field: "weekly_review.time", Message: "La hora tiene que ser HH:MM de 24 horas, por ejemplo 18:30."}, true
	case errors.Is(err, settings.ErrInvalidNotebookLMURL):
		return fieldError{Field: "notebooklm_url", Message: "El enlace tiene que ser una URL https de hasta 2048 caracteres."}, true
	}
	return fieldError{}, false
}
