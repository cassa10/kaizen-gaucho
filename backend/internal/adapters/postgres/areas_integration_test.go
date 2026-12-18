//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

func TestAreaPriority(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo := NewAreaRepository(e.pool)
	a, err := repo.Save(ctx, user, area.Area{Name: "Salud", Color: "green", Priority: true})
	if err != nil {
		t.Fatal(err)
	}
	a.Priority = false
	if _, err = repo.Save(ctx, other, a); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, other); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	for _, want := range []bool{true, false, true} {
		if list, err := repo.List(ctx, user); err != nil || len(list) != 1 || list[0].Priority != want {
			t.Fatal(list, err)
		}
		a.Priority = !want
		if _, err = repo.Save(ctx, user, a); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAreaScores(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo := NewAreaRepository(e.pool)
	a, err := repo.Save(ctx, user, area.Area{Name: "Salud", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := repo.Save(ctx, user, area.Area{Name: "Trabajo", Color: "red"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Rate(ctx, other, a.ID, 5); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
	for _, v := range []int{1, 2, 2, 3, 4, 5, 10} {
		if _, err := repo.Rate(ctx, user, a.ID, v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.History(ctx, other, a.ID); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
	if scores, err := repo.History(ctx, user, b.ID); err != nil || len(scores) != 0 {
		t.Fatal(scores, err)
	}
	scores, err := repo.History(ctx, user, a.ID)
	if err != nil || len(scores) != 7 {
		t.Fatal(scores, err)
	}
	for i, v := range []int{1, 2, 2, 3, 4, 5, 10} {
		if scores[i].Value != v || scores[i].ScoredAt.IsZero() || (i > 0 && scores[i].ScoredAt.Before(scores[i-1].ScoredAt)) {
			t.Fatal(scores)
		}
	}
	list, err := repo.List(ctx, user)
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	for _, item := range list {
		if item.ID == a.ID {
			if len(item.Recent) != 6 || item.Recent[0].Value != 2 || item.Recent[5].Value != 10 {
				t.Fatal(item)
			}
		} else if len(item.Recent) != 0 {
			t.Fatal(item)
		}
	}
	target := scores[2].ID
	if target == "" || list[0].Recent[1].ID != target {
		t.Fatal(list)
	}
	if err := repo.DeleteScore(ctx, other, a.ID, target); !errors.Is(err, area.ErrScoreNotFound) {
		t.Fatal(err)
	}
	if err := repo.DeleteScore(ctx, user, b.ID, target); !errors.Is(err, area.ErrScoreNotFound) {
		t.Fatal(err)
	}
	if err := repo.DeleteScore(ctx, user, a.ID, target); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteScore(ctx, user, a.ID, target); !errors.Is(err, area.ErrScoreNotFound) {
		t.Fatal(err)
	}
	remaining, err := repo.History(ctx, user, a.ID)
	if err != nil || len(remaining) != 6 || remaining[1].ID != scores[1].ID || remaining[2].ID != scores[3].ID {
		t.Fatal(remaining, err)
	}
	if err := repo.DeleteScore(ctx, user, a.ID, scores[6].ID); err != nil {
		t.Fatal(err)
	}
	list, err = repo.List(ctx, user)
	if err != nil || len(list) != 2 || len(list[0].Recent) != 5 || list[0].Recent[4].Value != 5 {
		t.Fatal(list, err)
	}
	if err := repo.Delete(ctx, user, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.History(ctx, user, a.ID); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
}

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
		if list, err := repo.List(ctx, user); err != nil || len(list) != 1 || list[0].Area != a {
			t.Fatal(list, err)
		}
	}
	a.Emoji = ""
	a.Name = "Trabajo"
	a.Color = "celeste"
	if _, err := repo.Save(ctx, user, a); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 1 || list[0].Area != a {
		t.Fatal(list, err)
	}
	if err := repo.Delete(ctx, user, a.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}
