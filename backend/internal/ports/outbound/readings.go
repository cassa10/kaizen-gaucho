package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

type ReadingRepository interface {
	List(ctx context.Context, userID string) ([]reading.Reading, error)
	Save(ctx context.Context, userID string, r reading.Reading) (reading.Reading, error)
	Delete(ctx context.Context, userID, id string) error
	ListNotes(ctx context.Context, userID string) ([]reading.Note, error)
	SaveNote(ctx context.Context, userID string, n reading.Note) (reading.Note, error)
	DeleteNote(ctx context.Context, userID, id string) error
	PlaceNote(ctx context.Context, userID, id string, p reading.Place) (reading.Note, error)
	Convert(ctx context.Context, userID, readingID, comment string) (reading.Note, error)
}
