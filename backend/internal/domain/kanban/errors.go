package kanban

import "errors"

// Errores tipados del kanban. El comentario de cada uno dice el código HTTP que le toca en los handlers (RFC 9457).
var (
	ErrNotFound                  = errors.New("kanban: no encontrado")                    // 404; también para lo ajeno (RN-19)
	ErrAlreadyDone               = errors.New("kanban: la acción ya está hecha")          // 409
	ErrActionChanged             = errors.New("kanban: la acción cambió")                 // 409 action-changed
	ErrInvalidContextName        = errors.New("kanban: nombre de contexto inválido")      // 422
	ErrInvalidContextColor       = errors.New("kanban: color de contexto inválido")       // 422 color
	ErrInvalidContextUpdate      = errors.New("kanban: enviá nombre o color")             // 422 name
	ErrInvalidSegmentName        = errors.New("kanban: nombre de segmento inválido")      // 422
	ErrSegmentNameTaken          = errors.New("kanban: nombre de segmento repetido")      // 422 name
	ErrSegmentInUse              = errors.New("kanban: el segmento está en uso")          // 409 segment-in-use
	ErrLastSegment               = errors.New("kanban: es el último segmento")            // 409 last-segment
	ErrSystemContext             = errors.New("kanban: el contexto es del sistema")       // 409 context-system
	ErrContextInUse              = errors.New("kanban: el contexto lo usa una acción")    // 409 context-in-use
	ErrInvalidBatch              = errors.New("kanban: lote inválido")                    // 422
	ErrBatchNotEligible          = errors.New("kanban: acción no elegible para el lote")  // 422
	ErrInvalidProjectTitle       = errors.New("kanban: título de proyecto inválido")      // 422
	ErrInvalidProjectStatus      = errors.New("kanban: estado de proyecto inválido")      // 422
	ErrInvalidProjectDescription = errors.New("kanban: descripción de proyecto inválida") // 422
	ErrInvalidFutureOrder        = errors.New("kanban: orden de la Bolsa inválido")       // 422
	ErrInvalidTargetDate         = errors.New("kanban: fecha objetivo inválida")          // 422
	ErrInvalidUpdate             = errors.New("kanban: enviá exactamente un campo")       // 422
	ErrReminderNotTodayable      = errors.New("kanban: un recordatorio no va a hoy")      // 422
	ErrNotAReminder              = errors.New("kanban: la acción no es un recordatorio")  // 422 not-a-reminder
	ErrInvalidWarnBeforeHours    = errors.New("kanban: horas de aviso inválidas")         // 422 validation-error
	ErrInvalidActionDescription  = errors.New("kanban: descripción de acción inválida")   // 422 description
	ErrInvalidActionDate         = errors.New("kanban: fecha de acción inválida")         // 422 action_date
	ErrActionDateNotAllowed      = errors.New("kanban: esta acción no lleva fecha")       // 422 action_date

	ErrInvalidNewDate            = errors.New("kanban: nueva fecha objetivo inválida")              // 422 new_date
	ErrInvalidPostponementDate   = errors.New("kanban: la nueva fecha no es posterior a la actual") // 422 new_date
	ErrInvalidPostponementReason = errors.New("kanban: motivo de postergación inválido")            // 422 reason
	ErrNoTargetDate              = errors.New("kanban: el proyecto no tiene fecha objetivo")        // 409 no-target-date
	ErrInvalidLinkArea           = errors.New("kanban: áreas del vínculo inválidas")                // 422 area_ids
	ErrInvalidLinkGoal           = errors.New("kanban: objetivos del vínculo inválidos")            // 422 goal_ids
)

// OpenActionsError: cerrar un proyecto con acciones abiertas sin confirmar (RN-31). El handler la responde 409 con open_actions = Count.
type OpenActionsError struct{ Count int }

func (OpenActionsError) Error() string { return "kanban: cierre con acciones abiertas sin confirmar" }
