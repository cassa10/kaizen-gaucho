package dailyplan

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
)

var (
	// now son las 09:00 del 8 de diciembre en Buenos Aires.
	now     = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	errBoom = errors.New("boom")
)

const (
	rockContext = "ctx-rock"
	userA       = "user-1"
	userB       = "user-2"
)

func ptr(s string) *string { return &s }

// ba es Buenos Aires: UTC-3 sin horario de verano desde 2009, así que un offset fijo alcanza.
var ba = time.FixedZone("UTC-3", -3*60*60)

// dayStart es el inicio del día day (AAAA-MM-DD) en Buenos Aires, en UTC: el instante que guarda la app (ADR-0014).
func dayStart(day string) time.Time {
	t, err := time.ParseInLocation(time.DateOnly, day, ba)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}

func datePtr(day string) *time.Time {
	t := dayStart(day)
	return &t
}

// savedCall es lo que el servicio le pide al repo para guardar un plan.
type savedCall struct {
	userID     string
	plan       dailyplan.Plan
	actionDate time.Time
}

// fakeRepo guarda todo en memoria y filtra por usuario como la base. fail inyecta un error por operación (nombre del método).
type fakeRepo struct {
	fail           map[string]error
	timezones      map[string]string
	plans          map[string]dailyplan.Plan // clave: usuario y fecha
	actions        []inbox.NextAction
	saved          []savedCall
	maxSecondaries int   // el tope del usuario; por defecto 2, como antes del ajuste
	failReread     error // lo que falla PlanActions después de guardar
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{fail: map[string]error{}, timezones: map[string]string{}, plans: map[string]dailyplan.Plan{}, maxSecondaries: 2}
}

func (f *fakeRepo) MaxSecondaries(_ context.Context, _ string) (int, error) {
	if err := f.fail["MaxSecondaries"]; err != nil {
		return 0, err
	}
	return f.maxSecondaries, nil
}

// fixture arma al usuario A en Buenos Aires con una acción abierta vencida, una de hoy, una hecha, un recordatorio y una delegada; y una acción abierta del usuario B.
func fixture() *fakeRepo {
	f := newFakeRepo()
	f.timezones[userA] = "America/Argentina/Buenos_Aires"
	f.actions = []inbox.NextAction{
		{ID: "act-vencida", UserID: userA, Title: "Vencida", ActionDate: datePtr("2026-12-05")},
		{ID: "act-hoy", UserID: userA, Title: "De hoy", ActionDate: datePtr("2026-12-08")},
		{ID: "act-libre", UserID: userA, Title: "Libre"},
		{ID: "act-hecha", UserID: userA, Title: "Hecha", Done: true, ActionDate: datePtr("2026-12-05")},
		{ID: "act-recordatorio", UserID: userA, Title: "Recordatorio", IsReminder: true},
		{ID: "act-delegada", UserID: userA, Title: "Delegada", Delegation: &inbox.Delegation{To: "Ana", FollowUp: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)}},
		{ID: "act-ajena", UserID: userB, Title: "Del otro"},
	}
	return f
}

func planKey(userID, date string) string {
	return userID + "/" + date
}

func (f *fakeRepo) putPlan(userID string, p dailyplan.Plan) { f.plans[planKey(userID, p.Date)] = p }

func (f *fakeRepo) UserTimezone(_ context.Context, userID string) (string, error) {
	if err := f.fail["UserTimezone"]; err != nil {
		return "", err
	}
	tz, ok := f.timezones[userID]
	if !ok {
		return "", kanban.ErrNotFound
	}
	return tz, nil
}

// GetPlan devuelve el plan guardado del usuario o, si no hay, el plan vacío de esa fecha.
func (f *fakeRepo) GetPlan(_ context.Context, userID, date string) (dailyplan.Plan, error) {
	if err := f.fail["GetPlan"]; err != nil {
		return dailyplan.Plan{}, err
	}
	if p, ok := f.plans[planKey(userID, date)]; ok {
		return p, nil
	}
	return dailyplan.Plan{Date: date}, nil
}

// PlanActions devuelve solo las acciones del usuario entre los ids pedidos: lo ajeno o inexistente no aparece (RN-19).
func (f *fakeRepo) PlanActions(_ context.Context, userID string, ids []string) (map[string]inbox.NextAction, error) {
	if err := f.fail["PlanActions"]; err != nil {
		return nil, err
	}
	if f.failReread != nil && len(f.saved) > 0 {
		return nil, f.failReread
	}
	out := map[string]inbox.NextAction{}
	for _, a := range f.actions {
		if a.UserID == userID && slices.Contains(ids, a.ID) {
			out[a.ID] = a
		}
	}
	return out, nil
}

// SavePlan guarda la llamada y reemplaza el plan del usuario en esa fecha, como el upsert de la base.
func (f *fakeRepo) SavePlan(_ context.Context, userID string, p dailyplan.Plan, actionDate time.Time) error {
	if err := f.fail["SavePlan"]; err != nil {
		return err
	}
	f.saved = append(f.saved, savedCall{userID: userID, plan: p, actionDate: actionDate})
	// Como la base: las acciones nuevas toman la fecha (RN-53) y la Roca nueva pasa al contexto rock (RN-52).
	previous := f.plans[planKey(userID, p.Date)]
	added := p.AddedIDs(previous)
	newRock := p.RockID != nil && (previous.RockID == nil || *previous.RockID != *p.RockID)
	for i := range f.actions {
		a := &f.actions[i]
		if slices.Contains(added, a.ID) {
			a.ActionDate = &actionDate
		}
		if newRock && a.ID == *p.RockID {
			a.ContextID = rockContext
		}
	}
	f.putPlan(userID, p)
	return nil
}

// fakeIDs genera ids predecibles: new-1, new-2...
type fakeIDs struct {
	n   int
	err error
}

func (f *fakeIDs) New() (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.n++
	return fmt.Sprintf("new-%d", f.n), nil
}

func newService(f *fakeRepo) (*Service, *fakeIDs) {
	ids := &fakeIDs{}
	return NewService(f, ids, clock.Fake{T: now}), ids
}
