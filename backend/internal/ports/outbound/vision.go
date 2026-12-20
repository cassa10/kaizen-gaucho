package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
)

type VisionRepository interface {
	UserTimezone(ctx context.Context, userID string) (string, error)
	Get(ctx context.Context, userID string, year int) (vision.Annual, error)
	ListBefore(ctx context.Context, userID string, year int) ([]vision.Annual, error)
	Upsert(ctx context.Context, userID string, v vision.Annual) error
}
