package kanban

import "errors"

// Errores tipados del kanban. El comentario de cada uno dice el código HTTP que le toca en los handlers (RFC 9457).
var (
	ErrNotFound           = errors.New("kanban: no encontrado")                   // 404; también para lo ajeno (RN-19)
	ErrAlreadyDone        = errors.New("kanban: la acción ya está hecha")         // 409
	ErrInvalidContextName = errors.New("kanban: nombre de contexto inválido")     // 422
	ErrInvalidBatch       = errors.New("kanban: lote inválido")                   // 422
	ErrBatchNotEligible   = errors.New("kanban: acción no elegible para el lote") // 422
)
