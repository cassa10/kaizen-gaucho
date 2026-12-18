package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
)

type AreaRepository interface {
	List(ctx context.Context, userID string) ([]area.Summary, error)
	Save(ctx context.Context, userID string, a area.Area) (area.Area, error)
	History(ctx context.Context, userID, id string) ([]area.Score, error)
	Rate(ctx context.Context, userID, id string, value int) (area.Score, error)
	DeleteScore(ctx context.Context, userID, id, scoreID string) error
	Delete(ctx context.Context, userID, id string) error
}
