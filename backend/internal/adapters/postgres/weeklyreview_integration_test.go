//go:build integration

package postgres

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
)

func newWeeklyReviewRepo(e *testEnv) WeeklyReviewRepository {
	return NewWeeklyReviewRepository(e.pool, ids.Generator{})
}

// countGoals cuenta las metas del usuario, directo en SQL.
func (e *testEnv) countGoals(userID string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM weekly_goals WHERE user_id = $1`, userID).Scan(&n); err != nil {
		e.t.Fatalf("contar metas: %v", err)
	}
	return n
}

// noLinks exige en cada meta un id propio y las listas vacías, no nil, y los quita para comparar el resto con lo guardado (que se mandó sin ids ni vínculos).
func noLinks(t *testing.T, reviews []weeklyreview.Review) []weeklyreview.Review {
	t.Helper()
	seen := map[string]bool{}
	for _, r := range reviews {
		for i, g := range r.Goals {
			if g.ID == "" || seen[g.ID] || g.Actions == nil || len(g.Actions) != 0 || g.AreaIDs == nil || len(g.AreaIDs) != 0 || g.GoalIDs == nil || len(g.GoalIDs) != 0 {
				t.Fatalf("meta = %#v; want id propio y vínculos vacíos", g)
			}
			seen[g.ID] = true
			r.Goals[i] = weeklyreview.Goal{Title: g.Title, Progress: g.Progress}
		}
	}
	return reviews
}

// Round trip: la lista sale con la semana más reciente primero, los ocho pasos y las metas en el orden recibido; una revisión sin metas trae Goals vacío, no nil.
func TestWeeklyReviewRoundTrip(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)

	got, err := repo.ListReviews(ctx, u.ID, "2026-12-07", "2026-12-14", false)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("ListReviews sin revisiones = %#v, %v; want lista vacía", got, err)
	}

	older := weeklyreview.Review{
		ID:        e.newID(),
		WeekStart: "2026-12-07",
		Checklist: weeklyreview.Checklist{InboxEmpty: true, ProjectsNextAction: true, WaitingReviewed: true, RemindersReviewed: new(true), PausedReviewed: true, NotesPlaced: new(true), GoalsReviewed: true, GoalsHaveActions: new(true)},
		Goals:     []weeklyreview.Goal{{Title: "Primera", Progress: 0}, {Title: "Segunda", Progress: 55}, {Title: "Tercera", Progress: 100}},
	}
	newer := weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-14", Checklist: weeklyreview.Checklist{PausedReviewed: true}, Goals: []weeklyreview.Goal{}}
	// Se guarda la más nueva primero: el orden de la lista no es el de inserción.
	for _, r := range []weeklyreview.Review{newer, older} {
		if err := repo.Upsert(ctx, u.ID, r); err != nil {
			t.Fatalf("Upsert %s: %v", r.WeekStart, err)
		}
	}
	got, err = repo.ListReviews(ctx, u.ID, "2026-12-07", "2026-12-14", false)
	if want := []weeklyreview.Review{newer, older}; err != nil || !reflect.DeepEqual(noLinks(t, got), want) {
		t.Fatalf("ListReviews = %+v, %v; want %+v", got, err, want)
	}
}

// Guardar de nuevo la misma semana la reemplaza: conserva el id, cambia los ocho pasos y reemplaza todas las metas, hasta dejarlas en cero.
func TestWeeklyReviewUpsertReplacesGoals(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	firstID := e.newID()
	first := weeklyreview.Review{ID: firstID, WeekStart: "2026-12-07", Checklist: weeklyreview.Checklist{InboxEmpty: true}, Goals: []weeklyreview.Goal{{Title: "a", Progress: 10}, {Title: "b", Progress: 20}, {Title: "c", Progress: 30}}}
	if err := repo.Upsert(ctx, u.ID, first); err != nil {
		t.Fatalf("primer Upsert: %v", err)
	}

	second := weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Checklist: weeklyreview.Checklist{GoalsReviewed: true}, Goals: []weeklyreview.Goal{{Title: "d", Progress: 99}}}
	if err := repo.Upsert(ctx, u.ID, second); err != nil {
		t.Fatalf("segundo Upsert: %v", err)
	}
	want := second
	want.ID = firstID
	got, err := repo.ListReviews(ctx, u.ID, "2026-12-07", "2026-12-14", false)
	if err != nil || !reflect.DeepEqual(noLinks(t, got), []weeklyreview.Review{want}) {
		t.Fatalf("ListReviews = %+v, %v; want %+v", got, err, want)
	}
	if n := e.countGoals(u.ID); n != 1 {
		t.Fatalf("metas en la base = %d, want 1", n)
	}

	third := weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Goals: []weeklyreview.Goal{}}
	if err := repo.Upsert(ctx, u.ID, third); err != nil {
		t.Fatalf("tercer Upsert: %v", err)
	}
	third.ID = firstID
	got, err = repo.ListReviews(ctx, u.ID, "2026-12-07", "2026-12-14", false)
	if err != nil || !reflect.DeepEqual(got, []weeklyreview.Review{third}) || e.countGoals(u.ID) != 0 {
		t.Fatalf("ListReviews = %+v, %v; want %+v sin metas", got, err, third)
	}
}

// Dos guardados simultáneos de la misma semana se turnan en el lock de la fila: los dos terminan bien y queda entera la revisión del que confirmó último, sin mezclar metas. Cuál recibe el lock primero lo decide Postgres: el test acepta cualquiera de los dos órdenes. La revisión arranca sin metas: si el reemplazo de metas corriera antes del lock, los dos guardados borrarían nada y el segundo chocaría con las position del primero.
func TestWeeklyReviewConcurrentUpsertsSerialize(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	firstID := e.newID()
	if err := repo.Upsert(ctx, u.ID, weeklyreview.Review{ID: firstID, WeekStart: "2026-12-07", Goals: []weeklyreview.Goal{}}); err != nil {
		t.Fatalf("Upsert inicial: %v", err)
	}

	a := weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Checklist: weeklyreview.Checklist{InboxEmpty: true}, Goals: []weeklyreview.Goal{{Title: "a1", Progress: 10}, {Title: "a2", Progress: 20}, {Title: "a3", Progress: 30}}}
	b := weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Checklist: weeklyreview.Checklist{GoalsReviewed: true}, Goals: []weeklyreview.Goal{{Title: "b1", Progress: 90}}}

	holder, pid := lockRow(t, e, "weekly_reviews", "user_id = $1 AND week_start = $2", u.ID, "2026-12-07")
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	errA, errB := make(chan error, 1), make(chan error, 1)
	go func() { errA <- repo.Upsert(callCtx, u.ID, a) }()
	waitBlockedBy(t, e, pid, 1)
	go func() { errB <- repo.Upsert(callCtx, u.ID, b) }()
	waitBlockedBy(t, e, pid, 2)
	if err := holder.Rollback(ctx); err != nil {
		t.Fatalf("soltar el bloqueo: %v", err)
	}
	if err := <-errA; err != nil {
		t.Fatalf("Upsert A: %v", err)
	}
	if err := <-errB; err != nil {
		t.Fatalf("Upsert B: %v", err)
	}

	got, err := repo.ListReviews(ctx, u.ID, "2026-12-07", "2026-12-14", false)
	if err != nil || len(got) != 1 {
		t.Fatalf("ListReviews = %+v, %v; want una revisión", got, err)
	}
	noLinks(t, got)
	wantA, wantB := a, b
	wantA.ID, wantB.ID = firstID, firstID
	if !reflect.DeepEqual(got[0], wantA) && !reflect.DeepEqual(got[0], wantB) {
		t.Fatalf("revisión = %+v; want entera la de A (%+v) o la de B (%+v)", got[0], wantA, wantB)
	}
	if n := e.countGoals(u.ID); n != len(got[0].Goals) {
		t.Fatalf("metas en la base = %d, want %d", n, len(got[0].Goals))
	}
}

// Dos usuarios no se ven ni se pisan (RN-19): la misma semana es una fila por usuario, y guardar con el id de la revisión de otro falla sin tocarla.
func TestWeeklyReviewIsolatedByUser(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a := e.newUser(identidad.RoleMember)
	b := e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	revA := weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Checklist: weeklyreview.Checklist{InboxEmpty: true, GoalsHaveActions: new(true)}, Goals: []weeklyreview.Goal{{Title: "De A", Progress: 40}}}
	if err := repo.Upsert(ctx, a.ID, revA); err != nil {
		t.Fatalf("Upsert de A: %v", err)
	}

	if got, err := repo.ListReviews(ctx, b.ID, "2026-12-07", "2026-12-14", false); err != nil || len(got) != 0 {
		t.Fatalf("ListReviews de B = %+v, %v; want vacío", got, err)
	}
	revB := weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Checklist: weeklyreview.Checklist{GoalsHaveActions: new(false)}, Goals: []weeklyreview.Goal{{Title: "De B", Progress: 5}}}
	if err := repo.Upsert(ctx, b.ID, revB); err != nil {
		t.Fatalf("Upsert de B en la misma semana: %v", err)
	}
	// B intenta crear una revisión con el id de la de A: choca con la clave primaria y no la pisa.
	stolen := weeklyreview.Review{ID: revA.ID, WeekStart: "2026-12-14", Goals: []weeklyreview.Goal{{Title: "Robada"}}}
	requireSQLState(t, repo.Upsert(ctx, b.ID, stolen), "23505")

	if got, err := repo.ListReviews(ctx, a.ID, "2026-12-07", "2026-12-14", false); err != nil || !reflect.DeepEqual(noLinks(t, got), []weeklyreview.Review{revA}) {
		t.Fatalf("ListReviews de A = %+v, %v; want %+v", got, err, revA)
	}
	if got, err := repo.ListReviews(ctx, b.ID, "2026-12-07", "2026-12-14", false); err != nil || !reflect.DeepEqual(noLinks(t, got), []weeklyreview.Review{revB}) {
		t.Fatalf("ListReviews de B = %+v, %v; want %+v", got, err, revB)
	}
}

// Las revisiones anteriores a los pasos «notas sin lugar», «recordatorios revisados» y «metas con acciones» quedan en NULL y se listan como nil; guardar encima les pone valor. true, false y NULL juntas no se mezclan entre filas, y cada usuario ve y cambia solo lo suyo (RN-19).
func TestWeeklyReviewAddedSteps(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	weeks := []string{"2026-12-14", "2026-12-07", "2026-11-30", "2026-11-23"}
	// Recordatorios va al revés que notas y «metas con acciones» sigue otro patrón: así se ve si las columnas se cruzan.
	metas := map[string]bool{weeks[0]: true, weeks[1]: true, weeks[2]: true, weeks[3]: false}
	save := func(userID, week string, v *bool) {
		t.Helper()
		if err := repo.Upsert(ctx, userID, weeklyreview.Review{ID: e.newID(), WeekStart: week, Checklist: weeklyreview.Checklist{NotesPlaced: v, RemindersReviewed: new(!*v), GoalsHaveActions: new(metas[week])}}); err != nil {
			t.Fatalf("Upsert %s: %v", week, err)
		}
	}
	// Como quedó una fila anterior a la migración: el INSERT no nombra la columna.
	insertOld := func(userID, week string) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, `INSERT INTO weekly_reviews (id, user_id, week_start) VALUES ($1, $2, $3::date)`, e.newID(), userID, week); err != nil {
			t.Fatalf("insertar fila vieja: %v", err)
		}
	}
	check := func(userID string, want ...*bool) {
		t.Helper()
		got, err := repo.ListReviews(ctx, userID, "2026-12-07", "2026-12-14", false)
		if err != nil || len(got) != len(want) {
			t.Fatalf("ListReviews = %+v, %v; want %d revisiones", got, err, len(want))
		}
		for i, r := range got {
			if !reflect.DeepEqual(r.Checklist.NotesPlaced, want[i]) {
				t.Fatalf("%s: NotesPlaced = %v, want %v", r.WeekStart, r.Checklist.NotesPlaced, want[i])
			}
			if got := r.Checklist.RemindersReviewed; (got == nil) != (want[i] == nil) || got != nil && *got == *want[i] {
				t.Fatalf("%s: RemindersReviewed = %v con NotesPlaced = %v", r.WeekStart, got, want[i])
			}
			if got := r.Checklist.GoalsHaveActions; (got == nil) != (want[i] == nil) || got != nil && *got != metas[r.WeekStart] {
				t.Fatalf("%s: GoalsHaveActions = %v con NotesPlaced = %v", r.WeekStart, got, want[i])
			}
		}
	}

	save(a.ID, weeks[0], new(true))
	save(a.ID, weeks[1], new(false))
	insertOld(a.ID, weeks[2])
	save(a.ID, weeks[3], new(true))
	insertOld(b.ID, weeks[1])
	check(a.ID, new(true), new(false), nil, new(true))
	check(b.ID, nil)

	save(b.ID, weeks[1], new(true))
	check(a.ID, new(true), new(false), nil, new(true))
	check(b.ID, new(true))

	save(a.ID, weeks[2], new(false))
	check(a.ID, new(true), new(false), new(false), new(true))
	check(b.ID, new(true))
}

// Borrar la cuenta se lleva sus revisiones y metas.
func TestWeeklyReviewDeletedWithUser(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	if err := repo.Upsert(ctx, u.ID, weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Goals: []weeklyreview.Goal{{Title: "a"}}}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	e.deleteUser(u.ID)
	var reviews int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM weekly_reviews WHERE user_id = $1`, u.ID).Scan(&reviews); err != nil {
		t.Fatalf("contar revisiones: %v", err)
	}
	if reviews != 0 || e.countGoals(u.ID) != 0 {
		t.Fatalf("quedaron %d revisiones y %d metas, want 0", reviews, e.countGoals(u.ID))
	}
}

// La base se defiende sola: CHECK de position, título y avance; UNIQUE de semana y de position; y la FK compuesta que ata la meta al mismo usuario que su revisión. Guardar una cuarta meta revierte toda la transacción.
func TestWeeklyReviewConstraints(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a := e.newUser(identidad.RoleMember)
	b := e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	review := weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Goals: []weeklyreview.Goal{{Title: "Original", Progress: 50}}}
	if err := repo.Upsert(ctx, a.ID, review); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	insertGoal := func(userID string, position int, title string, progress int) error {
		_, err := e.pool.Exec(ctx, `INSERT INTO weekly_goals (id, review_id, user_id, position, title, progress) VALUES ($1, $2, $3, $4, $5, $6)`, e.newID(), review.ID, userID, position, title, progress)
		return err
	}
	tests := []struct {
		name string
		err  error
		code string
	}{
		{name: "position 3", err: insertGoal(a.ID, 3, "x", 0), code: "23514"},
		{name: "position -1", err: insertGoal(a.ID, -1, "x", 0), code: "23514"},
		{name: "progress 101", err: insertGoal(a.ID, 1, "x", 101), code: "23514"},
		{name: "progress -1", err: insertGoal(a.ID, 1, "x", -1), code: "23514"},
		{name: "título vacío", err: insertGoal(a.ID, 1, "", 0), code: "23514"},
		{name: "título solo espacios", err: insertGoal(a.ID, 1, "   ", 0), code: "23514"},
		{name: "título de 201 caracteres", err: insertGoal(a.ID, 1, strings.Repeat("a", 201), 0), code: "23514"},
		{name: "position repetida", err: insertGoal(a.ID, 0, "x", 0), code: "23505"},
		{name: "meta de otro usuario en mi revisión", err: insertGoal(b.ID, 1, "x", 0), code: "23503"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { requireSQLState(t, tt.err, tt.code) })
	}

	_, err := e.pool.Exec(ctx, `INSERT INTO weekly_reviews (id, user_id, week_start) VALUES ($1, $2, '2026-12-07')`, e.newID(), a.ID)
	requireSQLState(t, err, "23505") // una revisión por usuario y semana

	before, err := repo.ListReviews(ctx, a.ID, "2026-12-07", "2026-12-14", false)
	if err != nil {
		t.Fatalf("ListReviews: %v", err)
	}
	tooMany := review
	tooMany.Goals = []weeklyreview.Goal{{Title: "a"}, {Title: "b"}, {Title: "c"}, {Title: "d"}}
	requireSQLState(t, repo.Upsert(ctx, a.ID, tooMany), "23514")
	if got, err := repo.ListReviews(ctx, a.ID, "2026-12-07", "2026-12-14", false); err != nil || !reflect.DeepEqual(got, before) || !reflect.DeepEqual(noLinks(t, got), []weeklyreview.Review{review}) {
		t.Fatalf("ListReviews tras la cuarta meta = %+v, %v; want la revisión original", got, err)
	}
}

// El día de la Revisión semanal sale de user_settings: nil sin fila o sin Revisión semanal, y el de cada usuario por separado.
func TestWeeklyReviewWeekday(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a := e.newUser(identidad.RoleMember)
	b := e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	cfg := NewSettingsRepository(e.pool)

	if got, err := repo.ReviewWeekday(ctx, a.ID); err != nil || got != nil {
		t.Fatalf("ReviewWeekday sin fila = %v, %v; want nil", got, err)
	}
	if err := cfg.Save(ctx, a.ID, settings.Settings{}, nil, nil); err != nil {
		t.Fatalf("Save vacío: %v", err)
	}
	if got, err := repo.ReviewWeekday(ctx, a.ID); err != nil || got != nil {
		t.Fatalf("ReviewWeekday sin Revisión semanal = %v, %v; want nil", got, err)
	}

	if err := cfg.Save(ctx, a.ID, settings.Settings{WeeklyReview: &settings.WeeklyReview{Weekday: time.Sunday, Time: "18:00"}}, nil, nil); err != nil {
		t.Fatalf("Save de A: %v", err)
	}
	if err := cfg.Save(ctx, b.ID, settings.Settings{WeeklyReview: &settings.WeeklyReview{Weekday: time.Wednesday, Time: "09:00"}}, nil, nil); err != nil {
		t.Fatalf("Save de B: %v", err)
	}
	for userID, want := range map[string]time.Weekday{a.ID: time.Sunday, b.ID: time.Wednesday} {
		if got, err := repo.ReviewWeekday(ctx, userID); err != nil || got == nil || *got != want {
			t.Fatalf("ReviewWeekday de %s = %v, %v; want %v", userID, got, err, want)
		}
	}
}

func TestReviewHistoryLimit(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	cfg := NewSettingsRepository(e.pool)
	var saved []weeklyreview.Review
	current := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	for i := 1; i >= -22; i-- {
		if i == -1 {
			continue
		} // Sin revisión la semana anterior.
		r := weeklyreview.Review{ID: e.newID(), WeekStart: current.AddDate(0, 0, 7*i).Format(time.DateOnly), Checklist: weeklyreview.Checklist{InboxEmpty: true, ProjectsNextAction: true, WaitingReviewed: true, RemindersReviewed: new(true), PausedReviewed: true, NotesPlaced: new(true), GoalsReviewed: true, GoalsHaveActions: new(true)}, Goals: []weeklyreview.Goal{{Title: "A", Progress: 25}, {Title: "B", Progress: 50}, {Title: "C", Progress: 75}}}
		if err := repo.Upsert(ctx, a.ID, r); err != nil {
			t.Fatal(err)
		}
		saved = append(saved, r)
	}
	check := func(want []weeklyreview.Review, only bool) {
		t.Helper()
		got, err := repo.ListReviews(ctx, a.ID, "2026-12-09", "2026-12-16", only)
		if err != nil || !reflect.DeepEqual(noLinks(t, got), want) {
			t.Fatalf("recibí %d revisiones, esperaba %d completas: %v", len(got), len(want), err)
		}
	}
	check(saved[:8], false)
	check(saved[1:2], true)
	for _, limit := range []int{1, 20} {
		if err := cfg.Save(ctx, a.ID, settings.Settings{}, nil, &limit); err != nil {
			t.Fatal(err)
		}
		if err := cfg.Save(ctx, a.ID, settings.Settings{}, nil, nil); err != nil {
			t.Fatal(err)
		}
		if st, err := cfg.Get(ctx, a.ID); err != nil || st.ReviewHistoryWeeks != limit {
			t.Fatalf("límite de A: %+v %v", st, err)
		}
		if st, err := cfg.Get(ctx, b.ID); err != nil || st.ReviewHistoryWeeks != 6 {
			t.Fatalf("límite de B: %+v %v", st, err)
		}
		check(saved[:limit+2], false)
	}
	got, err := repo.ListReviews(ctx, a.ID, "2026-12-02", "2026-12-09", true)
	if err != nil || len(got) != 0 {
		t.Fatalf("actual sin revisión: %+v %v", got, err)
	}
}
