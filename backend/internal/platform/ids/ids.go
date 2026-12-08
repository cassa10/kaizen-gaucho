// Package ids genera los IDs de la app: UUIDv7 ordenables por tiempo.
package ids

import "github.com/google/uuid"

func New() (uuid.UUID, error) { return uuid.NewV7() }

// Generator implementa outbound.IDGenerator con UUIDv7 en texto.
type Generator struct{}

func (Generator) New() (string, error) {
	id, err := New()
	if err != nil {
		return "", err
	}
	return id.String(), nil
}
