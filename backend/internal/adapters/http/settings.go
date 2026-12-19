package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

type settingsHandler struct {
	errorWriter
	settings inbound.Settings
}

// registerSettings monta las rutas de las preferencias (RN-39, RN-40 y RN-58).
func registerSettings(mux chi.Router, logger *slog.Logger, svc inbound.Settings) {
	h := &settingsHandler{errorWriter: errorWriter{logger: logger}, settings: svc}
	mux.Get("/api/v1/settings", h.getSettings)
	mux.Put("/api/v1/settings", h.putSettings)
}

// settingsBody son las preferencias del usuario. Lo no configurado va en null.
type settingsBody struct {
	DefaultSegmentID   *string            `json:"default_segment_id"`
	WeeklyReview       *weeklyReviewBody  `json:"weekly_review"`
	MonthlyReview      *monthlyReviewBody `json:"monthly_review"`
	NotebookLMURL      *string            `json:"notebooklm_url"`
	MaxSecondaries     int                `json:"max_secondaries"`
	ReviewHistoryWeeks int                `json:"review_history_weeks"`
}

type weeklyReviewBody struct {
	Weekday int    `json:"weekday"`
	Time    string `json:"time"`
}

// monthlyReviewBody es la Revisión mensual (RN-58): day y weekday solo salen con el tipo que los lleva.
type monthlyReviewBody struct {
	Kind    string `json:"kind"`
	Day     *int   `json:"day,omitempty"`
	Weekday *int   `json:"weekday,omitempty"`
	Time    string `json:"time"`
}

// settingsRequest: los tres campos son obligatorios (el PUT reemplaza las preferencias); los límites y la Revisión mensual son opcionales y se conservan si se omiten. RawMessage distingue ausente de null.
type settingsRequest struct {
	DefaultSegmentID   json.RawMessage `json:"default_segment_id"`
	WeeklyReview       json.RawMessage `json:"weekly_review"`
	MonthlyReview      json.RawMessage `json:"monthly_review"`
	NotebookLMURL      json.RawMessage `json:"notebooklm_url"`
	MaxSecondaries     json.RawMessage `json:"max_secondaries"`
	ReviewHistoryWeeks json.RawMessage `json:"review_history_weeks"`
}

// weeklyReviewRequest: los dos campos son obligatorios; *int y *string distinguen la ausencia del 0 (domingo) y del "".
type weeklyReviewRequest struct {
	Weekday *int    `json:"weekday"`
	Time    *string `json:"time"`
}

// monthlyReviewRequest: los campos que faltan quedan en nil y los valida el dominio según el tipo.
type monthlyReviewRequest struct {
	Kind    *string `json:"kind"`
	Day     *int    `json:"day"`
	Weekday *int    `json:"weekday"`
	Time    *string `json:"time"`
}

// getSettings devuelve las preferencias del usuario. Sin fila usa los límites por defecto.
func (h *settingsHandler) getSettings(w http.ResponseWriter, r *http.Request) {
	st, err := h.settings.Get(r.Context(), userIDFrom(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSettingsBody(st))
}

// putSettings reemplaza las preferencias. Lo que falta o tiene otro tipo responde 422 antes del caso de uso; el día, la hora, el enlace y el segmento los valida él.
func (h *settingsHandler) putSettings(w http.ResponseWriter, r *http.Request) {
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
	in.MonthlyReview, in.SetMonthlyReview, errs, err = monthlyReviewFrom(errs, body.MonthlyReview)
	if err != nil {
		writeBodyError(w, r, err)
		return
	}
	in.NotebookLMURL, errs = nullableString(errs, "notebooklm_url", body.NotebookLMURL)
	in.MaxSecondaries, errs = optionalInt(errs, body.MaxSecondaries, "max_secondaries", maxSecondariesMessage)
	in.ReviewHistoryWeeks, errs = optionalInt(errs, body.ReviewHistoryWeeks, "review_history_weeks", historyWeeksMessage)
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

// monthlyReviewFrom lee la Revisión mensual (RN-58): ausente conserva la guardada (false), null la borra (true, nil) y un objeto la reemplaza (true). Como en la semanal, una clave desconocida es error de formato del cuerpo (400) y un valor de otro tipo o algo que no es un objeto responden 422. Los campos de más o de menos según el tipo y los rangos los valida el dominio.
func monthlyReviewFrom(errs []fieldError, raw json.RawMessage) (*settings.MonthlyReview, bool, []fieldError, error) {
	if raw == nil {
		return nil, false, errs, nil
	}
	if string(raw) == "null" {
		return nil, true, errs, nil
	}
	var body monthlyReviewRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		var typeErr *json.UnmarshalTypeError
		if !errors.As(err, &typeErr) {
			return nil, true, errs, err
		}
		field := "monthly_review"
		// Field vacío: el valor entero no es un objeto.
		if typeErr.Field != "" {
			field += "." + typeErr.Field
		}
		return nil, true, append(errs, fieldError{Field: field, Message: monthlyReviewMessages[field]}), nil
	}
	// Un campo en null llega como nil, igual que uno ausente: {"kind":"last_day","day":null} se acepta aunque el spec no admita day en last_day.
	m := &settings.MonthlyReview{Day: body.Day}
	if body.Kind != nil {
		m.Kind = settings.MonthlyKind(*body.Kind)
	}
	if body.Weekday != nil {
		w := time.Weekday(*body.Weekday)
		m.Weekday = &w
	}
	if body.Time != nil {
		m.Time = *body.Time
	}
	return m, true, errs, nil
}

// monthlyReviewMessages es el texto del 422 de cada campo de la Revisión mensual, por su ruta.
var monthlyReviewMessages = map[string]string{
	"monthly_review":         "Mandá un objeto con kind y solo los campos de ese tipo: day con day y time, last_weekday con weekday y time, last_day con time; o null.",
	"monthly_review.kind":    "El tipo tiene que ser day, last_weekday o last_day.",
	"monthly_review.day":     "El día del mes tiene que ser un entero de 1 a 28.",
	"monthly_review.weekday": "El día tiene que ser de 0 (domingo) a 6 (sábado).",
	"monthly_review.time":    "La hora tiene que ser HH:MM de 24 horas, por ejemplo 18:30.",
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

// optionalInt distingue un límite omitido de null o de un valor no entero.
func optionalInt(errs []fieldError, raw json.RawMessage, field, message string) (*int, []fieldError) {
	if raw == nil {
		return nil, errs
	}
	var v int
	if string(raw) == "null" || json.Unmarshal(raw, &v) != nil {
		return nil, append(errs, fieldError{Field: field, Message: message})
	}
	return &v, errs
}

const historyWeeksMessage = "Tiene que ser un entero de 1 a 20."

// maxSecondariesMessage es el texto de max_secondaries fuera de tipo o de rango.
const maxSecondariesMessage = "Tiene que ser un entero de 0 a 25."

func toSettingsBody(st settings.Settings) settingsBody {
	b := settingsBody{DefaultSegmentID: st.DefaultSegmentID, NotebookLMURL: st.NotebookLMURL, MaxSecondaries: st.MaxSecondaries, ReviewHistoryWeeks: st.ReviewHistoryWeeks}
	if st.WeeklyReview != nil {
		b.WeeklyReview = &weeklyReviewBody{Weekday: int(st.WeeklyReview.Weekday), Time: st.WeeklyReview.Time}
	}
	if m := st.MonthlyReview; m != nil {
		b.MonthlyReview = &monthlyReviewBody{Kind: string(m.Kind), Day: m.Day, Time: m.Time}
		if m.Weekday != nil {
			w := int(*m.Weekday)
			b.MonthlyReview.Weekday = &w
		}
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
	case errors.Is(err, settings.ErrInvalidMonthlyReview):
		return fieldError{Field: "monthly_review", Message: monthlyReviewMessages["monthly_review"]}, true
	case errors.Is(err, settings.ErrInvalidMonthlyKind):
		return fieldError{Field: "monthly_review.kind", Message: monthlyReviewMessages["monthly_review.kind"]}, true
	case errors.Is(err, settings.ErrInvalidMonthlyDay):
		return fieldError{Field: "monthly_review.day", Message: monthlyReviewMessages["monthly_review.day"]}, true
	case errors.Is(err, settings.ErrInvalidMonthlyWeekday):
		return fieldError{Field: "monthly_review.weekday", Message: monthlyReviewMessages["monthly_review.weekday"]}, true
	case errors.Is(err, settings.ErrInvalidMonthlyTime):
		return fieldError{Field: "monthly_review.time", Message: monthlyReviewMessages["monthly_review.time"]}, true
	case errors.Is(err, settings.ErrInvalidNotebookLMURL):
		return fieldError{Field: "notebooklm_url", Message: "El enlace tiene que ser una URL https de hasta 2048 caracteres."}, true
	case errors.Is(err, settings.ErrInvalidReviewHistoryWeeks):
		return fieldError{Field: "review_history_weeks", Message: historyWeeksMessage}, true
	case errors.Is(err, settings.ErrInvalidMaxSecondaries):
		return fieldError{Field: "max_secondaries", Message: maxSecondariesMessage}, true
	}
	return fieldError{}, false
}
