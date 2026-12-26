//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
)

const (
	linkWeek    = "2026-12-07"
	linkCurrent = "2026-12-14" // linkWeek es la semana pasada
)

// goalEnv es linkEnv (dos áreas, cada una con un objetivo, y un proyecto) con el repo de la revisión.
type goalEnv struct {
	linkEnv
	reviews WeeklyReviewRepository
}

func newGoalEnv(t *testing.T) goalEnv {
	t.Helper()
	l := newLinkEnv(t)
	return goalEnv{linkEnv: l, reviews: newWeeklyReviewRepo(l.e)}
}

// action inserta una acción del proyecto del usuario del entorno. set es el SET que la lleva al tipo que se quiera.
func (g goalEnv) action(t *testing.T, set string) string {
	t.Helper()
	id := g.e.newID()
	if _, err := g.e.pool.Exec(g.ctx, `INSERT INTO next_actions (id, user_id, title, context_id, segment_id, project_id) VALUES ($1, $2, 'Acción', $3, $4, $5)`,
		id, g.user, g.e.contextID(t, g.repo, g.user, "computer"), g.segments, g.project); err != nil {
		t.Fatalf("insertar acción: %v", err)
	}
	if set != "" {
		if _, err := g.e.pool.Exec(g.ctx, `UPDATE next_actions SET `+set+` WHERE id = $1`, id); err != nil {
			t.Fatalf("cambiar acción: %v", err)
		}
	}
	return id
}

func acts(ids ...string) []weeklyreview.GoalAction {
	out := make([]weeklyreview.GoalAction, len(ids))
	for i, id := range ids {
		out[i].ID = id
	}
	return out
}

func (g goalEnv) upsert(week string, goals ...weeklyreview.Goal) error {
	return g.reviews.Upsert(g.ctx, g.user, weeklyreview.Review{ID: g.e.newID(), WeekStart: week, Goals: goals})
}

func (g goalEnv) list(t *testing.T) []weeklyreview.Review {
	t.Helper()
	got, err := g.reviews.ListReviews(g.ctx, g.user, linkCurrent, "2026-12-21", false)
	if err != nil {
		t.Fatalf("ListReviews: %v", err)
	}
	return got
}

// save guarda las metas en linkWeek y las devuelve releídas.
func (g goalEnv) save(t *testing.T, goals ...weeklyreview.Goal) []weeklyreview.Goal {
	t.Helper()
	if err := g.upsert(linkWeek, goals...); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	return g.goalsNow(t)
}

func (g goalEnv) goalsNow(t *testing.T) []weeklyreview.Goal {
	t.Helper()
	for _, r := range g.list(t) {
		if r.WeekStart == linkWeek {
			return r.Goals
		}
	}
	t.Fatal("no está la semana")
	return nil
}

func wantGoalLinks(t *testing.T, got weeklyreview.Goal, actions, areas, objectives []string) {
	t.Helper()
	gotActions := []string{}
	for _, a := range got.Actions {
		gotActions = append(gotActions, a.ID)
	}
	slices.Sort(actions)
	if !slices.Equal(gotActions, actions) || !slices.Equal(got.AreaIDs, areas) || !slices.Equal(got.GoalIDs, objectives) {
		t.Fatalf("%s: vínculos = (%v, %v, %v), want (%v, %v, %v)", got.Title, gotActions, got.AreaIDs, got.GoalIDs, actions, areas, objectives)
	}
}

// El id de cada meta se conserva al cambiarle el título y la posición; quitar una meta borra solo esa y una nueva recibe otro id.
func TestWeeklyGoalKeepsID(t *testing.T) {
	g := newGoalEnv(t)
	first := g.save(t, weeklyreview.Goal{Title: "a", Progress: 1}, weeklyreview.Goal{Title: "b", Progress: 2})
	a, b := first[0].ID, first[1].ID
	swapped := g.save(t, weeklyreview.Goal{ID: b, Title: "b2", Progress: 3}, weeklyreview.Goal{ID: a, Title: "a2", Progress: 4})
	if swapped[0].ID != b || swapped[0].Title != "b2" || swapped[1].ID != a || swapped[1].Title != "a2" {
		t.Fatalf("metas = %+v; want %s y %s intercambiadas", swapped, b, a)
	}
	got := g.save(t, weeklyreview.Goal{ID: a, Title: "a3"}, weeklyreview.Goal{Title: "nueva"})
	if len(got) != 2 || got[0].ID != a || got[1].ID == b || got[1].ID == "" || g.e.countGoals(g.user) != 2 {
		t.Fatalf("metas = %+v; want %s y una nueva, sin %s", got, a, b)
	}
}

// Los vínculos vuelven ordenados (acciones por id, áreas por id, objetivos por área e id), con título y estado. Vale cualquier acción propia, la misma en dos metas, y el conteo del proyecto no cambia.
func TestWeeklyGoalLinksRoundTrip(t *testing.T) {
	g := newGoalEnv(t)
	open := g.action(t, "")
	done := g.action(t, "done = true, done_at = '2026-12-08T12:00:00Z'")
	delegated := g.action(t, "delegated_to = 'Ana', follow_up_date = '2026-12-20'")
	reminder := g.action(t, "is_reminder = true, reminder_at = '2026-12-20T12:00:00Z'")
	someday := g.action(t, "someday = true, project_id = NULL") // sin proyecto
	before, err := g.repo.ListProjects(g.ctx, g.user, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := g.save(t,
		weeklyreview.Goal{Title: "a", Actions: acts(someday, reminder, delegated, done, open), AreaIDs: idList(g.area2, g.area1), GoalIDs: idList(g.goal2, g.goal1)},
		weeklyreview.Goal{Title: "b", Actions: acts(open), AreaIDs: idList(g.area2)},
	)
	areas := []string{g.area1, g.area2}
	objectives := []string{g.goal1, g.goal2}
	if g.area2 < g.area1 {
		slices.Reverse(areas)
		slices.Reverse(objectives)
	}
	wantGoalLinks(t, got[0], []string{open, done, delegated, reminder, someday}, areas, objectives)
	wantGoalLinks(t, got[1], []string{open}, []string{g.area2}, []string{})
	for _, a := range got[0].Actions {
		if (a.ID == someday) != (a.ProjectTitle == nil) || a.ProjectTitle != nil && *a.ProjectTitle != "Proyecto de prueba" {
			t.Fatalf("acción = %+v; want título de proyecto, nil solo sin proyecto", a)
		}
		if a.Title != "Acción" || a.Done != (a.ID == done) {
			t.Fatalf("acción = %+v", a)
		}
	}
	after, err := g.repo.ListProjects(g.ctx, g.user, nil)
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("proyectos = %+v, %v; want sin cambios %+v", after, err, before)
	}
}

// Un id de meta que no es de esta semana, o un vínculo ajeno, inexistente o fuera de las áreas de su meta, no guarda nada.
func TestWeeklyGoalRejectedKeepsPrevious(t *testing.T) {
	g := newGoalEnv(t)
	other := newGoalEnv(t)
	action := g.action(t, "")
	kept := g.save(t, weeklyreview.Goal{Title: "a", Progress: 10, Actions: acts(action), AreaIDs: idList(g.area1), GoalIDs: idList(g.goal1)})
	if err := g.upsert(linkCurrent, weeklyreview.Goal{Title: "otra semana"}); err != nil {
		t.Fatal(err)
	}
	otherWeek := g.list(t)[0].Goals[0].ID
	foreign := other.save(t, weeklyreview.Goal{Title: "ajena"})[0].ID
	foreignAction := other.action(t, "")
	before := g.list(t)

	tests := []struct {
		name string
		goal weeklyreview.Goal
		want error
	}{
		{"meta de otro usuario", weeklyreview.Goal{ID: foreign}, weeklyreview.ErrInvalidGoalID},
		{"meta de otra semana", weeklyreview.Goal{ID: otherWeek}, weeklyreview.ErrInvalidGoalID},
		{"meta inexistente", weeklyreview.Goal{ID: g.e.newID()}, weeklyreview.ErrInvalidGoalID},
		{"acción ajena", weeklyreview.Goal{Actions: acts(foreignAction)}, weeklyreview.ErrInvalidGoalActions},
		{"acción inexistente", weeklyreview.Goal{Actions: acts(g.e.newID())}, weeklyreview.ErrInvalidGoalActions},
		{"área ajena", weeklyreview.Goal{AreaIDs: idList(other.area1)}, weeklyreview.ErrInvalidGoalAreas},
		{"objetivo ajeno", weeklyreview.Goal{AreaIDs: idList(g.area1), GoalIDs: idList(other.goal1)}, weeklyreview.ErrInvalidGoalObjectives},
		{"objetivo de un área de otra meta", weeklyreview.Goal{AreaIDs: idList(g.area1), GoalIDs: idList(g.goal2)}, weeklyreview.ErrInvalidGoalObjectives},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.goal.Title = "nueva"
			// La segunda meta vincula el área 2: no alcanza para el objetivo de la primera.
			// El checklist difiere del guardado: tampoco tiene que quedar.
			err := g.reviews.Upsert(g.ctx, g.user, weeklyreview.Review{ID: g.e.newID(), WeekStart: linkWeek,
				Checklist: weeklyreview.Checklist{InboxEmpty: true, PausedReviewed: true, GoalsReviewed: true},
				Goals:     []weeklyreview.Goal{tt.goal, {Title: "b", AreaIDs: idList(g.area2)}}})
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if got := g.list(t); !reflect.DeepEqual(got, before) {
				t.Fatalf("revisiones = %+v; want intactas %+v", got, before)
			}
		})
	}
	wantGoalLinks(t, kept[0], []string{action}, []string{g.area1}, []string{g.goal1})
}

// Una acción cuenta como hecha solo si se completó hasta las 23:59:59 locales del último día de la semana, en la zona de cada usuario. El avance manual de una semana pasada no cambia.
func TestWeeklyGoalDoneCutoffUsesUserTimezone(t *testing.T) {
	tokyo, newYork := newGoalEnv(t), newGoalEnv(t)
	setTZ := func(g goalEnv, tz string) {
		t.Helper()
		if _, err := g.e.pool.Exec(g.ctx, `UPDATE users SET timezone = $2 WHERE id = $1`, g.user, tz); err != nil {
			t.Fatal(err)
		}
	}
	setTZ(tokyo, "Asia/Tokyo")
	setTZ(newYork, "America/New_York")
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	doneAt := func(g goalEnv, at time.Time) string {
		return g.action(t, "done = true, done_at = '"+at.UTC().Format(time.RFC3339)+"'")
	}
	lastSecond := time.Date(2026, 12, 13, 23, 59, 59, 0, loc)
	midnight := time.Date(2026, 12, 14, 0, 0, 0, 0, loc)
	for _, tc := range []struct {
		env  goalEnv
		want []bool
	}{{tokyo, []bool{true, false}}, {newYork, []bool{true, true}}} { // en Nueva York las dos son del domingo
		in, out := doneAt(tc.env, lastSecond), doneAt(tc.env, midnight)
		got := tc.env.save(t, weeklyreview.Goal{Title: "a", Progress: 40, Actions: acts(in, out)})[0]
		byID := map[string]bool{}
		for _, a := range got.Actions {
			byID[a.ID] = a.Done
		}
		if byID[in] != tc.want[0] || byID[out] != tc.want[1] || got.Progress != 40 {
			t.Fatalf("meta = %+v; want done %v y avance 40", got, tc.want)
		}
	}
}

// El corte es la medianoche local aunque el horario cambie ese fin de semana: en Nueva York la semana del 2026-10-26 termina el domingo 2026-11-01, cuando se pasa de UTC-4 a UTC-5, así que el lunes empieza a las 05:00 UTC y no a las 04:00.
func TestWeeklyGoalDoneCutoffAcrossDST(t *testing.T) {
	g := newGoalEnv(t)
	if _, err := g.e.pool.Exec(g.ctx, `UPDATE users SET timezone = 'America/New_York' WHERE id = $1`, g.user); err != nil {
		t.Fatal(err)
	}
	before := g.action(t, "done = true, done_at = '2026-11-02T04:59:59Z'")
	midnight := g.action(t, "done = true, done_at = '2026-11-02T05:00:00Z'")
	if err := g.upsert("2026-10-26", weeklyreview.Goal{Title: "a", Actions: acts(before, midnight)}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	for _, a := range g.list(t)[0].Goals[0].Actions {
		if a.Done != (a.ID == before) {
			t.Fatalf("acción = %+v; want hecha solo %s", a, before)
		}
	}
}

// Quitar el vínculo con un objetivo mientras ese objetivo cambia de área no se traba (40P01): el guardado espera al cambio antes de tocar las tablas de unión. El holder frena al cambio de área después de que borró el vínculo de la segunda meta y antes de mover el de la primera.
func TestWeeklyGoalUpsertWaitsForGoalMove(t *testing.T) {
	g := newGoalEnv(t)
	saved := g.save(t,
		weeklyreview.Goal{Title: "con las dos", AreaIDs: idList(g.area1, g.area2), GoalIDs: idList(g.goal1)},
		weeklyreview.Goal{Title: "solo la vieja", AreaIDs: idList(g.area1), GoalIDs: idList(g.goal1)},
		weeklyreview.Goal{Title: "frenada", AreaIDs: idList(g.area1), GoalIDs: idList(g.goal1)},
	)
	holder, pid := lockRow(t, g.e, "weekly_goal_goals", "weekly_goal_id = $1", saved[2].ID)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	moved, upserted := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := g.goals.Save(ctx, g.user, goal.Goal{ID: g.goal1, Title: "Objetivo Salud", AreaID: g.area2, Horizon: goal.LongTerm})
		moved <- err
	}()
	waitBlockedBy(t, g.e, pid, 1)
	go func() {
		upserted <- g.reviews.Upsert(ctx, g.user, weeklyreview.Review{ID: g.e.newID(), WeekStart: linkWeek, Goals: []weeklyreview.Goal{
			{ID: saved[0].ID, Title: "con las dos", AreaIDs: idList(g.area1, g.area2)},
			{ID: saved[1].ID, Title: "solo la vieja"},
			{ID: saved[2].ID, Title: "frenada"},
		}})
	}()
	waitBlockedBy(t, g.e, pid, 2)
	if err := holder.Commit(ctx); err != nil {
		t.Fatalf("confirmar holder: %v", err)
	}
	if err := <-moved; err != nil {
		t.Fatalf("Save del objetivo: %v", err)
	}
	if err := <-upserted; err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	areas := []string{g.area1, g.area2}
	slices.Sort(areas)
	got := g.goalsNow(t)
	wantGoalLinks(t, got[0], []string{}, areas, []string{})
	wantGoalLinks(t, got[1], []string{}, []string{}, []string{})
}

// Cada usuario ve solo sus vínculos, y la base no deja atar una meta a datos de otro (RN-19).
func TestWeeklyGoalLinksIsolatedByUser(t *testing.T) {
	g, other := newGoalEnv(t), newGoalEnv(t)
	mine, theirs := g.action(t, ""), other.action(t, "")
	got := g.save(t, weeklyreview.Goal{Title: "a", Actions: acts(mine), AreaIDs: idList(g.area1), GoalIDs: idList(g.goal1)})
	otherGoals := other.save(t, weeklyreview.Goal{Title: "b", Actions: acts(theirs), AreaIDs: idList(other.area1), GoalIDs: idList(other.goal1)})
	wantGoalLinks(t, g.goalsNow(t)[0], []string{mine}, []string{g.area1}, []string{g.goal1})
	wantGoalLinks(t, otherGoals[0], []string{theirs}, []string{other.area1}, []string{other.goal1})
	for _, q := range []struct {
		sql string
		id  string
	}{
		{`INSERT INTO weekly_goal_actions (weekly_goal_id, action_id, user_id) VALUES ($1, $2, $3)`, theirs},
		{`INSERT INTO weekly_goal_areas (weekly_goal_id, area_id, user_id) VALUES ($1, $2, $3)`, other.area1},
	} {
		_, err := g.e.pool.Exec(g.ctx, q.sql, got[0].ID, q.id, g.user)
		requireSQLState(t, err, "23503")
	}
}

// Borrar un objetivo, un área o una acción quita solo ese vínculo: la meta queda, con lo demás.
func TestWeeklyGoalDeletesRemoveOnlyLinks(t *testing.T) {
	g := newGoalEnv(t)
	a1, a2 := g.action(t, ""), g.action(t, "")
	g.save(t, weeklyreview.Goal{Title: "a", Progress: 30, Actions: acts(a1, a2), AreaIDs: idList(g.area1, g.area2), GoalIDs: idList(g.goal1, g.goal2)})

	if err := g.goals.Delete(g.ctx, g.user, g.goal2); err != nil {
		t.Fatal(err)
	}
	areas := []string{g.area1, g.area2}
	slices.Sort(areas)
	wantGoalLinks(t, g.goalsNow(t)[0], []string{a1, a2}, areas, []string{g.goal1})
	if err := g.areas.Delete(g.ctx, g.user, g.area1); err != nil {
		t.Fatal(err)
	}
	wantGoalLinks(t, g.goalsNow(t)[0], []string{a1, a2}, []string{g.area2}, []string{})
	if _, err := g.e.pool.Exec(g.ctx, `DELETE FROM next_actions WHERE id = $1`, a1); err != nil {
		t.Fatal(err)
	}
	got := g.goalsNow(t)[0]
	wantGoalLinks(t, got, []string{a2}, []string{g.area2}, []string{})
	if got.Progress != 30 {
		t.Fatalf("avance = %d, want 30", got.Progress)
	}
}

// Si un objetivo cambia de área lo conservan solo las metas que también tienen vinculada el área nueva; las áreas de las metas no cambian.
func TestWeeklyGoalObjectiveMovesArea(t *testing.T) {
	g := newGoalEnv(t)
	g.save(t,
		weeklyreview.Goal{Title: "con las dos", AreaIDs: idList(g.area1, g.area2), GoalIDs: idList(g.goal1)},
		weeklyreview.Goal{Title: "solo la vieja", AreaIDs: idList(g.area1), GoalIDs: idList(g.goal1)},
	)
	if _, err := g.goals.Save(g.ctx, g.user, goal.Goal{ID: g.goal1, Title: "Objetivo Salud", AreaID: g.area2, Horizon: goal.LongTerm}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	areas := []string{g.area1, g.area2}
	slices.Sort(areas)
	got := g.goalsNow(t)
	wantGoalLinks(t, got[0], []string{}, areas, []string{g.goal1})
	wantGoalLinks(t, got[1], []string{}, []string{g.area1}, []string{})
}

// Un borrado de área en curso hace esperar al guardado, que falla con el error de dominio (422) y no con un 500.
func TestWeeklyGoalUpsertWaitsForAreaDelete(t *testing.T) {
	g := newGoalEnv(t)
	holder, pid := lockRow(t, g.e, "areas", "id = $1 AND user_id = $2", g.area1, g.user)
	if _, err := holder.Exec(g.ctx, `DELETE FROM areas WHERE id = $1`, g.area1); err != nil {
		t.Fatal(err)
	}
	err := afterHolder(t, g.linkEnv, holder, pid, func(c context.Context) error {
		return g.reviews.Upsert(c, g.user, weeklyreview.Review{ID: g.e.newID(), WeekStart: linkWeek, Goals: []weeklyreview.Goal{{Title: "a", AreaIDs: idList(g.area1)}}})
	})
	if !errors.Is(err, weeklyreview.ErrInvalidGoalAreas) {
		t.Fatalf("err = %v, want ErrInvalidGoalAreas", err)
	}
}

// Borrar la cuenta con metas vinculadas borra todo, sin chocar con las FK de los vínculos.
func TestWeeklyGoalLinksDeletedWithUser(t *testing.T) {
	g := newGoalEnv(t)
	g.save(t, weeklyreview.Goal{Title: "a", Actions: acts(g.action(t, "")), AreaIDs: idList(g.area1), GoalIDs: idList(g.goal1)})
	g.e.deleteUser(g.user)
	var n int
	if err := g.e.pool.QueryRow(g.ctx, `SELECT (SELECT count(*) FROM weekly_goal_actions WHERE user_id = $1) + (SELECT count(*) FROM weekly_goal_areas WHERE user_id = $1) + (SELECT count(*) FROM weekly_goal_goals WHERE user_id = $1)`, g.user).Scan(&n); err != nil || n != 0 || g.e.countGoals(g.user) != 0 {
		t.Fatalf("quedaron %d vínculos, %v; want 0", n, err)
	}
}
