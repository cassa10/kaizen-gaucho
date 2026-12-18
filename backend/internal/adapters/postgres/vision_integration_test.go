//go:build integration

package postgres

import (
	"context"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
)

func TestVisionIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := NewVisionRepository(e.pool)
	save := func(id string, year int, text string) {
		t.Helper()
		if err := repo.Upsert(ctx, id, vision.Annual{Year: year, Text: text, UpdatedAt: testAt}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(id string, year int, text string) {
		t.Helper()
		v, err := repo.Get(ctx, id, year)
		if err != nil || v.Year != year || v.Text != text || (text != "" && !v.UpdatedAt.Equal(testAt)) {
			t.Fatal(v, err)
		}
	}
	save(a.ID, 2025, "anterior")
	save(a.ID, 2026, "primera")
	check(b.ID, 2026, "")
	save(b.ID, 2026, "otra cuenta")
	save(a.ID, 2026, "editada")
	check(a.ID, 2026, "editada")
	check(a.ID, 2025, "anterior")
	check(b.ID, 2026, "otra cuenta")
	var count int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM annual_visions WHERE user_id=$1", a.ID).Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
}
