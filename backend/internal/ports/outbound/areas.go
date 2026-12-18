package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
)

type AreaRepository interface {
	List(ctx context.Context, userID string) ([]area.Area, error)
	Save(ctx context.Context, userID string, a area.Area) (area.Area, error)
	Delete(ctx context.Context, userID, id string) error
}
