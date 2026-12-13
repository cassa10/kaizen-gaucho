package weeklyreview

import "errors"

// Errores tipados de la revisión semanal. Los handlers HTTP los mapean a 422 con el campo que falla.
var (
	ErrTooManyGoals     = errors.New("weeklyreview: máximo tres metas")
	ErrInvalidGoalTitle = errors.New("weeklyreview: título de meta inválido")
	ErrInvalidProgress  = errors.New("weeklyreview: avance de meta fuera de 0 a 100")
	ErrInvalidWeekStart = errors.New("weeklyreview: inicio de semana inválido")
	ErrWeekNotEditable  = errors.New("weeklyreview: solo se edita la semana actual y la próxima")
)
