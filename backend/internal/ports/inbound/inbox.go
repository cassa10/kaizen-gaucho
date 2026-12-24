package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// ProcessCommand es el pedido de procesar un ítem tal como llega del cliente. Un campo vacío es un campo ausente.
type ProcessCommand struct {
	Outcome         string
	SegmentID       string
	ContextID       string
	ProjectStatus   string
	ReminderAt      string
	WarnBeforeHours *int    // nil: ausente; en reminder vale 24
	DelegatedTo     *string // nil: ausente; solo Delegar (RN-37)
	FollowUpDate    *string // nil: ausente; AAAA-MM-DD, solo Delegar (RN-37)
	URL             string  // solo reading y note, opcional
}

// Inbox son los casos de uso del Inbox y de sus listas de apoyo. Todos reciben el user_id del token.
type Inbox interface {
	List(ctx context.Context, userID string) ([]inbox.Item, error)
	Count(ctx context.Context, userID string) (int, error)
	Capture(ctx context.Context, userID, title string) (inbox.Item, error)
	Process(ctx context.Context, userID, itemID string, cmd ProcessCommand) (inbox.Item, error)
	Contexts(ctx context.Context, userID string) ([]inbox.Context, error)
}
