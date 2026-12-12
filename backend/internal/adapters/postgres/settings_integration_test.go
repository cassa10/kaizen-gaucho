//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

const notebookURL = "https://notebooklm.google.com/notebook/abc"

func ptr(s string) *string { return &s }

// Las preferencias van por usuario en user_settings: el round trip conserva los tres campos y guardar vacío lo borra.
func TestSettingsRoundTrip(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	_, segs := seededKanban(t, e, u.ID)
	repo := NewSettingsRepository(e.pool)

	got, err := repo.Get(ctx, u.ID)
	if err != nil || !reflect.DeepEqual(got, settings.Settings{}) {
		t.Fatalf("Get sin fila = %+v, %v; want vacío", got, err)
	}

	want := settings.Settings{
		DefaultSegmentID: &segs[0].ID,
		WeeklyReview:     &settings.WeeklyReview{Weekday: time.Monday, Time: "09:05"},
		NotebookLMURL:    ptr(notebookURL),
	}
	if err := repo.Save(ctx, u.ID, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err = repo.Get(ctx, u.ID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Get = %+v, %v; want %+v", got, err, want)
	}

	if err := repo.Save(ctx, u.ID, settings.Settings{}); err != nil {
		t.Fatalf("Save vacío: %v", err)
	}
	got, err = repo.Get(ctx, u.ID)
	if err != nil || !reflect.DeepEqual(got, settings.Settings{}) {
		t.Fatalf("Get tras guardar vacío = %+v, %v; want todo nil", got, err)
	}
}

// Un segmento ajeno o inexistente no se guarda (RN-19) y lo propio queda como estaba.
func TestSettingsForeignSegmentRejected(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	_, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	repo := NewSettingsRepository(e.pool)
	if err := repo.Save(ctx, u.ID, settings.Settings{DefaultSegmentID: &segs[1].ID}); err != nil {
		t.Fatalf("Save propio: %v", err)
	}

	for _, id := range []string{otherSegs[0].ID, e.newID()} {
		err := repo.Save(ctx, u.ID, settings.Settings{DefaultSegmentID: &id, NotebookLMURL: ptr(notebookURL)})
		if !errors.Is(err, settings.ErrSegmentNotFound) {
			t.Fatalf("Save con segmento %s: err = %v, want ErrSegmentNotFound", id, err)
		}
	}
	got, err := repo.Get(ctx, u.ID)
	if err != nil || got.DefaultSegmentID == nil || *got.DefaultSegmentID != segs[1].ID || got.NotebookLMURL != nil {
		t.Fatalf("Get tras intentos ajenos = %+v, %v; want el segmento propio y sin enlace", got, err)
	}
}

// Dos usuarios no se ven ni se pisan: el PUT de uno con un segmento del otro responde ErrSegmentNotFound y no cambia nada.
func TestSettingsIsolatedByUser(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a := e.newUser(identidad.RoleMember)
	b := e.newUser(identidad.RoleMember)
	_, segsA := seededKanban(t, e, a.ID)
	_, segsB := seededKanban(t, e, b.ID)
	repo := NewSettingsRepository(e.pool)
	savedA := settings.Settings{DefaultSegmentID: &segsA[0].ID, WeeklyReview: &settings.WeeklyReview{Weekday: time.Tuesday, Time: "10:00"}, NotebookLMURL: ptr(notebookURL)}
	if err := repo.Save(ctx, a.ID, savedA); err != nil {
		t.Fatalf("Save A: %v", err)
	}

	if got, err := repo.Get(ctx, b.ID); err != nil || !reflect.DeepEqual(got, settings.Settings{}) {
		t.Fatalf("Get de B = %+v, %v; want vacío", got, err)
	}
	if err := repo.Save(ctx, b.ID, settings.Settings{DefaultSegmentID: &segsA[0].ID}); !errors.Is(err, settings.ErrSegmentNotFound) {
		t.Fatalf("Save de B con segmento de A: err = %v, want ErrSegmentNotFound", err)
	}
	savedB := settings.Settings{DefaultSegmentID: &segsB[1].ID}
	if err := repo.Save(ctx, b.ID, savedB); err != nil {
		t.Fatalf("Save de B con su segmento: %v", err)
	}
	if got, err := repo.Get(ctx, a.ID); err != nil || !reflect.DeepEqual(got, savedA) {
		t.Fatalf("Get de A = %+v, %v; want %+v", got, err, savedA)
	}
	if got, err := repo.Get(ctx, b.ID); err != nil || !reflect.DeepEqual(got, savedB) {
		t.Fatalf("Get de B = %+v, %v; want %+v", got, err, savedB)
	}
}

// Una FK rota que no es la del segmento (acá, la cuenta no existe) no es ErrSegmentNotFound: sigue como error de la base.
func TestSettingsOtherForeignKeyStaysDBError(t *testing.T) {
	e := newTestEnv(t)
	err := NewSettingsRepository(e.pool).Save(context.Background(), e.newID(), settings.Settings{})
	requireSQLState(t, err, "23503")
	if errors.Is(err, settings.ErrSegmentNotFound) {
		t.Fatalf("FK de user_id traducida a ErrSegmentNotFound: %v", err)
	}
}

// Guardar las preferencias no borra los filtros del Kanban de la misma fila, y el filtro no borra las preferencias.
func TestSettingsKeepKanbanFilters(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	krepo, segs := seededKanban(t, e, u.ID)
	repo := NewSettingsRepository(e.pool)
	if err := krepo.SaveFilters(ctx, u.ID, kanban.Filter{SegmentID: &segs[0].ID, ShowPaused: true}); err != nil {
		t.Fatalf("SaveFilters: %v", err)
	}

	if err := repo.Save(ctx, u.ID, settings.Settings{NotebookLMURL: ptr(notebookURL)}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	f, err := krepo.Filters(ctx, u.ID)
	if err != nil || f.SegmentID == nil || *f.SegmentID != segs[0].ID || !f.ShowPaused {
		t.Fatalf("Filters tras Save = %+v, %v; want el segmento y show_paused del filtro", f, err)
	}

	if err := krepo.SaveFilters(ctx, u.ID, kanban.Filter{}); err != nil {
		t.Fatalf("SaveFilters vacío: %v", err)
	}
	got, err := repo.Get(ctx, u.ID)
	if err != nil || got.NotebookLMURL == nil || *got.NotebookLMURL != notebookURL {
		t.Fatalf("Get tras SaveFilters = %+v, %v; want el enlace intacto", got, err)
	}
}

// Las CHECK de la migración 00014 rechazan lo que el dominio ya chequea: día fuera de 0 a 6, día y hora separados, hora que no es HH:MM antes de 24:00 y enlace de más de 2048 caracteres.
func TestSettingsMigrationConstraints(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	tooLong := "https://notebooklm.google.com/" + strings.Repeat("a", 2049-len("https://notebooklm.google.com/"))
	tests := []struct {
		name string
		sql  string
		args []any
	}{
		{name: "día 7", sql: `INSERT INTO user_settings (user_id, weekly_review_weekday, weekly_review_time) VALUES ($1, 7, '09:00')`, args: []any{u.ID}},
		{name: "día sin hora", sql: `INSERT INTO user_settings (user_id, weekly_review_weekday) VALUES ($1, 1)`, args: []any{u.ID}},
		{name: "hora sin día", sql: `INSERT INTO user_settings (user_id, weekly_review_time) VALUES ($1, '09:00')`, args: []any{u.ID}},
		{name: "hora con segundos", sql: `INSERT INTO user_settings (user_id, weekly_review_weekday, weekly_review_time) VALUES ($1, 1, '09:05:30')`, args: []any{u.ID}},
		{name: "hora con fracción de segundo", sql: `INSERT INTO user_settings (user_id, weekly_review_weekday, weekly_review_time) VALUES ($1, 1, '09:05:00.5')`, args: []any{u.ID}},
		{name: "hora 24:00:00", sql: `INSERT INTO user_settings (user_id, weekly_review_weekday, weekly_review_time) VALUES ($1, 1, '24:00:00')`, args: []any{u.ID}},
		{name: "enlace de 2049 caracteres", sql: `INSERT INTO user_settings (user_id, notebooklm_url) VALUES ($1, $2)`, args: []any{u.ID, tooLong}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := e.pool.Exec(ctx, tt.sql, tt.args...)
			requireSQLState(t, err, "23514")
		})
	}
}
