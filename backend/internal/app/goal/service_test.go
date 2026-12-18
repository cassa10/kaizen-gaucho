package goal

import (
	"context"
	"errors"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

type fakeRepo struct {
	user    string
	saved   goal.Goal
	err     error
	calls   int
	deleted string
}

func (f *fakeRepo) List(_ context.Context, user string) ([]goal.Goal, error) {
	f.user = user
	return []goal.Goal{f.saved}, f.err
}

func (f *fakeRepo) Save(_ context.Context, user string, g goal.Goal) (goal.Goal, error) {
	f.user, f.saved = user, g
	f.calls++
	return g, f.err
}

func (f *fakeRepo) Delete(_ context.Context, user, id string) error {
	f.user, f.deleted = user, id
	return f.err
}

func TestSave(t *testing.T) {
	ctx := context.Background()
	q, y := 2, 2026
	repo := &fakeRepo{}
	svc := NewService(repo)

	saved, err := svc.Save(ctx, "u", goal.Goal{Title: "  Correr  ", AreaID: "a", Horizon: goal.Quarter, Quarter: &q, Year: &y})
	if err != nil || saved.Title != "Correr" || repo.user != "u" || repo.calls != 1 {
		t.Fatal(saved, err, repo)
	}

	// Un objetivo inválido no llega al repositorio y trae todos los errores juntos.
	_, err = svc.Save(ctx, "u", goal.Goal{Title: " ", Horizon: goal.Quarter})
	if !errors.Is(err, inbox.ErrInvalidTitle) || !errors.Is(err, goal.ErrArea) || !errors.Is(err, goal.ErrQuarter) || !errors.Is(err, goal.ErrYear) || repo.calls != 1 {
		t.Fatal(err, repo.calls)
	}

	// Los errores del repositorio pasan tal cual.
	repo.err = goal.ErrNotFound
	if _, err = svc.Save(ctx, "u", goal.Goal{ID: "g", Title: "x", AreaID: "a", Horizon: goal.LongTerm}); !errors.Is(err, goal.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestList(t *testing.T) {
	repo := &fakeRepo{saved: goal.Goal{ID: "g"}}
	list, err := NewService(repo).List(context.Background(), "u")
	if err != nil || len(list) != 1 || list[0].ID != "g" || repo.user != "u" {
		t.Fatal(list, err, repo)
	}
}

func TestDelete(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	if err := svc.Delete(context.Background(), "u", "g"); err != nil || repo.user != "u" || repo.deleted != "g" {
		t.Fatal(err, repo)
	}
	repo.err = goal.ErrNotFound
	if err := svc.Delete(context.Background(), "u", "g"); !errors.Is(err, goal.ErrNotFound) {
		t.Fatal(err)
	}
}
