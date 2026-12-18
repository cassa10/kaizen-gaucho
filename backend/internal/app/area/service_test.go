package area

import (
	"context"
	"errors"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

type fakeRepo struct{ saved area.Area }

func (f *fakeRepo) List(context.Context, string) ([]area.Summary, error) {
	return []area.Summary{{Area: f.saved}}, nil
}
func (f *fakeRepo) Save(_ context.Context, _ string, a area.Area) (area.Area, error) {
	f.saved = a
	return a, nil
}
func (f *fakeRepo) Delete(context.Context, string, string) error { return area.ErrNotFound }

func (f *fakeRepo) Rate(_ context.Context, _, _ string, value int) (area.Score, error) {
	return area.Score{Value: value}, nil
}
func (f *fakeRepo) History(context.Context, string, string) ([]area.Score, error) {
	return nil, area.ErrNotFound
}
func (f *fakeRepo) DeleteScore(context.Context, string, string, string) error {
	return area.ErrScoreNotFound
}
func TestRate(t *testing.T) {
	svc := NewService(&fakeRepo{})
	ctx := context.Background()
	for _, v := range []int{0, 11, -1} {
		if _, err := svc.Rate(ctx, "u", "a", v); !errors.Is(err, area.ErrScore) {
			t.Fatal(v, err)
		}
	}
	for _, v := range []int{1, 10} {
		if s, err := svc.Rate(ctx, "u", "a", v); err != nil || s.Value != v {
			t.Fatal(s, err)
		}
	}
	if err := svc.DeleteScore(ctx, "u", "a", "other"); !errors.Is(err, area.ErrScoreNotFound) {
		t.Fatal(err)
	}
	if _, err := svc.History(ctx, "u", "other"); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestAreas(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	for _, tc := range []struct {
		name, color, emoji string
		want               error
	}{
		{" ", "red", "", kanban.ErrInvalidContextName},
		{"Salud", "blue", "", kanban.ErrInvalidContextColor},
		{"Pareja", "red", "❤️❤️", area.ErrEmoji},
		{"Familia", "green", "texto", area.ErrEmoji},
	} {
		_, err := svc.Save(ctx, "u", area.Area{Name: tc.name, Color: tc.color, Emoji: tc.emoji})
		if !errors.Is(err, tc.want) || repo.saved.Name != "" {
			t.Fatal(err, repo.saved)
		}
	}
	for _, emoji := range []string{"", "❤️", "👨‍👩‍👧‍👦"} {
		saved, err := svc.Save(ctx, "u", area.Area{Name: " Familia ", Color: "green", Emoji: emoji})
		if err != nil || saved.Name != "Familia" || saved.Emoji != emoji {
			t.Fatal(err, saved)
		}
		list, err := svc.List(ctx, "u")
		if err != nil || len(list) != 1 || list[0].Area != saved {
			t.Fatal(err, list)
		}
	}
	if err := svc.Delete(ctx, "u", "id"); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
}
