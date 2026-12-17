package settings

import (
	"context"
	"errors"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

var errBoom = errors.New("boom")

const (
	userA = "user-1"
	userB = "user-2"
)

func ptr(s string) *string { return &s }

// fakeRepo guarda las preferencias por usuario, como la base: sin fila, Get devuelve el tope por defecto. timezone es la zona del usuario y secondaries cuenta las secundarias del plan de cada fecha. Los errores de cada operación se inyectan con los campos *Err.
type fakeRepo struct {
	rows        map[string]settings.Settings
	timezone    string
	secondaries map[string]int // clave: fecha AAAA-MM-DD
	getErr      error
	saveErr     error
	tzErr       error
	countErr    error
	saves       int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{rows: map[string]settings.Settings{}, timezone: "America/Argentina/Buenos_Aires", secondaries: map[string]int{}}
}

func (f *fakeRepo) Get(_ context.Context, userID string) (settings.Settings, error) {
	if f.getErr != nil {
		return settings.Settings{}, f.getErr
	}
	st, ok := f.rows[userID]
	if !ok {
		return settings.Settings{MaxSecondaries: settings.DefaultMaxSecondaries, ReviewHistoryWeeks: settings.DefaultReviewHistoryWeeks}, nil
	}
	return st, nil
}

// Save como la base: maxSecondaries nil deja el máximo de la fila; sin fila, el de s.
func (f *fakeRepo) Save(_ context.Context, userID string, s settings.Settings, maxSecondaries, historyWeeks *int) error {
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	if maxSecondaries != nil {
		s.MaxSecondaries = *maxSecondaries
	} else if prev, ok := f.rows[userID]; ok {
		s.MaxSecondaries = prev.MaxSecondaries
	}
	if historyWeeks == nil {
		if prev, ok := f.rows[userID]; ok {
			s.ReviewHistoryWeeks = prev.ReviewHistoryWeeks
		}
	}
	f.rows[userID] = s
	return nil
}

func (f *fakeRepo) UserTimezone(_ context.Context, _ string) (string, error) {
	if f.tzErr != nil {
		return "", f.tzErr
	}
	return f.timezone, nil
}

func (f *fakeRepo) PlanSecondaryCount(_ context.Context, _ string, date string) (int, error) {
	if f.countErr != nil {
		return 0, f.countErr
	}
	return f.secondaries[date], nil
}

func (f *fakeRepo) WithPlanLimitLock(_ context.Context, _ string, fn func(outbound.SettingsTx) error) error {
	return fn(f)
}
