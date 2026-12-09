package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// Kanban son los casos de uso del tablero por contexto (E4). Todos reciben el user_id del token.
type Kanban interface {
	Board(ctx context.Context, userID string, f kanban.Filter) ([]kanban.Group, error)
	Segments(ctx context.Context, userID string) ([]inbox.Segment, error)
	Projects(ctx context.Context, userID string) ([]inbox.Project, error)
	Filters(ctx context.Context, userID string) (kanban.Filter, error)
	SaveFilters(ctx context.Context, userID string, f kanban.Filter) error
	MoveAction(ctx context.Context, userID, actionID, contextID string) error
	BatchDone(ctx context.Context, userID string, ids []string) error
	CreateContext(ctx context.Context, userID, name string) (inbox.Context, error)
}
