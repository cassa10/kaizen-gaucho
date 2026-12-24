package inbox

import "errors"

// Errores tipados del contexto. Los de validación se mapean a 422 con el campo que falla; el resto, a RFC 9457 en los handlers HTTP.
var (
	ErrNotFound                  = errors.New("inbox: no encontrado")
	ErrAlreadyProcessed          = errors.New("inbox: ítem ya procesado")
	ErrInvalidTitle              = errors.New("inbox: título inválido")
	ErrInvalidOutcome            = errors.New("inbox: outcome inválido")
	ErrContextRequired           = errors.New("inbox: falta el contexto")
	ErrContextNotAllowed         = errors.New("inbox: el outcome no lleva contexto")
	ErrContextNotFound           = errors.New("inbox: contexto inexistente")
	ErrSegmentRequired           = errors.New("inbox: falta el segmento")
	ErrSegmentNotAllowed         = errors.New("inbox: el outcome no lleva segmento")
	ErrSegmentNotFound           = errors.New("inbox: segmento inexistente")
	ErrProjectNotFound           = errors.New("inbox: proyecto inexistente")
	ErrNextActionNotFound        = errors.New("inbox: acción inexistente")
	ErrProjectStatusRequired     = errors.New("inbox: falta el estado del proyecto")
	ErrProjectStatusNotAllowed   = errors.New("inbox: el outcome no lleva estado de proyecto")
	ErrInvalidProjectStatus      = errors.New("inbox: estado de proyecto inválido")
	ErrReminderRequired          = errors.New("inbox: falta la fecha y hora del recordatorio")
	ErrReminderNotAllowed        = errors.New("inbox: el outcome no lleva fecha de recordatorio")
	ErrInvalidReminder           = errors.New("inbox: fecha y hora del recordatorio inválida")
	ErrWarnBeforeHoursNotAllowed = errors.New("inbox: el outcome no lleva horas de aviso")
	ErrInvalidWarnBeforeHours    = errors.New("inbox: horas de aviso inválidas")
	ErrDelegatedToRequired       = errors.New("inbox: falta la persona de Delegar")
	ErrFollowUpDateRequired      = errors.New("inbox: falta la fecha de seguimiento de Delegar")
	ErrDelegationNotAllowed      = errors.New("inbox: solo el contexto Delegar lleva persona y fecha de seguimiento")
	ErrReminderNotDelegable      = errors.New("inbox: un recordatorio no se delega")
	ErrInvalidDelegatedTo        = errors.New("inbox: persona delegada inválida")
	ErrInvalidFollowUpDate       = errors.New("inbox: fecha de seguimiento inválida")
	ErrURLNotAllowed             = errors.New("inbox: el outcome no lleva enlace")
)
