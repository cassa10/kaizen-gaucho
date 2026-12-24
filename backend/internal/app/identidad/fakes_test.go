package identidad

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

var (
	now     = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	errBoom = errors.New("boom")
)

// fixture arma el servicio con fakes en memoria y los deja a la vista para sembrar y verificar.
type fixture struct {
	users  *fakeUsers
	tokens *fakeTokens
	hasher *fakeHasher
	issuer *fakeIssuer
	gen    *fakeGen
	ids    *fakeIDs
	svc    *Service
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		users:  &fakeUsers{byID: map[string]identidad.User{}},
		tokens: &fakeTokens{rows: map[string]identidad.RefreshToken{}},
		hasher: &fakeHasher{},
		issuer: &fakeIssuer{},
		gen:    &fakeGen{},
		ids:    &fakeIDs{},
	}
	svc, err := NewService(f.users, f.tokens, f.hasher, f.issuer, fakeTokenHasher{}, f.gen, f.ids, clock.Fake{T: now})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	f.svc = svc
	return f
}

func (f *fixture) seedUser(id, email, password string, role identidad.Role, status identidad.Status) {
	f.users.byID[id] = identidad.User{
		ID:           id,
		Email:        email,
		PasswordHash: "hash:" + password,
		DisplayName:  "Ana",
		Role:         role,
		Status:       status,
		Timezone:     "America/Argentina/Buenos_Aires",
	}
}

// seedToken guarda una fila de refresh con el token en claro raw (el hash del fake es "h:"+raw).
func (f *fixture) seedToken(raw, userID, familyID string, expiresAt time.Time, revokedAt *time.Time) {
	f.tokens.rows["tok-"+raw] = identidad.RefreshToken{
		ID:        "tok-" + raw,
		UserID:    userID,
		FamilyID:  familyID,
		TokenHash: "h:" + raw,
		ExpiresAt: expiresAt,
		RevokedAt: revokedAt,
	}
}

type fakeUsers struct {
	byID                                              map[string]identidad.User
	findByEmailErr, findByIDErr, existsErr, createErr error
	lastLoginErr, updateTZErr                         error
}

func (f *fakeUsers) FindByEmail(_ context.Context, email string) (identidad.User, error) {
	if f.findByEmailErr != nil {
		return identidad.User{}, f.findByEmailErr
	}
	for _, u := range f.byID {
		if u.Email == email {
			return u, nil
		}
	}
	return identidad.User{}, identidad.ErrNotFound
}

func (f *fakeUsers) FindByID(_ context.Context, id string) (identidad.User, error) {
	if f.findByIDErr != nil {
		return identidad.User{}, f.findByIDErr
	}
	u, ok := f.byID[id]
	if !ok {
		return identidad.User{}, identidad.ErrNotFound
	}
	return u, nil
}

func (f *fakeUsers) ExistsAdmin(context.Context) (bool, error) {
	if f.existsErr != nil {
		return false, f.existsErr
	}
	for _, u := range f.byID {
		if u.Role == identidad.RoleAdmin {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeUsers) Create(_ context.Context, u identidad.User) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.byID[u.ID] = u
	return nil
}

// UpdateLastLogin imita al adapter: el sello lo pone la base, así que el fake guarda un instante propio.
func (f *fakeUsers) UpdateLastLogin(_ context.Context, id string) error {
	if f.lastLoginErr != nil {
		return f.lastLoginErr
	}
	sealed := time.Now()
	u := f.byID[id]
	u.LastLoginAt = &sealed
	f.byID[id] = u
	return nil
}

func (f *fakeUsers) UpdateTimezone(_ context.Context, id, timezone string) (identidad.User, error) {
	if f.updateTZErr != nil {
		return identidad.User{}, f.updateTZErr
	}
	u, ok := f.byID[id]
	if !ok {
		return identidad.User{}, identidad.ErrNotFound
	}
	u.Timezone = timezone
	f.byID[id] = u
	return u, nil
}

type fakeTokens struct {
	rows                                     map[string]identidad.RefreshToken
	insertErr, findErr, rotateErr, revokeErr error
	activeErr                                error
	races                                    int // rotaciones en las que otro pedido gana antes
}

func (f *fakeTokens) Insert(_ context.Context, t identidad.RefreshToken) error {
	if f.insertErr != nil {
		return f.insertErr
	}
	f.rows[t.ID] = t
	return nil
}

func (f *fakeTokens) FindByHash(_ context.Context, hash string) (identidad.RefreshToken, error) {
	if f.findErr != nil {
		return identidad.RefreshToken{}, f.findErr
	}
	for _, t := range f.rows {
		if t.TokenHash == hash {
			return t, nil
		}
	}
	return identidad.RefreshToken{}, identidad.ErrNotFound
}

func (f *fakeTokens) FindActive(_ context.Context, userID, familyID string) (identidad.RefreshToken, error) {
	if f.activeErr != nil {
		return identidad.RefreshToken{}, f.activeErr
	}
	for _, t := range f.rows {
		if t.UserID == userID && t.FamilyID == familyID && !t.Revoked() {
			return t, nil
		}
	}
	return identidad.RefreshToken{}, identidad.ErrNotFound
}

// Rotate imita la transacción del adapter: si el viejo ya está revocado, no escribe nada.
func (f *fakeTokens) Rotate(ctx context.Context, userID, oldID string, next identidad.RefreshToken) error {
	if f.races > 0 {
		f.races--
		winner := f.rows[oldID]
		winner.ID = "win-" + strconv.Itoa(f.races)
		winner.TokenHash = "h:" + winner.ID
		pending := f.races
		f.races = 0
		err := f.Rotate(ctx, userID, oldID, winner)
		f.races = pending
		if err != nil {
			return err
		}
	}
	if f.rotateErr != nil {
		return f.rotateErr
	}
	old, ok := f.rows[oldID]
	if !ok || old.UserID != userID || old.Revoked() {
		return identidad.ErrAlreadyRotated
	}
	sealed := now
	old.RevokedAt = &sealed
	old.ReplacedByID = &next.ID
	f.rows[oldID] = old
	f.rows[next.ID] = next
	return nil
}

func (f *fakeTokens) RevokeFamily(_ context.Context, userID, familyID string) error {
	if f.revokeErr != nil {
		return f.revokeErr
	}
	sealed := now
	for id, t := range f.rows {
		if t.UserID == userID && t.FamilyID == familyID && !t.Revoked() {
			t.RevokedAt = &sealed
			f.rows[id] = t
		}
	}
	return nil
}

type fakeHasher struct {
	hashErr, verifyErr error
	verified           []string
}

func (f *fakeHasher) Hash(password string) (string, error) {
	if f.hashErr != nil {
		return "", f.hashErr
	}
	return "hash:" + password, nil
}

func (f *fakeHasher) Verify(password, encoded string) (bool, error) {
	f.verified = append(f.verified, encoded)
	if f.verifyErr != nil {
		return false, f.verifyErr
	}
	return encoded == "hash:"+password, nil
}

type fakeIssuer struct{ err error }

func (f *fakeIssuer) Issue(userID string, role identidad.Role, _ time.Time) (string, time.Duration, error) {
	if f.err != nil {
		return "", 0, f.err
	}
	return "jwt:" + userID + ":" + string(role), 15 * time.Minute, nil
}

func (f *fakeIssuer) Verify(string, time.Time) (outbound.AccessClaims, error) {
	return outbound.AccessClaims{}, errors.New("no usado por la app")
}

type fakeTokenHasher struct{}

func (fakeTokenHasher) Hash(token string) string { return "h:" + token }

type fakeGen struct {
	n   int
	err error
}

func (f *fakeGen) New() (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.n++
	return "raw-" + strconv.Itoa(f.n), nil
}

type fakeIDs struct {
	n   int
	err error
}

func (f *fakeIDs) New() (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.n++
	return "id-" + strconv.Itoa(f.n), nil
}
