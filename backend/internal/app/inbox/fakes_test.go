package inbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
)

var (
	now     = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	errBoom = errors.New("boom")
)

const (
	userA = "user-1"
	userB = "user-2"
)

// fakeRepo guarda todo en memoria y filtra por usuario como la base. fail inyecta un error por operación (nombre del método).
type fakeRepo struct {
	fail map[string]error

	seeded     int
	items      map[string]inbox.Item
	inserted   []inbox.Item
	processed  []inbox.Item
	nexts      []*inbox.NextAction
	projs      []*inbox.Project
	saved      []*reading.Reading
	contexts   map[string]inbox.Context
	ctxOwner   map[string]string
	ctxByUser  map[string][]inbox.Context
	segsByUser map[string][]inbox.Segment
	timezones  map[string]string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		fail:       map[string]error{},
		items:      map[string]inbox.Item{},
		contexts:   map[string]inbox.Context{},
		ctxOwner:   map[string]string{},
		ctxByUser:  map[string][]inbox.Context{},
		segsByUser: map[string][]inbox.Segment{},
		timezones:  map[string]string{},
	}
}

// fixture arma un usuario con segmentos, contextos e ítems, y un usuario ajeno con sus propios datos.
func fixture() *fakeRepo {
	f := newFakeRepo()
	f.timezones[userA] = "America/Argentina/Buenos_Aires"
	f.addItem(inbox.Item{ID: "item-1", UserID: userA, Title: "Llamar al banco", Status: inbox.StatusPending})
	f.addItem(inbox.Item{ID: "item-2", UserID: userA, Title: "Ya hecho", Status: inbox.StatusProcessed, Outcome: inbox.OutcomeDoneNow})
	f.addItem(inbox.Item{ID: "item-ajeno", UserID: userB, Title: "Del otro", Status: inbox.StatusPending})

	f.segsByUser[userA] = []inbox.Segment{
		{ID: "seg-personal", Name: "Personal", SortOrder: 2},
		{ID: "seg-trabajo", Name: "Trabajo", SortOrder: 1},
	}
	f.segsByUser[userB] = []inbox.Segment{{ID: "seg-ajeno", Name: "Trabajo", SortOrder: 1}}
	f.addContext(userA, inbox.Context{ID: "ctx-compu", Code: "computer", Name: "Compu", IsSystem: true})
	f.addContext(userB, inbox.Context{ID: "ctx-ajeno", Code: "computer", Name: "Compu", IsSystem: true})
	return f
}

func (f *fakeRepo) addItem(it inbox.Item) { f.items[it.ID] = it }

func (f *fakeRepo) addContext(user string, c inbox.Context) {
	f.contexts[c.ID] = c
	f.ctxOwner[c.ID] = user
	f.ctxByUser[user] = append(f.ctxByUser[user], c)
}

func (f *fakeRepo) err(op string) error { return f.fail[op] }

func (f *fakeRepo) EnsureDefaults(context.Context, string) error {
	if err := f.err("EnsureDefaults"); err != nil {
		return err
	}
	f.seeded++
	return nil
}

func (f *fakeRepo) CountPending(_ context.Context, userID string) (int, error) {
	if err := f.err("CountPending"); err != nil {
		return 0, err
	}
	n := 0
	for _, it := range f.items {
		if it.UserID == userID && it.Status == inbox.StatusPending {
			n++
		}
	}
	return n, nil
}

func (f *fakeRepo) ListPending(_ context.Context, userID string) ([]inbox.Item, error) {
	if err := f.err("ListPending"); err != nil {
		return nil, err
	}
	var out []inbox.Item
	for _, it := range f.items {
		if it.UserID == userID && it.Status == inbox.StatusPending {
			out = append(out, it)
		}
	}
	return out, nil
}

func (f *fakeRepo) FindItem(_ context.Context, userID, id string) (inbox.Item, error) {
	if err := f.err("FindItem"); err != nil {
		return inbox.Item{}, err
	}
	it, ok := f.items[id]
	if !ok || it.UserID != userID {
		return inbox.Item{}, inbox.ErrNotFound
	}
	return it, nil
}

func (f *fakeRepo) InsertItem(_ context.Context, it inbox.Item) error {
	if err := f.err("InsertItem"); err != nil {
		return err
	}
	f.inserted = append(f.inserted, it)
	f.addItem(it)
	return nil
}

// Process imita el UPDATE ... WHERE status = 'pending': si el ítem ya no está pendiente, devuelve ErrAlreadyProcessed.
func (f *fakeRepo) Process(_ context.Context, it inbox.Item, next *inbox.NextAction, proj *inbox.Project, saved *reading.Reading) error {
	if err := f.err("Process"); err != nil {
		return err
	}
	if cur := f.items[it.ID]; cur.Status != inbox.StatusPending {
		return inbox.ErrAlreadyProcessed
	}
	f.addItem(it)
	f.processed = append(f.processed, it)
	f.nexts = append(f.nexts, next)
	f.projs = append(f.projs, proj)
	f.saved = append(f.saved, saved)
	return nil
}

func (f *fakeRepo) ListContexts(_ context.Context, userID string) ([]inbox.Context, error) {
	if err := f.err("ListContexts"); err != nil {
		return nil, err
	}
	return f.ctxByUser[userID], nil
}

func (f *fakeRepo) FindContext(_ context.Context, userID, id string) (inbox.Context, error) {
	if err := f.err("FindContext"); err != nil {
		return inbox.Context{}, err
	}
	c, ok := f.contexts[id]
	if !ok || f.ctxOwner[id] != userID {
		return inbox.Context{}, inbox.ErrNotFound
	}
	return c, nil
}

func (f *fakeRepo) ListSegments(_ context.Context, userID string) ([]inbox.Segment, error) {
	if err := f.err("ListSegments"); err != nil {
		return nil, err
	}
	return f.segsByUser[userID], nil
}

func (f *fakeRepo) FindSegment(_ context.Context, userID, id string) (inbox.Segment, error) {
	if err := f.err("FindSegment"); err != nil {
		return inbox.Segment{}, err
	}
	for _, s := range f.segsByUser[userID] {
		if s.ID == id {
			return s, nil
		}
	}
	return inbox.Segment{}, inbox.ErrNotFound
}

// UserTimezone devuelve la zona horaria del usuario. Lo ajeno o inexistente es inbox.ErrNotFound.
func (f *fakeRepo) UserTimezone(_ context.Context, userID string) (string, error) {
	if err := f.err("UserTimezone"); err != nil {
		return "", err
	}
	tz, ok := f.timezones[userID]
	if !ok {
		return "", inbox.ErrNotFound
	}
	return tz, nil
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
