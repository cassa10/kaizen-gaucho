package settings

import (
	"context"
	"errors"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

var errBoom = errors.New("boom")

const (
	userA = "user-1"
	userB = "user-2"
)

func ptr(s string) *string { return &s }

// fakeRepo guarda las preferencias por usuario, como la base. getErr y saveErr inyectan un error por operación.
type fakeRepo struct {
	rows    map[string]settings.Settings
	getErr  error
	saveErr error
	saves   int
}

func (f *fakeRepo) Get(_ context.Context, userID string) (settings.Settings, error) {
	if f.getErr != nil {
		return settings.Settings{}, f.getErr
	}
	return f.rows[userID], nil
}

func (f *fakeRepo) Save(_ context.Context, userID string, s settings.Settings) error {
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	f.rows[userID] = s
	return nil
}
