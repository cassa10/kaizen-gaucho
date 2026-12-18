package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
)

type Goals interface {
	List(ctx context.Context, userID string) ([]goal.Goal, error)
	Save(ctx context.Context, userID string, g goal.Goal) (goal.Goal, error)
	Delete(ctx context.Context, userID, id string) error
}
