package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/resource"
)

type ResourceRepository interface {
	List(ctx context.Context, userID string) ([]resource.Resource, error)
	Save(ctx context.Context, userID string, r resource.Resource) (resource.Resource, error)
	Delete(ctx context.Context, userID, id string) error
	Archive(ctx context.Context, userID, id string) error
	Unarchive(ctx context.Context, userID, id string) error
}
