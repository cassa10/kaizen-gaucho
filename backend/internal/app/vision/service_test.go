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
	getErrors      map[int]error
	saved          vision.Annual
	history        []vision.Annual
	historyErr     error
	historyUser    string
	beforeYear     int
}

func (r *repo) UserTimezone(context.Context, string) (string, error) { return r.zone, r.tzErr }
func (r *repo) Get(_ context.Context, _ string, year int) (vision.Annual, error) {
	if err := r.getErrors[year]; err != nil {
		return vision.Annual{}, err
	}
	if year != r.saved.Year {
		return vision.Annual{Year: year}, nil
	}
	return r.saved, nil
}

func (r *repo) ListBefore(_ context.Context, userID string, year int) ([]vision.Annual, error) {
	r.historyUser, r.beforeYear = userID, year
	return r.history, r.historyErr
}

func (r *repo) Upsert(_ context.Context, _ string, v vision.Annual) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	r.saved = v
	return nil
}

func TestRenewalDue(t *testing.T) {
	for _, tc := range []struct {
		name       string
		now        string
		storedYear int
		want       bool
	}{
		{"28 de febrero de un año común", "2027-03-01T02:59:59Z", 2026, false},
		{"1 de marzo de un año común", "2027-03-01T03:00:00Z", 2026, true},
		{"28 de febrero de un bisiesto", "2028-02-29T02:59:59Z", 2027, false},
		{"29 de febrero de un bisiesto", "2028-03-01T02:59:59Z", 2027, false},
		{"1 de marzo de un bisiesto", "2028-03-01T03:00:00Z", 2027, true},
		{"sin visión previa", "2028-03-01T03:00:00Z", 0, false},
		{"solo hay una visión más antigua", "2028-03-01T03:00:00Z", 2026, false},
		{"visión ya renovada", "2028-03-01T03:00:00Z", 2028, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			now, err := time.Parse(time.RFC3339, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			r := &repo{zone: "America/Argentina/Buenos_Aires"}
			if tc.storedYear != 0 {
				r.saved = vision.Annual{Year: tc.storedYear, Text: "Mi visión"}
			}
			s := NewService(r, clock{now})
			got, err := s.Current(ctx, "one")
			if err != nil || got.Year != now.Year() || got.RenewalDue != tc.want {
				t.Fatalf("Current = %+v, %v; renewal_due esperado: %t", got, err, tc.want)
			}
			if tc.storedYear != got.Year && got.Text != "" {
				t.Fatal("se devolvió el texto de otro año", got)
			}
		})
	}
}

func TestCurrentReadErrors(t *testing.T) {
	boom := errors.New("falló la lectura")
	for _, year := range []int{2027, 2028} {
		r := &repo{zone: "UTC", getErrors: map[int]error{year: boom}}
		s := NewService(r, clock{time.Date(2028, time.March, 1, 0, 0, 0, 0, time.UTC)})
		if _, err := s.Current(context.Background(), "one"); !errors.Is(err, boom) {
			t.Fatal(year, err)
		}
	}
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

func TestHistoryUsesAccountYear(t *testing.T) {
	ctx := context.Background()
	r := &repo{
		zone:    "America/Argentina/Buenos_Aires",
		history: []vision.Annual{{Year: 2025, Text: "Visión anterior"}},
	}
	now := time.Date(2027, time.January, 1, 2, 59, 59, 0, time.UTC)
	s := NewService(r, clock{now})
	got, err := s.History(ctx, "one")
	if err != nil || len(got) != 1 || got[0] != r.history[0] || r.historyUser != "one" || r.beforeYear != 2026 {
		t.Fatal(got, err, r.historyUser, r.beforeYear)
	}

	r.history = nil
	r.historyErr = errors.New("falló la lectura del historial")
	if _, err := s.History(ctx, "one"); !errors.Is(err, r.historyErr) {
		t.Fatal(err)
	}
}

func TestZoneErrors(t *testing.T) {
	for _, r := range []*repo{{tzErr: errors.New("sin cuenta")}, {zone: "Local"}, {zone: ""}, {zone: "Invalid/Zone"}} {
		s := NewService(r, clock{})
		if _, err := s.Current(context.Background(), "one"); err == nil {
			t.Fatal("se esperaba error de zona")
		}
		if _, err := s.History(context.Background(), "one"); err == nil {
			t.Fatal("se esperaba error de zona")
		}
		if _, err := s.Put(context.Background(), "one", 2026, "texto"); err == nil {
			t.Fatal("se esperaba error de zona")
		}
	}
}
