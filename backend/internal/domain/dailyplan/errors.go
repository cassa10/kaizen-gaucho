package dailyplan

import "errors"

// Errores tipados del plan del día. El comentario de cada uno dice el código HTTP que le toca en los handlers (RFC 9457). Lo ajeno o inexistente es kanban.ErrNotFound (404, RN-19).
var (
	ErrTooManySecondaries      = errors.New("dailyplan: más secundarias que el máximo del usuario")   // 422 validation-error
	ErrPlanFull                = errors.New("dailyplan: el plan no admite más secundarias")           // 422 plan-full: AddAction, sin cambiar el plan
	ErrDuplicateSecondary      = errors.New("dailyplan: secundaria repetida")                         // 422 validation-error
	ErrRockAsSecondary         = errors.New("dailyplan: la Roca no puede ser secundaria")             // 422 validation-error
	ErrInvalidDate             = errors.New("dailyplan: fecha inválida")                              // 422 validation-error
	ErrFreeTimeWithoutCalendar = errors.New("dailyplan: el tiempo libre se anota con el calendario")  // 422 validation-error
	ErrDateNotEditable         = errors.New("dailyplan: solo se edita el plan de hoy y el de mañana") // 422 plan-date-not-editable
	ErrActionNotPlannable      = errors.New("dailyplan: la acción no se puede planear")               // 422 action-not-plannable: cerrada, recordatorio o delegada
)
