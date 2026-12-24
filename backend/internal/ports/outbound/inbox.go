package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

// InboxRepository es el acceso a las tablas del Inbox. Toda consulta filtra por user_id (RN-19): un recurso ajeno no se encuentra.
type InboxRepository interface {
	// EnsureDefaults siembra los segmentos y contextos del usuario que todavía no existen. Es idempotente.
	EnsureDefaults(ctx context.Context, userID string) error
	ListPending(ctx context.Context, userID string) ([]inbox.Item, error)
	CountPending(ctx context.Context, userID string) (int, error)
	// FindItem devuelve inbox.ErrNotFound si el ítem no existe o es de otro usuario.
	FindItem(ctx context.Context, userID, id string) (inbox.Item, error)
	InsertItem(ctx context.Context, item inbox.Item) error
	// Process guarda el ítem procesado y, si hay, la Acción Siguiente, el Proyecto, la lectura o la nota que creó, en una transacción. saved es una nota si el outcome del ítem es note. Devuelve inbox.ErrAlreadyProcessed si el ítem ya no estaba pendiente.
	Process(ctx context.Context, item inbox.Item, next *inbox.NextAction, proj *inbox.Project, saved *reading.Reading) error
	ListContexts(ctx context.Context, userID string) ([]inbox.Context, error)
	// FindContext devuelve inbox.ErrNotFound si el contexto no existe o es de otro usuario.
	FindContext(ctx context.Context, userID, id string) (inbox.Context, error)
	ListSegments(ctx context.Context, userID string) ([]inbox.Segment, error)
	// FindSegment devuelve inbox.ErrNotFound si el segmento no existe o es de otro usuario.
	FindSegment(ctx context.Context, userID, id string) (inbox.Segment, error)
	// UserTimezone devuelve la zona horaria IANA del usuario (users.timezone). Sin fila, inbox.ErrNotFound. Mismo contrato que KanbanRepository.UserTimezone, con el error del Inbox.
	UserTimezone(ctx context.Context, userID string) (string, error)
}
