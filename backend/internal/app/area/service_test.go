package area

import (
	"context"
	"errors"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

type fakeRepo struct{ saved area.Area }

func (f *fakeRepo) List(context.Context, string) ([]area.Area, error) {
	return []area.Area{f.saved}, nil
}
func (f *fakeRepo) Save(_ context.Context, _ string, a area.Area) (area.Area, error) {
	f.saved = a
	return a, nil
}
func (f *fakeRepo) Delete(context.Context, string, string) error { return area.ErrNotFound }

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
		if err != nil || len(list) != 1 || list[0] != saved {
			t.Fatal(err, list)
		}
	}
	if err := svc.Delete(ctx, "u", "id"); !errors.Is(err, area.ErrNotFound) {
		t.Fatal(err)
	}
}
