package settings

import "errors"

// Errores tipados de las preferencias. Los handlers HTTP los mapean a 422 con el campo que falla.
var (
	ErrInvalidWeekday       = errors.New("settings: día de la revisión inválido")
	ErrInvalidReviewTime    = errors.New("settings: hora de la revisión inválida")
	ErrInvalidNotebookLMURL = errors.New("settings: enlace de NotebookLM inválido")
	ErrSegmentNotFound      = errors.New("settings: segmento inexistente")
)
