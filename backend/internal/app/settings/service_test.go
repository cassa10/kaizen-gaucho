package settings

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

func newService(repo *fakeRepo) *Service {
	return NewService(repo)
}

// Sin fila guardada, Get devuelve todo en nil: el cliente recibe las preferencias vacías.
func TestGetWithoutRowIsEmpty(t *testing.T) {
	t.Parallel()
	svc := newService(&fakeRepo{rows: map[string]settings.Settings{}})
	got, err := svc.Get(context.Background(), userA)
	if err != nil || !reflect.DeepEqual(got, settings.Settings{}) {
		t.Fatalf("Get = %+v, %v; want vacío", got, err)
	}
}

func TestGetReturnsSavedSettings(t *testing.T) {
	t.Parallel()
	want := settings.Settings{DefaultSegmentID: ptr("seg-1"), WeeklyReview: &settings.WeeklyReview{Weekday: time.Monday, Time: "18:30"}, NotebookLMURL: ptr("https://notebooklm.google.com/x")}
	svc := newService(&fakeRepo{rows: map[string]settings.Settings{userA: want}})
	got, err := svc.Get(context.Background(), userA)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Get = %+v, %v; want %+v", got, err, want)
	}
	if got, _ := svc.Get(context.Background(), userB); !reflect.DeepEqual(got, settings.Settings{}) {
		t.Fatalf("Get(userB) = %+v; las preferencias de otro usuario no se leen", got)
	}
}

func TestGetRepoError(t *testing.T) {
	t.Parallel()
	svc := newService(&fakeRepo{getErr: errBoom})
	if _, err := svc.Get(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("Get err = %v, want errBoom", err)
	}
}

// Save guarda lo validado: el enlace sale recortado y la Revisión semanal tal cual.
func TestSaveStoresValidatedSettings(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{rows: map[string]settings.Settings{}}
	svc := newService(repo)
	in := inbound.SettingsInput{
		DefaultSegmentID: ptr("seg-1"),
		WeeklyReview:     &settings.WeeklyReview{Weekday: time.Sunday, Time: "09:05"},
		NotebookLMURL:    "  https://notebooklm.google.com/x  ",
	}
	got, err := svc.Save(context.Background(), userA, in)
	want := settings.Settings{DefaultSegmentID: ptr("seg-1"), WeeklyReview: &settings.WeeklyReview{Weekday: time.Sunday, Time: "09:05"}, NotebookLMURL: ptr("https://notebooklm.google.com/x")}
	if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(repo.rows[userA], want) {
		t.Fatalf("Save = %+v, %v; guardado %+v; want %+v", got, err, repo.rows[userA], want)
	}
	if _, ok := repo.rows[userB]; ok {
		t.Fatalf("Save de userA tocó a userB")
	}
}

// Un enlace vacío y una Revisión semanal nula se guardan como null: el PUT reemplaza todo.
func TestSaveNullClearsSettings(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{rows: map[string]settings.Settings{userA: {DefaultSegmentID: ptr("seg-1"), WeeklyReview: &settings.WeeklyReview{Time: "09:00"}, NotebookLMURL: ptr("https://notebooklm.google.com/x")}}}
	got, err := newService(repo).Save(context.Background(), userA, inbound.SettingsInput{NotebookLMURL: " "})
	if err != nil || !reflect.DeepEqual(got, settings.Settings{}) || !reflect.DeepEqual(repo.rows[userA], settings.Settings{}) {
		t.Fatalf("Save = %+v, %v; want todo en nil", got, err)
	}
}

// Una Revisión semanal o un enlace inválidos responden su error y no tocan la base.
func TestSaveRejectsInvalidInputWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      inbound.SettingsInput
		wantErr error
	}{
		{name: "día fuera de rango", in: inbound.SettingsInput{WeeklyReview: &settings.WeeklyReview{Weekday: 7, Time: "09:00"}}, wantErr: settings.ErrInvalidWeekday},
		{name: "hora inválida", in: inbound.SettingsInput{WeeklyReview: &settings.WeeklyReview{Weekday: time.Monday, Time: "24:00"}}, wantErr: settings.ErrInvalidReviewTime},
		{name: "enlace http", in: inbound.SettingsInput{NotebookLMURL: "http://notebooklm.google.com"}, wantErr: settings.ErrInvalidNotebookLMURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &fakeRepo{rows: map[string]settings.Settings{}}
			_, err := newService(repo).Save(context.Background(), userA, tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if repo.saves != 0 {
				t.Fatalf("se guardó %d veces con entrada inválida", repo.saves)
			}
		})
	}
}

// Un segmento ajeno llega desde la base como settings.ErrSegmentNotFound; el servicio lo devuelve sin cambiarlo.
func TestSaveSegmentNotFound(t *testing.T) {
	t.Parallel()
	svc := newService(&fakeRepo{rows: map[string]settings.Settings{}, saveErr: settings.ErrSegmentNotFound})
	_, err := svc.Save(context.Background(), userA, inbound.SettingsInput{DefaultSegmentID: ptr("seg-ajeno")})
	if !errors.Is(err, settings.ErrSegmentNotFound) {
		t.Fatalf("err = %v, want ErrSegmentNotFound", err)
	}
}

func TestSaveRepoError(t *testing.T) {
	t.Parallel()
	svc := newService(&fakeRepo{rows: map[string]settings.Settings{}, saveErr: errBoom})
	if _, err := svc.Save(context.Background(), userA, inbound.SettingsInput{}); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}
