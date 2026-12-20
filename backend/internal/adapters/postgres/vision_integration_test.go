//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	visionapp "github.com/cassa10/kaizen-gaucho/backend/internal/app/vision"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
)

type visionClock struct{ at time.Time }

func (c visionClock) Now() time.Time { return c.at }

func TestVisionRenewalIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := NewVisionRepository(e.pool)
	const previous = "Visión anterior de A"
	if err := repo.Upsert(ctx, a.ID, vision.Annual{Year: 2027, Text: previous, UpdatedAt: testAt}); err != nil {
		t.Fatal(err)
	}
	svc := visionapp.NewService(repo, visionClock{time.Date(2028, time.March, 1, 3, 0, 0, 0, time.UTC)})
	check := func(id string, due bool, text string) {
		t.Helper()
		v, err := svc.Current(ctx, id)
		if err != nil || v.Year != 2028 || v.RenewalDue != due || v.Text != text {
			t.Fatal(v, err)
		}
	}
	check(a.ID, true, "")
	check(b.ID, false, "")
	if _, err := svc.Put(ctx, b.ID, 2028, "Visión de B"); err != nil {
		t.Fatal(err)
	}
	check(a.ID, true, "")
	if saved, err := svc.Put(ctx, a.ID, 2028, "Visión renovada"); err != nil || saved.RenewalDue {
		t.Fatal(saved, err)
	}
	check(a.ID, false, "Visión renovada")
	check(b.ID, false, "Visión de B")
	if v, err := repo.Get(ctx, a.ID, 2027); err != nil || v.Text != previous {
		t.Fatal(v, err)
	}
}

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
