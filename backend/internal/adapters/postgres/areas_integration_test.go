//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

func TestAreasIsolationAndContinuity(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo := NewAreaRepository(e.pool)
	a, err := repo.Save(ctx, user, area.Area{Name: "Pareja", Color: "red", Emoji: "❤️"})
	if err != nil || a.ID == "" {
		t.Fatal(a, err)
	}
	if list, err := repo.List(ctx, other); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if _, err := repo.Save(ctx, other, area.Area{ID: a.ID, Name: "Otra", Color: "stone"}); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, other, a.ID); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
	_, segments := seededKanban(t, e, user)
	for i, year := range []int{2026, 2027} {
		if _, err := e.pool.Exec(ctx, `INSERT INTO user_settings(user_id,default_segment_id) VALUES ($1,$2)
 ON CONFLICT(user_id) DO UPDATE SET default_segment_id=EXCLUDED.default_segment_id`, user, segments[i].ID); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, `INSERT INTO annual_visions(user_id,year,body,updated_at) VALUES ($1,$2,'Visión',now())`, user, year); err != nil {
			t.Fatal(err)
		}
		if list, err := repo.List(ctx, user); err != nil || len(list) != 1 || list[0] != a {
			t.Fatal(list, err)
		}
	}
	a.Emoji = ""
	a.Name = "Trabajo"
	a.Color = "celeste"
	if _, err := repo.Save(ctx, user, a); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 1 || list[0] != a {
		t.Fatal(list, err)
	}
	if err := repo.Delete(ctx, user, a.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}
