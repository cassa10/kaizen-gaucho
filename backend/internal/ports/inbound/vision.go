package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
)

type AnnualVisions interface {
	Current(ctx context.Context, userID string) (vision.Annual, error)
	History(ctx context.Context, userID string) ([]vision.Annual, error)
	Put(ctx context.Context, userID string, year int, text string) (vision.Annual, error)
}
