package weeklyreview

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
)

var (
	// now son las 09:00 del martes 8 de diciembre en Buenos Aires.
	now     = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	errBoom = errors.New("boom")
)

const (
	userA = "user-1"
	userB = "user-2"
)

func weekdayPtr(d time.Weekday) *time.Weekday { return &d }

// savedCall es lo que el servicio le pide al repo para guardar una revisión.
type savedCall struct {
	userID string
	review weeklyreview.Review
}

// fakeRepo guarda todo en memoria y filtra por usuario como la base. fail inyecta un error por operación (nombre del método).
type fakeRepo struct {
	fail      map[string]error
	timezones map[string]string
	weekdays  map[string]*time.Weekday
	reviews   map[string][]weeklyreview.Review // por usuario
	saved     []savedCall
	goalIDs   int  // ids de meta que ya puso Upsert
	lose      bool // Upsert no guarda: la relectura no encuentra la semana
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{fail: map[string]error{}, timezones: map[string]string{}, weekdays: map[string]*time.Weekday{}, reviews: map[string][]weeklyreview.Review{}}
}

// fixture arma al usuario A en Buenos Aires, sin día de revisión configurado.
func fixture() *fakeRepo {
	f := newFakeRepo()
	f.timezones[userA] = "America/Argentina/Buenos_Aires"
	return f
}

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

func (f *fakeRepo) ReviewWeekday(_ context.Context, userID string) (*time.Weekday, error) {
	if err := f.fail["ReviewWeekday"]; err != nil {
		return nil, err
	}
	return f.weekdays[userID], nil
}

func (f *fakeRepo) ListReviews(_ context.Context, userID, current, next string, currentOnly bool) ([]weeklyreview.Review, error) {
	if err := f.fail["ListReviews"]; err != nil {
		return nil, err
	}
	if !currentOnly {
		return f.reviews[userID], nil
	}
	var out []weeklyreview.Review
	for _, r := range f.reviews[userID] {
		if r.WeekStart == current {
			out = append(out, r)
		}
	}
	return out, nil
}

// Upsert guarda la llamada y reemplaza la revisión del usuario en esa semana, como el upsert de la base.
func (f *fakeRepo) Upsert(_ context.Context, userID string, r weeklyreview.Review) error {
	if err := f.fail["Upsert"]; err != nil {
		return err
	}
	f.saved = append(f.saved, savedCall{userID: userID, review: r})
	if f.lose {
		return nil
	}
	r.Goals = slices.Clone(r.Goals) // como la base: pone id a las metas nuevas sin tocar lo recibido
	for i := range r.Goals {
		if r.Goals[i].ID == "" {
			f.goalIDs++
			r.Goals[i].ID = fmt.Sprintf("goal-%d", f.goalIDs)
		}
	}
	kept := f.reviews[userID][:0:0]
	for _, old := range f.reviews[userID] {
		if old.WeekStart != r.WeekStart {
			kept = append(kept, old)
		}
	}
	f.reviews[userID] = append(kept, r)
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
