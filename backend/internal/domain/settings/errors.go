package settings

import "errors"

// Errores tipados de las preferencias. Los handlers HTTP los mapean a 422 con el campo que falla.
var (
	ErrInvalidWeekday            = errors.New("settings: día de la revisión inválido")
	ErrInvalidReviewTime         = errors.New("settings: hora de la revisión inválida")
	ErrInvalidMonthlyReview      = errors.New("settings: la revisión mensual trae campos que no son de su tipo")
	ErrInvalidMonthlyKind        = errors.New("settings: tipo de la revisión mensual inválido")
	ErrInvalidMonthlyDay         = errors.New("settings: día del mes de la revisión mensual fuera de 1 a 28")
	ErrInvalidMonthlyWeekday     = errors.New("settings: día de la semana de la revisión mensual inválido")
	ErrInvalidMonthlyTime        = errors.New("settings: hora de la revisión mensual inválida")
	ErrInvalidNotebookLMURL      = errors.New("settings: enlace de NotebookLM inválido")
	ErrInvalidReviewHistoryWeeks = errors.New("settings: historial fuera de 1 a 20 semanas")
	ErrInvalidMaxSecondaries     = errors.New("settings: máximo de secundarias fuera de 0 a 25")
	ErrPlanExceedsMaxSecondaries = errors.New("settings: el plan de hoy o de mañana tiene más secundarias que el máximo") // 422 plan-exceeds-max-secondaries
	ErrSegmentNotFound           = errors.New("settings: segmento inexistente")
)
