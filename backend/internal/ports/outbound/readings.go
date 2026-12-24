package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

type ReadingRepository interface {
	List(ctx context.Context, userID string) ([]reading.Reading, error)
	Save(ctx context.Context, userID string, r reading.Reading) (reading.Reading, error)
	Delete(ctx context.Context, userID, id string) error
}
