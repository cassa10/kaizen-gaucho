package reading

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

type fakeRepo struct {
	saved   reading.Reading
	deleted string
	err     error
	note    reading.Note
	comment string
}

func (f *fakeRepo) ListNotes(context.Context, string) ([]reading.Note, error) {
	return []reading.Note{f.note}, nil
}
func (f *fakeRepo) SaveNote(_ context.Context, _ string, n reading.Note) (reading.Note, error) {
	f.note = n
	return n, nil
}
func (f *fakeRepo) DeleteNote(_ context.Context, _, id string) error {
	f.deleted = id
	return f.err
}
func (f *fakeRepo) PlaceNote(_ context.Context, _, id string, p reading.Place) (reading.Note, error) {
	f.note = reading.Note{ID: id, Place: p}
	return f.note, f.err
}
func (f *fakeRepo) Convert(_ context.Context, _, id, comment string) (reading.Note, error) {
	f.comment = comment
	return reading.Note{ID: id, Comment: comment}, f.err
}

func (f *fakeRepo) List(context.Context, string) ([]reading.Reading, error) {
	return []reading.Reading{f.saved}, nil
}
func (f *fakeRepo) Save(_ context.Context, _ string, r reading.Reading) (reading.Reading, error) {
	f.saved = r
	return r, nil
}
func (f *fakeRepo) Delete(_ context.Context, _, id string) error {
	f.deleted = id
	return f.err
}

func TestSave(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	rating := 4
	if _, err := svc.Save(ctx, "u", reading.Reading{Title: " "}); !errors.Is(err, reading.ErrTitle) || repo.saved.Title != "" {
		t.Fatal(err, repo.saved)
	}
	created, err := svc.Save(ctx, "u", reading.Reading{Title: " Nota ", Status: reading.StatusRead, Rating: &rating})
	if err != nil || created.Title != "Nota" || created.Status != reading.StatusUnread || created.Rating != nil || repo.saved != created {
		t.Fatal(created, err)
	}
	updated, err := svc.Save(ctx, "u", reading.Reading{ID: "id", Title: "Nota", Status: reading.StatusRead, Rating: &rating})
	if err != nil || updated.Status != reading.StatusRead || updated.Rating != &rating {
		t.Fatal(updated, err)
	}
}

func TestListDelete(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	if list, err := svc.List(ctx, "u"); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	if err := svc.Delete(ctx, "u", "a"); err != nil || repo.deleted != "a" {
		t.Fatal(err, repo.deleted)
	}
	repo.err = reading.ErrNotFound
	if err := svc.Delete(ctx, "u", "b"); !errors.Is(err, reading.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestNotes(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	rating := 4
	if _, err := svc.SaveNote(ctx, "u", reading.Note{Title: " "}); !errors.Is(err, reading.ErrTitle) || repo.note.Title != "" {
		t.Fatal(err, repo.note)
	}
	created, err := svc.SaveNote(ctx, "u", reading.Note{Title: " Nota ", Rating: &rating})
	if err != nil || created.Title != "Nota" || created.Rating != nil || repo.note != created {
		t.Fatal(created, err)
	}
	if updated, err := svc.SaveNote(ctx, "u", reading.Note{ID: "id", Title: "Nota", Rating: &rating}); err != nil || updated.Rating != &rating {
		t.Fatal(updated, err)
	}
	if list, err := svc.ListNotes(ctx, "u"); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	if err := svc.DeleteNote(ctx, "u", "a"); err != nil || repo.deleted != "a" {
		t.Fatal(err, repo.deleted)
	}
	if _, err := svc.Convert(ctx, "u", "id", strings.Repeat("a", 501)); !errors.Is(err, reading.ErrComment) || repo.comment != "" {
		t.Fatal(err, repo.comment)
	}
	if got, err := svc.Convert(ctx, "u", "id", " sí "); err != nil || got.Comment != "sí" {
		t.Fatal(got, err)
	}
}

func TestPlaceNote(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	if _, err := svc.PlaceNote(ctx, "u", "n", reading.Place{Type: reading.PlaceProject}); !errors.Is(err, reading.ErrPlaceID) || repo.note.ID != "" {
		t.Fatal(err, repo.note)
	}
	if got, err := svc.PlaceNote(ctx, "u", "n", reading.Place{Type: reading.PlaceArchive}); err != nil || got.Place.Type != reading.PlaceArchive || repo.note != got {
		t.Fatal(got, err)
	}
}
