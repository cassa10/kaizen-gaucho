//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/jackc/pgx/v5/pgconn"
)

func intPtr(n int) *int { return &n }

func goalIDs(goals []goal.Goal) []string {
	ids := make([]string, len(goals))
	for i, g := range goals {
		ids[i] = g.ID
	}
	return ids
}

func TestGoalsCreateListUpdate(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	user := e.newUser(identidad.RoleMember).ID
	areas, repo := NewAreaRepository(e.pool), NewGoalRepository(e.pool)
	salud, err := areas.Save(ctx, user, area.Area{Name: "Salud", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	trabajo, err := areas.Save(ctx, user, area.Area{Name: "Trabajo", Color: "red"})
	if err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, user); err != nil || list == nil || len(list) != 0 {
		t.Fatal("sin objetivos: se espera una lista vacía, no nil", list, err)
	}
	quarter, err := repo.Save(ctx, user, goal.Goal{Title: "Correr 10k", AreaID: salud.ID, Horizon: goal.Quarter, Quarter: intPtr(2), Year: intPtr(2026)})
	if err != nil || quarter.ID == "" {
		t.Fatal(quarter, err)
	}
	medium, err := repo.Save(ctx, user, goal.Goal{Title: "Bajar de peso", AreaID: salud.ID, Horizon: goal.MediumTerm})
	if err != nil {
		t.Fatal(err)
	}
	long, err := repo.Save(ctx, user, goal.Goal{Title: "Ascender", AreaID: trabajo.ID, Horizon: goal.LongTerm})
	if err != nil {
		t.Fatal(err)
	}
	list, err := repo.List(ctx, user)
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	// Mismas prioridades: por id del área (orden de creación) y, dentro del área, por id del objetivo.
	first, second := quarter, medium
	if first.ID > second.ID {
		first, second = second, first
	}
	want := []string{first.ID, second.ID, long.ID}
	if trabajo.ID < salud.ID {
		want = []string{long.ID, first.ID, second.ID}
	}
	if got := goalIDs(list); !slices.Equal(got, want) {
		t.Fatal(got, want)
	}
	byID := map[string]goal.Goal{}
	for _, g := range list {
		byID[g.ID] = g
	}
	if g := byID[quarter.ID]; g.Title != "Correr 10k" || g.AreaID != salud.ID || g.Horizon != goal.Quarter || *g.Quarter != 2 || *g.Year != 2026 {
		t.Fatal(g)
	}
	if g := byID[medium.ID]; g.Quarter != nil || g.Year != nil || g.Horizon != goal.MediumTerm {
		t.Fatal(g)
	}

	// Reemplazar cambia todo: de trimestral a largo plazo borra trimestre y año, y se puede mover de área.
	quarter.Title, quarter.AreaID, quarter.Horizon, quarter.Quarter, quarter.Year = "Maratón", trabajo.ID, goal.LongTerm, nil, nil
	if _, err = repo.Save(ctx, user, quarter); err != nil {
		t.Fatal(err)
	}
	// Y de largo plazo a trimestral los fija.
	long.Horizon, long.Quarter, long.Year = goal.Quarter, intPtr(4), intPtr(2027)
	if _, err = repo.Save(ctx, user, long); err != nil {
		t.Fatal(err)
	}
	list, err = repo.List(ctx, user)
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	byID = map[string]goal.Goal{}
	for _, g := range list {
		byID[g.ID] = g
	}
	if g := byID[quarter.ID]; g.Title != "Maratón" || g.AreaID != trabajo.ID || g.Horizon != goal.LongTerm || g.Quarter != nil || g.Year != nil {
		t.Fatal(g)
	}
	if g := byID[long.ID]; g.Horizon != goal.Quarter || *g.Quarter != 4 || *g.Year != 2027 {
		t.Fatal(g)
	}
}

func TestGoalsOrder(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	user := e.newUser(identidad.RoleMember).ID
	areas, repo := NewAreaRepository(e.pool), NewGoalRepository(e.pool)
	// Los nombres no siguen el orden esperado: el orden sale de la prioridad y de la creación del área, no del nombre.
	ids := map[string]string{}
	for _, a := range []area.Area{
		{Name: "zeta", Color: "red"},
		{Name: "Alfa", Color: "red", Priority: true},
		{Name: "Beta", Color: "red"},
		{Name: "Omega", Color: "red", Priority: true},
	} {
		saved, err := areas.Save(ctx, user, a)
		if err != nil {
			t.Fatal(err)
		}
		ids[a.Name] = saved.ID
	}
	// Se crean al revés del orden esperado, dos por área, para que el orden no sea el de creación de los objetivos.
	goals := map[string][]string{} // nombre del área -> ids de sus dos objetivos
	for _, name := range []string{"Beta", "zeta", "Omega", "Alfa"} {
		for range 2 {
			g, err := repo.Save(ctx, user, goal.Goal{Title: "x", AreaID: ids[name], Horizon: goal.LongTerm})
			if err != nil {
				t.Fatal(err)
			}
			goals[name] = append(goals[name], g.ID)
		}
		slices.Sort(goals[name])
	}
	// Prioritarias primero; en cada grupo, por id del área (uuidv7: orden de creación), y dentro del área, por id del objetivo.
	var want []string
	for _, group := range [][]string{{"Alfa", "Omega"}, {"zeta", "Beta"}} {
		slices.SortFunc(group, func(a, b string) int { return strings.Compare(ids[a], ids[b]) })
		for _, name := range group {
			want = append(want, goals[name]...)
		}
	}
	got, err := repo.List(ctx, user)
	if err != nil || !slices.Equal(goalIDs(got), want) {
		t.Fatal(goalIDs(got), want, err)
	}
}

func TestGoalsIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	owner := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	areas, repo := NewAreaRepository(e.pool), NewGoalRepository(e.pool)
	ownerArea, err := areas.Save(ctx, owner, area.Area{Name: "Salud", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	otherArea, err := areas.Save(ctx, other, area.Area{Name: "Salud", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := repo.Save(ctx, owner, goal.Goal{Title: "Correr", AreaID: ownerArea.ID, Horizon: goal.LongTerm})
	if err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, other); err != nil || len(list) != 0 {
		t.Fatal("otra cuenta no ve objetivos ajenos", list, err)
	}
	// Reemplazar un objetivo ajeno es 404 aunque el área enviada sea propia, y no lo modifica.
	if _, err = repo.Save(ctx, other, goal.Goal{ID: g.ID, Title: "Hackeado", AreaID: otherArea.ID, Horizon: goal.LongTerm}); !errors.Is(err, goal.ErrNotFound) {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, owner); err != nil || len(list) != 1 || list[0].Title != "Correr" || list[0].AreaID != ownerArea.ID {
		t.Fatal(list, err)
	}
	// Un objetivo inexistente también es 404.
	if _, err = repo.Save(ctx, owner, goal.Goal{ID: e.newID(), Title: "x", AreaID: ownerArea.ID, Horizon: goal.LongTerm}); !errors.Is(err, goal.ErrNotFound) {
		t.Fatal(err)
	}
	// Un área ajena o inexistente es ErrArea al crear y al reemplazar, y no deja nada guardado.
	for _, areaID := range []string{ownerArea.ID, e.newID()} {
		if _, err = repo.Save(ctx, other, goal.Goal{Title: "Colado", AreaID: areaID, Horizon: goal.LongTerm}); !errors.Is(err, goal.ErrArea) {
			t.Fatal(areaID, err)
		}
	}
	if _, err = repo.Save(ctx, owner, goal.Goal{ID: g.ID, Title: "Correr", AreaID: otherArea.ID, Horizon: goal.LongTerm}); !errors.Is(err, goal.ErrArea) {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, other); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if list, err := repo.List(ctx, owner); err != nil || len(list) != 1 || list[0].AreaID != ownerArea.ID {
		t.Fatal(list, err)
	}
}

func TestGoalsDeletedWithArea(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	user := e.newUser(identidad.RoleMember).ID
	areas, repo := NewAreaRepository(e.pool), NewGoalRepository(e.pool)
	doomed, err := areas.Save(ctx, user, area.Area{Name: "Salud", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	kept, err := areas.Save(ctx, user, area.Area{Name: "Trabajo", Color: "red"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = areas.Rate(ctx, user, doomed.ID, 7); err != nil {
		t.Fatal(err)
	}
	for _, areaID := range []string{doomed.ID, doomed.ID, kept.ID} {
		if _, err = repo.Save(ctx, user, goal.Goal{Title: "x", AreaID: areaID, Horizon: goal.LongTerm}); err != nil {
			t.Fatal(err)
		}
	}
	if err = areas.Delete(ctx, user, doomed.ID); err != nil {
		t.Fatal(err)
	}
	list, err := repo.List(ctx, user)
	if err != nil || len(list) != 1 || list[0].AreaID != kept.ID {
		t.Fatal("eliminar el área tiene que eliminar sus objetivos y dejar los demás", list, err)
	}
	var orphans int
	if err = e.pool.QueryRow(ctx, `SELECT count(*) FROM goals WHERE user_id=$1 AND area_id=$2`, user, doomed.ID).Scan(&orphans); err != nil || orphans != 0 {
		t.Fatal(orphans, err)
	}
}

// La base rechaza lo que el dominio ya filtra: nadie escribe objetivos inválidos por otro camino.
func TestGoalsConstraints(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	areas := NewAreaRepository(e.pool)
	own, err := areas.Save(ctx, user, area.Area{Name: "Salud", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := areas.Save(ctx, other, area.Area{Name: "Salud", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO goals (user_id,area_id,title,horizon,quarter,year) VALUES ($1,$2,$3,$4,$5,$6)`
	for _, tc := range []struct {
		name    string
		area    string
		title   string
		horizon string
		quarter any
		year    any
		code    string
	}{
		{"trimestral válido", own.ID, "x", "quarter", 1, 2026, ""},
		{"largo plazo válido", own.ID, "x", "long_term", nil, nil, ""},
		{"título de 200 válido", own.ID, strings.Repeat("a", 200), "long_term", nil, nil, ""},
		{"título vacío", own.ID, "", "long_term", nil, nil, "23514"},
		{"título en blanco", own.ID, "  ", "long_term", nil, nil, "23514"},
		{"título de 201", own.ID, strings.Repeat("a", 201), "long_term", nil, nil, "23514"},
		{"horizonte desconocido", own.ID, "x", "yearly", nil, nil, "23514"},
		{"trimestral sin trimestre ni año", own.ID, "x", "quarter", nil, nil, "23514"},
		{"trimestral sin año", own.ID, "x", "quarter", 1, nil, "23514"},
		{"trimestral sin trimestre", own.ID, "x", "quarter", nil, 2026, "23514"},
		{"trimestre 0", own.ID, "x", "quarter", 0, 2026, "23514"},
		{"trimestre 5", own.ID, "x", "quarter", 5, 2026, "23514"},
		{"año 1999", own.ID, "x", "quarter", 1, 1999, "23514"},
		{"año 2101", own.ID, "x", "quarter", 1, 2101, "23514"},
		{"mediano plazo con trimestre y año", own.ID, "x", "medium_term", 1, 2026, "23514"},
		{"largo plazo solo con trimestre", own.ID, "x", "long_term", 1, nil, "23514"},
		{"largo plazo solo con año", own.ID, "x", "long_term", nil, 2026, "23514"},
		{"área de otra cuenta", foreign.ID, "x", "long_term", nil, nil, "23503"},
		{"área inexistente", e.newID(), "x", "long_term", nil, nil, "23503"},
	} {
		_, err := e.pool.Exec(ctx, insert, user, tc.area, tc.title, tc.horizon, tc.quarter, tc.year)
		var pgErr *pgconn.PgError
		switch {
		case tc.code == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.code != "" && (!errors.As(err, &pgErr) || pgErr.Code != tc.code):
			t.Errorf("%s: código = %v, want %s", tc.name, err, tc.code)
		}
	}
	// Solo la FK del área se traduce a ErrArea: un CHECK que se escapa del dominio llega como error de la base.
	_, err = NewGoalRepository(e.pool).Save(ctx, user, goal.Goal{Title: "", AreaID: own.ID, Horizon: goal.LongTerm})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" || errors.Is(err, goal.ErrArea) {
		t.Fatal(err)
	}
}

func TestGoalsDelete(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	owner := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	areas, repo := NewAreaRepository(e.pool), NewGoalRepository(e.pool)
	salud, err := areas.Save(ctx, owner, area.Area{Name: "Salud", Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	keep, err := repo.Save(ctx, owner, goal.Goal{Title: "Correr", AreaID: salud.ID, Horizon: goal.LongTerm})
	if err != nil {
		t.Fatal(err)
	}
	gone, err := repo.Save(ctx, owner, goal.Goal{Title: "Nadar", AreaID: salud.ID, Horizon: goal.LongTerm})
	if err != nil {
		t.Fatal(err)
	}
	// Otra cuenta no puede borrarlo: ErrNotFound y el objetivo sigue.
	if err = repo.Delete(ctx, other, gone.ID); !errors.Is(err, goal.ErrNotFound) {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, owner); err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	// El dueño lo borra y los demás quedan; el área también.
	if err = repo.Delete(ctx, owner, gone.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, owner); err != nil || len(list) != 1 || list[0].ID != keep.ID {
		t.Fatal(list, err)
	}
	if list, err := areas.List(ctx, owner); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	// Borrarlo de nuevo, o uno inexistente, es ErrNotFound.
	for _, id := range []string{gone.ID, e.newID()} {
		if err = repo.Delete(ctx, owner, id); !errors.Is(err, goal.ErrNotFound) {
			t.Fatal(id, err)
		}
	}
}
