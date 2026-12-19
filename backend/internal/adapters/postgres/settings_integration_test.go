//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	settingsapp "github.com/cassa10/kaizen-gaucho/backend/internal/app/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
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
	if err != nil || !reflect.DeepEqual(got, settings.Settings{MaxSecondaries: settings.DefaultMaxSecondaries, ReviewHistoryWeeks: 6}) {
		t.Fatalf("Get sin fila = %+v, %v; want vacío y máximo 5", got, err)
	}

	want := settings.Settings{
		DefaultSegmentID: &segs[0].ID,
		WeeklyReview:     &settings.WeeklyReview{Weekday: time.Monday, Time: "09:05"},
		NotebookLMURL:    ptr(notebookURL),
		MaxSecondaries:   3, ReviewHistoryWeeks: 6,
	}
	if err := repo.Save(ctx, u.ID, want, nil, nil); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err = repo.Get(ctx, u.ID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Get = %+v, %v; want %+v", got, err, want)
	}

	// Sin maxSecondaries, el máximo guardado (3) queda como estaba.
	if err := repo.Save(ctx, u.ID, settings.Settings{}, nil, nil); err != nil {
		t.Fatalf("Save vacío: %v", err)
	}
	got, err = repo.Get(ctx, u.ID)
	if err != nil || !reflect.DeepEqual(got, settings.Settings{MaxSecondaries: 3, ReviewHistoryWeeks: 6}) {
		t.Fatalf("Get tras guardar vacío = %+v, %v; want todo nil y máximo 3", got, err)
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
	if err := repo.Save(ctx, u.ID, settings.Settings{DefaultSegmentID: &segs[1].ID}, nil, nil); err != nil {
		t.Fatalf("Save propio: %v", err)
	}

	for _, id := range []string{otherSegs[0].ID, e.newID()} {
		err := repo.Save(ctx, u.ID, settings.Settings{DefaultSegmentID: &id, NotebookLMURL: ptr(notebookURL)}, nil, nil)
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
	savedA := settings.Settings{ReviewHistoryWeeks: 6, DefaultSegmentID: &segsA[0].ID, WeeklyReview: &settings.WeeklyReview{Weekday: time.Tuesday, Time: "10:00"}, NotebookLMURL: ptr(notebookURL)}
	if err := repo.Save(ctx, a.ID, savedA, nil, nil); err != nil {
		t.Fatalf("Save A: %v", err)
	}

	if got, err := repo.Get(ctx, b.ID); err != nil || !reflect.DeepEqual(got, settings.Settings{MaxSecondaries: settings.DefaultMaxSecondaries, ReviewHistoryWeeks: 6}) {
		t.Fatalf("Get de B = %+v, %v; want vacío y máximo 5", got, err)
	}
	if err := repo.Save(ctx, b.ID, settings.Settings{DefaultSegmentID: &segsA[0].ID}, nil, nil); !errors.Is(err, settings.ErrSegmentNotFound) {
		t.Fatalf("Save de B con segmento de A: err = %v, want ErrSegmentNotFound", err)
	}
	savedB := settings.Settings{ReviewHistoryWeeks: 6, DefaultSegmentID: &segsB[1].ID}
	if err := repo.Save(ctx, b.ID, savedB, nil, nil); err != nil {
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
	err := NewSettingsRepository(e.pool).Save(context.Background(), e.newID(), settings.Settings{}, nil, nil)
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

	if err := repo.Save(ctx, u.ID, settings.Settings{NotebookLMURL: ptr(notebookURL)}, nil, nil); err != nil {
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
		{name: "máximo de secundarias 26", sql: `INSERT INTO user_settings (user_id, max_secondaries) VALUES ($1, 26)`, args: []any{u.ID}},
		{name: "máximo de secundarias negativo", sql: `INSERT INTO user_settings (user_id, max_secondaries) VALUES ($1, -1)`, args: []any{u.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := e.pool.Exec(ctx, tt.sql, tt.args...)
			requireSQLState(t, err, "23514")
		})
	}
}

// El máximo de secundarias va en las preferencias. PlanSecondaryCount cuenta las secundarias del plan de una fecha (0 sin plan), sin la Roca, y UserTimezone lee la zona del usuario: son lo que la app usa para no bajar el máximo debajo del plan de hoy o de mañana.
func TestSettingsMaxSecondariesAndPlanCounts(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	p := newPlanEnv(t, e)
	repo := NewSettingsRepository(e.pool)

	a, b, roca := p.action(t, "a"), p.action(t, "b"), p.action(t, "roca")
	// Con la Roca en el plan la cuenta es 2: la Roca no es secundaria y no suma al tope.
	p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &roca, SecondaryIDs: []string{a, b}})
	if n, err := repo.PlanSecondaryCount(ctx, p.user.ID, planDate); err != nil || n != 2 {
		t.Fatalf("secundarias de hoy = %d, %v; want 2 (sin la Roca)", n, err)
	}
	if n, err := repo.PlanSecondaryCount(ctx, p.user.ID, planDate2); err != nil || n != 0 {
		t.Fatalf("secundarias sin plan = %d, %v; want 0", n, err)
	}
	if tz, err := repo.UserTimezone(ctx, p.user.ID); err != nil || tz == "" {
		t.Fatalf("UserTimezone = %q, %v; want la zona del usuario", tz, err)
	}

	three, zero := 3, 0
	if err := repo.Save(ctx, p.user.ID, settings.Settings{MaxSecondaries: three}, &three, nil); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, err := repo.Get(ctx, p.user.ID); err != nil || got.MaxSecondaries != 3 {
		t.Fatalf("Get tras guardar 3 = %+v, %v; want máximo 3", got, err)
	}
	// Sin maxSecondaries el 3 queda como estaba; con 0 se guarda el 0, que es un máximo válido.
	if err := repo.Save(ctx, p.user.ID, settings.Settings{}, nil, nil); err != nil {
		t.Fatalf("Save sin máximo: %v", err)
	}
	if got, err := repo.Get(ctx, p.user.ID); err != nil || got.MaxSecondaries != 3 {
		t.Fatalf("Get tras guardar sin máximo = %+v, %v; want máximo 3", got, err)
	}
	if err := repo.Save(ctx, p.user.ID, settings.Settings{}, &zero, nil); err != nil {
		t.Fatalf("Save con 0: %v", err)
	}
	if got, err := repo.Get(ctx, p.user.ID); err != nil || got.MaxSecondaries != 0 {
		t.Fatalf("Get tras guardar 0 = %+v, %v; want máximo 0", got, err)
	}
}

func monthlyDay(n int) *settings.MonthlyReview {
	return &settings.MonthlyReview{Kind: settings.MonthlyKindDay, Day: &n, Time: "09:05"}
}

func monthlyLastWeekday(d time.Weekday) *settings.MonthlyReview {
	return &settings.MonthlyReview{Kind: settings.MonthlyKindLastWeekday, Weekday: &d, Time: "10:00"}
}

// La Revisión mensual (RN-58) se guarda y se lee tal cual en sus tres tipos, incluido el domingo (weekday 0) y los extremos del día del mes. El caso de uso con la base real: omitir el campo conserva la guardada y null la borra, y la semanal y la mensual no se pisan entre sí.
func TestSettingsMonthlyReviewPersistence(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := NewSettingsRepository(e.pool)
	svc := settingsapp.NewService(repo, clock.Fake{T: planActionDate})
	weekly := &settings.WeeklyReview{Weekday: time.Monday, Time: "18:30"}
	lastDay := &settings.MonthlyReview{Kind: settings.MonthlyKindLastDay, Time: "23:59"}

	for _, want := range []*settings.MonthlyReview{monthlyDay(1), monthlyDay(28), monthlyLastWeekday(time.Sunday), monthlyLastWeekday(time.Saturday), lastDay} {
		if _, err := svc.Save(ctx, u.ID, inbound.SettingsInput{WeeklyReview: weekly, MonthlyReview: want, SetMonthlyReview: true}); err != nil {
			t.Fatalf("Save %+v: %v", want, err)
		}
		got, err := repo.Get(ctx, u.ID)
		if err != nil || !reflect.DeepEqual(got.MonthlyReview, want) || !reflect.DeepEqual(got.WeeklyReview, weekly) {
			t.Fatalf("Get = %+v, %v; want mensual %+v y semanal %+v", got, err, want, weekly)
		}
	}

	// Sin el campo, la mensual (el último día del mes) queda como estaba y la semanal cambia.
	otherWeekly := &settings.WeeklyReview{Weekday: time.Friday, Time: "08:00"}
	if _, err := svc.Save(ctx, u.ID, inbound.SettingsInput{WeeklyReview: otherWeekly}); err != nil {
		t.Fatalf("Save sin mensual: %v", err)
	}
	if got, err := repo.Get(ctx, u.ID); err != nil || !reflect.DeepEqual(got.MonthlyReview, lastDay) || !reflect.DeepEqual(got.WeeklyReview, otherWeekly) {
		t.Fatalf("Get tras omitirla = %+v, %v; want mensual %+v y semanal %+v", got, err, lastDay, otherWeekly)
	}

	// Borrar la semanal no borra la mensual.
	if _, err := svc.Save(ctx, u.ID, inbound.SettingsInput{}); err != nil {
		t.Fatalf("Save sin semanal: %v", err)
	}
	if got, err := repo.Get(ctx, u.ID); err != nil || got.WeeklyReview != nil || !reflect.DeepEqual(got.MonthlyReview, lastDay) {
		t.Fatalf("Get tras borrar la semanal = %+v, %v; want la mensual intacta", got, err)
	}

	// null la borra sin tocar la semanal.
	if _, err := svc.Save(ctx, u.ID, inbound.SettingsInput{WeeklyReview: weekly, SetMonthlyReview: true}); err != nil {
		t.Fatalf("Save con null: %v", err)
	}
	if got, err := repo.Get(ctx, u.ID); err != nil || got.MonthlyReview != nil || !reflect.DeepEqual(got.WeeklyReview, weekly) {
		t.Fatalf("Get tras borrarla = %+v, %v; want sin mensual y la semanal intacta", got, err)
	}
}

// Dos cuentas no se ven ni se pisan la Revisión mensual (RN-19).
func TestSettingsMonthlyReviewIsolatedByUser(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a := e.newUser(identidad.RoleMember)
	b := e.newUser(identidad.RoleMember)
	repo := NewSettingsRepository(e.pool)
	svc := settingsapp.NewService(repo, clock.Fake{T: planActionDate})
	monthlyA, monthlyB := monthlyLastWeekday(time.Saturday), monthlyDay(15)

	if _, err := svc.Save(ctx, a.ID, inbound.SettingsInput{MonthlyReview: monthlyA, SetMonthlyReview: true}); err != nil {
		t.Fatalf("Save A: %v", err)
	}
	if got, err := repo.Get(ctx, b.ID); err != nil || got.MonthlyReview != nil {
		t.Fatalf("Get de B = %+v, %v; want sin mensual", got, err)
	}
	if _, err := svc.Save(ctx, b.ID, inbound.SettingsInput{MonthlyReview: monthlyB, SetMonthlyReview: true}); err != nil {
		t.Fatalf("Save B: %v", err)
	}
	// Borrar la de B no toca la de A.
	if _, err := svc.Save(ctx, b.ID, inbound.SettingsInput{SetMonthlyReview: true}); err != nil {
		t.Fatalf("Save B con null: %v", err)
	}
	if got, err := repo.Get(ctx, a.ID); err != nil || !reflect.DeepEqual(got.MonthlyReview, monthlyA) {
		t.Fatalf("Get de A = %+v, %v; want %+v", got, err, monthlyA)
	}
	if got, err := repo.Get(ctx, b.ID); err != nil || got.MonthlyReview != nil {
		t.Fatalf("Get de B = %+v, %v; want sin mensual", got, err)
	}
}

// Las CHECK de la migración 00031 dejan solo las combinaciones válidas: todo en null, o un tipo con exactamente sus campos y la hora.
func TestSettingsMonthlyReviewMigrationConstraints(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	const insert = `INSERT INTO user_settings (user_id, monthly_review_kind, monthly_review_day, monthly_review_weekday, monthly_review_time) VALUES ($1, $2, $3, $4, $5::time)`
	tests := []struct {
		name    string
		kind    *string
		day     *int
		weekday *int
		at      *string
	}{
		{name: "tipo desconocido", kind: ptr("first_monday"), weekday: intPtr(1), at: ptr("09:00")},
		{name: "día 0", kind: ptr("day"), day: intPtr(0), at: ptr("09:00")},
		{name: "día 29", kind: ptr("day"), day: intPtr(29), at: ptr("09:00")},
		{name: "día de la semana 7", kind: ptr("last_weekday"), weekday: intPtr(7), at: ptr("09:00")},
		{name: "día de la semana negativo", kind: ptr("last_weekday"), weekday: intPtr(-1), at: ptr("09:00")},
		{name: "day sin día", kind: ptr("day"), at: ptr("09:00")},
		{name: "day con día de la semana de más", kind: ptr("day"), day: intPtr(5), weekday: intPtr(1), at: ptr("09:00")},
		{name: "last_weekday sin día de la semana", kind: ptr("last_weekday"), at: ptr("09:00")},
		{name: "last_weekday con día de más", kind: ptr("last_weekday"), day: intPtr(5), weekday: intPtr(1), at: ptr("09:00")},
		{name: "last_day con día de más", kind: ptr("last_day"), day: intPtr(5), at: ptr("09:00")},
		{name: "last_day con día de la semana de más", kind: ptr("last_day"), weekday: intPtr(1), at: ptr("09:00")},
		{name: "tipo sin hora", kind: ptr("last_day")},
		{name: "hora sin tipo", at: ptr("09:00")},
		{name: "día sin tipo", day: intPtr(5)},
		{name: "día de la semana sin tipo", weekday: intPtr(5)},
		{name: "hora con segundos", kind: ptr("last_day"), at: ptr("09:05:30")},
		{name: "hora 24:00:00", kind: ptr("last_day"), at: ptr("24:00:00")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := e.pool.Exec(ctx, insert, u.ID, tt.kind, tt.day, tt.weekday, tt.at)
			requireSQLState(t, err, "23514")
		})
	}
}

// Dos guardados de la misma cuenta quedan en cola detrás del bloqueo de users: el primero fija la mensual y el segundo la omite y cambia la semanal. Postgres los atiende en el orden en que se encolaron (el del tuple lock), igual que en TestPlanLimitConcurrent. "Conservar" se resuelve con lo guardado que lee el segundo ya dentro del bloqueo, así que ve la mensual del primero. Si se resolviera antes del bloqueo, el segundo habría leído la mensual vieja y la guardaría encima: la mensual final sería la vieja y el test falla.
func TestSettingsMonthlyKeepConcurrent(t *testing.T) {
	e := newTestEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	u := e.newUser(identidad.RoleMember)
	repo := NewSettingsRepository(e.pool)
	svc := settingsapp.NewService(repo, clock.Fake{T: planActionDate})
	old, fixed := monthlyDay(5), monthlyLastWeekday(time.Saturday)
	weeklyA := &settings.WeeklyReview{Weekday: time.Monday, Time: "18:30"}
	weeklyB := &settings.WeeklyReview{Weekday: time.Friday, Time: "08:00"}
	if _, err := svc.Save(ctx, u.ID, inbound.SettingsInput{MonthlyReview: old, SetMonthlyReview: true}); err != nil {
		t.Fatalf("Save inicial: %v", err)
	}

	holder, pid := lockRow(t, e, "users", "id = $1", u.ID)
	one, two := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := svc.Save(ctx, u.ID, inbound.SettingsInput{WeeklyReview: weeklyA, MonthlyReview: fixed, SetMonthlyReview: true})
		one <- err
	}()
	waitBlockedBy(t, e, pid, 1)
	go func() {
		_, err := svc.Save(ctx, u.ID, inbound.SettingsInput{WeeklyReview: weeklyB})
		two <- err
	}()
	waitBlockedBy(t, e, pid, 2)
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err1, err2 := <-one, <-two; err1 != nil || err2 != nil {
		t.Fatalf("primera = %v, segunda = %v; se esperaba nil en las dos", err1, err2)
	}

	got, err := repo.Get(ctx, u.ID)
	if err != nil || !reflect.DeepEqual(got.MonthlyReview, fixed) || !reflect.DeepEqual(got.WeeklyReview, weeklyB) {
		t.Fatalf("Get = %+v, %v; want mensual %+v del primero y semanal %+v del segundo", got, err, fixed, weeklyB)
	}
}
