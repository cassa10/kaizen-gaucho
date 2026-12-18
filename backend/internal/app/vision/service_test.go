package vision

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
)

type clock struct{ now time.Time }

func (c clock) Now() time.Time { return c.now }

type repo struct {
	zone           string
	tzErr, saveErr error
	saved          vision.Annual
}

func (r *repo) UserTimezone(context.Context, string) (string, error) { return r.zone, r.tzErr }
func (r *repo) Get(_ context.Context, _ string, year int) (vision.Annual, error) {
	if year != r.saved.Year {
		return vision.Annual{Year: year}, nil
	}
	return r.saved, nil
}
func (r *repo) Upsert(_ context.Context, _ string, v vision.Annual) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	r.saved = v
	return nil
}

func TestAnnualVision(t *testing.T) {
	ctx := context.Background()
	r := &repo{zone: "America/Argentina/Buenos_Aires"}
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	s := NewService(r, clock{now})
	empty, err := s.Current(ctx, "one")
	if err != nil || empty != (vision.Annual{Year: 2026}) {
		t.Fatal(empty, err)
	}
	for _, text := range []string{"", " \n\t", "a\x00b"} {
		if _, err := s.Put(ctx, "one", 2026, text); !errors.Is(err, vision.ErrInvalidText) {
			t.Fatal(err)
		}
	}
	saved, err := s.Put(ctx, "one", 2026, "  Uno\nDos  ")
	if err != nil || saved.Text != "Uno\nDos" || !saved.UpdatedAt.Equal(now) {
		t.Fatal(saved, err)
	}
	r.saved.UpdatedAt = now
	got, err := s.Current(ctx, "one")
	if err != nil || got.Text != saved.Text || got.Year != saved.Year || !got.UpdatedAt.Equal(saved.UpdatedAt) || got.UpdatedAt.Format(time.DateOnly) != "2026-12-31" {
		t.Fatal(got, err)
	}
	s = NewService(r, clock{now.Add(3 * time.Hour)})
	if _, err := s.Put(ctx, "one", 2026, "tarde"); !errors.Is(err, vision.ErrWrongYear) || r.saved.Text != saved.Text {
		t.Fatal(err)
	}
	r.saveErr = errors.New("falló el guardado")
	if _, err := s.Put(ctx, "one", 2027, "nuevo"); !errors.Is(err, r.saveErr) {
		t.Fatal(err)
	}
}

func TestZoneErrors(t *testing.T) {
	for _, r := range []*repo{{tzErr: errors.New("sin cuenta")}, {zone: "Local"}, {zone: ""}, {zone: "Invalid/Zone"}} {
		s := NewService(r, clock{})
		if _, err := s.Current(context.Background(), "one"); err == nil {
			t.Fatal("se esperaba error de zona")
		}
		if _, err := s.Put(context.Background(), "one", 2026, "texto"); err == nil {
			t.Fatal("se esperaba error de zona")
		}
	}
}
