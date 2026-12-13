package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

var testNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

const validJSON = "application/json"

// fakeIdentity graba lo que recibe y devuelve el error configurado. Si users no es nil, Me responde la cuenta del user_id pedido.
type fakeIdentity struct {
	loginErr, refreshErr, logoutErr, meErr, tzErr error
	session                                       inbound.Session
	user                                          identidad.User
	users                                         map[string]identidad.User
	logins                                        int
	gotEmail                                      string
	gotRefresh, gotLogout, gotUser, gotTZ         string
}

func (f *fakeIdentity) Login(_ context.Context, email, _, _ string) (inbound.Session, error) {
	f.logins++
	f.gotEmail = email
	if f.loginErr != nil {
		return inbound.Session{}, f.loginErr
	}
	return f.session, nil
}

func (f *fakeIdentity) Refresh(_ context.Context, raw, _ string) (inbound.Session, error) {
	f.gotRefresh = raw
	if f.refreshErr != nil {
		return inbound.Session{}, f.refreshErr
	}
	return f.session, nil
}

func (f *fakeIdentity) Logout(_ context.Context, raw string) error {
	f.gotLogout = raw
	return f.logoutErr
}

func (f *fakeIdentity) Me(_ context.Context, userID string) (identidad.User, error) {
	f.gotUser = userID
	if f.meErr != nil {
		return identidad.User{}, f.meErr
	}
	if f.users != nil {
		u, ok := f.users[userID]
		if !ok {
			return identidad.User{}, identidad.ErrNotFound
		}
		return u, nil
	}
	return f.user, nil
}

func (f *fakeIdentity) UpdateTimezone(_ context.Context, userID, timezone string) (identidad.User, error) {
	f.gotUser, f.gotTZ = userID, timezone
	if f.tzErr != nil {
		return identidad.User{}, f.tzErr
	}
	return f.user, nil
}

// fakeVerifier acepta "bueno" (user-1, admin) y "otro" (user-2, member): dos cuentas para probar que /me no mezcla usuarios.
type fakeVerifier struct{}

func (fakeVerifier) Issue(string, identidad.Role, time.Time) (string, time.Duration, error) {
	return "", 0, errors.New("no usado en HTTP")
}

func (fakeVerifier) Verify(token string, _ time.Time) (outbound.AccessClaims, error) {
	switch token {
	case "bueno":
		return outbound.AccessClaims{UserID: "user-1", Role: identidad.RoleAdmin}, nil
	case "otro":
		return outbound.AccessClaims{UserID: "user-2", Role: identidad.RoleMember}, nil
	}
	return outbound.AccessClaims{}, errors.New("firma inválida")
}

// gateIdentity bloquea cada Login hasta que el test suelta gate: así los pedidos quedan en vuelo a la vez.
type gateIdentity struct {
	*fakeIdentity
	entered chan struct{}
	gate    chan struct{}
}

func (g *gateIdentity) Login(context.Context, string, string, string) (inbound.Session, error) {
	g.entered <- struct{}{}
	<-g.gate
	return inbound.Session{}, identidad.ErrInvalidCredentials
}

func testSession() inbound.Session {
	return inbound.Session{
		AccessToken:     "tok",
		ExpiresIn:       15 * time.Minute,
		RefreshToken:    "raw-1",
		FamilyExpiresAt: testNow.Add(30 * 24 * time.Hour),
	}
}

func testAuthDeps(id inbound.Identity) AuthDeps {
	return AuthDeps{Identity: id, Tokens: fakeVerifier{}, Clock: clock.Fake{T: testNow}}
}

func testRouter(id inbound.Identity) http.Handler {
	return NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(id), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
}

// do envía una petición con IP fija (el límite de login se cuenta por RemoteAddr).
func do(h http.Handler, method, path, ctype, body string, cookie *http.Cookie, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "192.0.2.10:5555"
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body no es problem+json: %v (%s)", err, rec.Body.String())
	}
	return p.Code
}

func refreshCookieFrom(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == refreshCookie {
			return c
		}
	}
	t.Fatalf("no hay cookie %s en la respuesta: %v", refreshCookie, rec.Header().Values("Set-Cookie"))
	return nil
}

// requireTestSession verifica que el 200 trae el access token y la cookie de refresh de testSession().
func requireTestSession(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var body accessTokenBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v (%s)", err, rec.Body.String())
	}
	if body != (accessTokenBody{AccessToken: "tok", TokenType: "Bearer", ExpiresIn: 900}) {
		t.Fatalf("body = %+v", body)
	}
	if c := refreshCookieFrom(t, rec); c.Value != "raw-1" {
		t.Fatalf("cookie de refresh = %q, want raw-1", c.Value)
	}
}

const loginBody = `{"email":"Dueno@Kaizen.Test","password":"contraseña-de-prueba"}`

func TestLoginSuccess(t *testing.T) {
	t.Parallel()
	id := &fakeIdentity{session: testSession()}
	rec := do(testRouter(id), http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != validJSON {
		t.Fatalf("Content-Type = %q", ct)
	}
	var body accessTokenBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body != (accessTokenBody{AccessToken: "tok", TokenType: "Bearer", ExpiresIn: 900}) {
		t.Fatalf("body = %+v", body)
	}
	if id.gotEmail != "dueno@kaizen.test" {
		t.Fatalf("email al caso de uso = %q, want normalizado", id.gotEmail)
	}

	c := refreshCookieFrom(t, rec)
	if c.Value != "raw-1" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/v1/auth" {
		t.Fatalf("cookie = %+v, want HttpOnly Secure SameSite=Strict Path=/api/v1/auth (ADR-0004 §10)", c)
	}
	if !c.Expires.Equal(testSession().FamilyExpiresAt.Truncate(time.Second)) {
		t.Fatalf("Expires = %s, want vencimiento de la familia", c.Expires)
	}
}

func TestLoginRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		ctype      string
		body       string
		identity   *fakeIdentity
		wantStatus int
		wantCode   string
	}{
		{name: "content-type no JSON", ctype: "text/plain", body: loginBody, identity: &fakeIdentity{}, wantStatus: 400, wantCode: "invalid-content-type"},
		{name: "JSON mal formado", ctype: validJSON, body: `{"email":`, identity: &fakeIdentity{}, wantStatus: 400, wantCode: "bad-request"},
		{
			name:       "body mayor a 1 MiB",
			ctype:      validJSON,
			body:       `{"email":"` + strings.Repeat("a", 1<<20) + `"}`,
			identity:   &fakeIdentity{},
			wantStatus: 413,
			wantCode:   "payload-too-large",
		},
		{name: "campo desconocido", ctype: validJSON, body: `{"email":"a@b.com","password":"x","extra":1}`, identity: &fakeIdentity{}, wantStatus: 400, wantCode: "bad-request"},
		{name: "email y password vacíos son 422", ctype: validJSON, body: `{}`, identity: &fakeIdentity{}, wantStatus: 422, wantCode: "validation-error"},
		{
			name:       "password de más de 1024 caracteres es 422",
			ctype:      validJSON,
			body:       `{"email":"a@b.test","password":"` + strings.Repeat("p", 1025) + `"}`,
			identity:   &fakeIdentity{},
			wantStatus: 422,
			wantCode:   "validation-error",
		},
		{
			name:       "credenciales incorrectas",
			ctype:      validJSON,
			body:       loginBody,
			identity:   &fakeIdentity{loginErr: identidad.ErrInvalidCredentials},
			wantStatus: 401,
			wantCode:   "invalid-credentials",
		},
		{
			name:       "error inesperado es 500 sin detalle",
			ctype:      validJSON,
			body:       loginBody,
			identity:   &fakeIdentity{loginErr: errors.New("postgres://secreto@db")},
			wantStatus: 500,
			wantCode:   "internal-error",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := do(testRouter(tt.identity), http.MethodPost, "/api/v1/auth/login", tt.ctype, tt.body, nil, nil)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if got := problemCode(t, rec); got != tt.wantCode {
				t.Fatalf("code = %q, want %q", got, tt.wantCode)
			}
			if strings.Contains(rec.Body.String(), "secreto") {
				t.Fatal("el error interno se filtró al cliente")
			}
		})
	}
}

func TestLoginValidationListsFields(t *testing.T) {
	t.Parallel()
	rec := do(testRouter(&fakeIdentity{}), http.MethodPost, "/api/v1/auth/login", validJSON, `{"email":"nope"}`, nil, nil)
	var body struct {
		Errors []fieldError `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if len(body.Errors) != 2 || body.Errors[0].Field != "email" || body.Errors[1].Field != "password" {
		t.Fatalf("errors = %+v, want email y password", body.Errors)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q", ct)
	}
}

// Tras 5 fallos, la clave queda bloqueada: 429 con Retry-After y el caso de uso no se llama.
func TestLoginRateLimit(t *testing.T) {
	t.Parallel()
	id := &fakeIdentity{loginErr: identidad.ErrInvalidCredentials}
	h := testRouter(id)
	for i := range loginMaxFailures {
		if rec := do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil); rec.Code != 401 {
			t.Fatalf("intento %d: status = %d, want 401", i+1, rec.Code)
		}
	}
	rec := do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil)
	if rec.Code != 429 {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if ra := rec.Header().Get("Retry-After"); ra != "900" {
		t.Fatalf("Retry-After = %q, want 900 (15 minutos)", ra)
	}
	if got := problemCode(t, rec); got != "rate-limited" {
		t.Fatalf("code = %q", got)
	}
	if id.logins != loginMaxFailures {
		t.Fatalf("logins = %d: el bloqueado no debe llegar al caso de uso", id.logins)
	}
}

// Un login exitoso no cuenta como intento: solo los fallos suman.
func TestLoginSuccessDoesNotCount(t *testing.T) {
	t.Parallel()
	id := &fakeIdentity{loginErr: identidad.ErrInvalidCredentials, session: testSession()}
	h := testRouter(id)
	attempt := func() *httptest.ResponseRecorder {
		return do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil)
	}
	for range 4 {
		if attempt().Code != 401 {
			t.Fatal("se esperaba 401")
		}
	}
	id.loginErr = nil
	rec := attempt()
	if rec.Code != 200 {
		t.Fatalf("el login correcto debía responder 200, got %d", rec.Code)
	}
	requireTestSession(t, rec)
	id.loginErr = identidad.ErrInvalidCredentials
	if attempt().Code != 401 {
		t.Fatal("el quinto fallo debía responder 401, no 429: el éxito no debe contar")
	}
	if attempt().Code != 429 {
		t.Fatal("tras cinco fallos debía responder 429")
	}
}

func TestRefresh(t *testing.T) {
	t.Parallel()
	cookie := &http.Cookie{Name: refreshCookie, Value: "old-raw"}
	tests := []struct {
		name       string
		ctype      string
		identity   *fakeIdentity
		wantStatus int
		wantCode   string
	}{
		{name: "rota el token", ctype: validJSON, identity: &fakeIdentity{session: testSession()}, wantStatus: 200},
		{
			name:       "token inválido borra la cookie",
			ctype:      validJSON,
			identity:   &fakeIdentity{refreshErr: identidad.ErrInvalidRefresh},
			wantStatus: 401,
			wantCode:   "invalid-refresh",
		},
		{name: "sin content-type JSON es 400", ctype: "", identity: &fakeIdentity{}, wantStatus: 400, wantCode: "invalid-content-type"},
		{
			name:       "error inesperado es 500",
			ctype:      validJSON,
			identity:   &fakeIdentity{refreshErr: errors.New("boom")},
			wantStatus: 500,
			wantCode:   "internal-error",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := do(testRouter(tt.identity), http.MethodPost, "/api/v1/auth/refresh", tt.ctype, "", cookie, nil)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantStatus == 200 {
				if tt.identity.gotRefresh != "old-raw" {
					t.Fatalf("refresh recibido = %q", tt.identity.gotRefresh)
				}
				if c := refreshCookieFrom(t, rec); c.Value != "raw-1" {
					t.Fatalf("cookie nueva = %q", c.Value)
				}
				return
			}
			if tt.wantCode != "" {
				if got := problemCode(t, rec); got != tt.wantCode {
					t.Fatalf("code = %q, want %q", got, tt.wantCode)
				}
			}
			if tt.wantStatus == 401 && !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
				t.Fatalf("Set-Cookie = %q, want cookie borrada con Max-Age=0", rec.Header().Get("Set-Cookie"))
			}
		})
	}
}

func TestRefreshWithoutCookieIsInvalid(t *testing.T) {
	t.Parallel()
	id := &fakeIdentity{refreshErr: identidad.ErrInvalidRefresh}
	rec := do(testRouter(id), http.MethodPost, "/api/v1/auth/refresh", validJSON, "", nil, nil)
	if rec.Code != 401 || problemCode(t, rec) != "invalid-refresh" {
		t.Fatalf("status = %d, want 401 invalid-refresh", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("Set-Cookie = %q, want cookie borrada con Max-Age=0", rec.Header().Get("Set-Cookie"))
	}
}

func TestLogout(t *testing.T) {
	t.Parallel()
	cookie := &http.Cookie{Name: refreshCookie, Value: "raw-x"}
	tests := []struct {
		name       string
		ctype      string
		cookie     *http.Cookie
		identity   *fakeIdentity
		wantStatus int
		wantCode   string
		wantCalled string
	}{
		{name: "revoca y borra la cookie", ctype: validJSON, cookie: cookie, identity: &fakeIdentity{}, wantStatus: 204, wantCalled: "raw-x"},
		{name: "sin cookie responde 204 sin llamar al caso de uso", ctype: validJSON, identity: &fakeIdentity{}, wantStatus: 204},
		{name: "sin content-type JSON es 400", ctype: "", cookie: cookie, identity: &fakeIdentity{}, wantStatus: 400, wantCode: "invalid-content-type"},
		{name: "error interno es 500", ctype: validJSON, cookie: cookie, identity: &fakeIdentity{logoutErr: errors.New("boom")}, wantStatus: 500, wantCode: "internal-error", wantCalled: "raw-x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := do(testRouter(tt.identity), http.MethodPost, "/api/v1/auth/logout", tt.ctype, "", tt.cookie, nil)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantCode != "" {
				if got := problemCode(t, rec); got != tt.wantCode {
					t.Fatalf("code = %q, want %q", got, tt.wantCode)
				}
			}
			if tt.identity.gotLogout != tt.wantCalled {
				t.Fatalf("logout recibido = %q, want %q", tt.identity.gotLogout, tt.wantCalled)
			}
			if tt.wantStatus == 204 && !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
				t.Fatalf("Set-Cookie = %q, want cookie borrada", rec.Header().Get("Set-Cookie"))
			}
		})
	}
}

func TestMe(t *testing.T) {
	t.Parallel()
	user := identidad.User{ID: "user-1", Email: "dueno@kaizen.test", DisplayName: "Ana", Role: identidad.RoleAdmin, Timezone: "America/Argentina/Buenos_Aires", PasswordHash: "no-se-devuelve"}
	tests := []struct {
		name       string
		header     string
		identity   *fakeIdentity
		wantStatus int
		wantCode   string
	}{
		{name: "bearer válido", header: "Bearer bueno", identity: &fakeIdentity{user: user}, wantStatus: 200},
		{name: "esquema sin distinguir mayúsculas", header: "bearer bueno", identity: &fakeIdentity{user: user}, wantStatus: 200},
		{name: "sin header", identity: &fakeIdentity{}, wantStatus: 401, wantCode: "unauthorized"},
		{name: "esquema que no es Bearer", header: "Basic bueno", identity: &fakeIdentity{}, wantStatus: 401, wantCode: "unauthorized"},
		{name: "bearer sin token", header: "Bearer ", identity: &fakeIdentity{}, wantStatus: 401, wantCode: "unauthorized"},
		{name: "token inválido", header: "Bearer malo", identity: &fakeIdentity{}, wantStatus: 401, wantCode: "unauthorized"},
		{name: "cuenta borrada invalida el token", header: "Bearer bueno", identity: &fakeIdentity{meErr: identidad.ErrNotFound}, wantStatus: 401, wantCode: "unauthorized"},
		{name: "error interno es 500", header: "Bearer bueno", identity: &fakeIdentity{meErr: errors.New("boom")}, wantStatus: 500, wantCode: "internal-error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			hdr := map[string]string{}
			if tt.header != "" {
				hdr["Authorization"] = tt.header
			}
			rec := do(testRouter(tt.identity), http.MethodGet, "/api/v1/me", "", "", nil, hdr)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantCode != "" {
				if got := problemCode(t, rec); got != tt.wantCode {
					t.Fatalf("code = %q, want %q", got, tt.wantCode)
				}
			}
			if tt.wantStatus == 401 && rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("WWW-Authenticate = %q, want Bearer", rec.Header().Get("WWW-Authenticate"))
			}
			if tt.wantStatus == 200 {
				if tt.identity.gotUser != "user-1" {
					t.Fatalf("user_id al caso de uso = %q, want el del token", tt.identity.gotUser)
				}
				if strings.Contains(rec.Body.String(), "no-se-devuelve") {
					t.Fatal("el hash de contraseña se devolvió")
				}
			}
		})
	}
}

// requireAuth deja el user_id en el contexto para el siguiente handler: ningún caso de uso lee el role.
func TestRequireAuthSetsUserID(t *testing.T) {
	t.Parallel()
	var gotID string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = userIDFrom(r.Context())
	})
	h := requireAuth(fakeVerifier{}, clock.Fake{T: testNow}, next)
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer bueno")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if gotID != "user-1" {
		t.Fatalf("user_id en el contexto = %q, want user-1", gotID)
	}
}

// Con 50 logins en paralelo sobre la misma cuenta, solo 5 llegan al caso de uso: el resto recibe 429 (ADR-0004 §15).
func TestLoginRateLimitUnderConcurrency(t *testing.T) {
	t.Parallel()
	const callers = 50
	id := &gateIdentity{fakeIdentity: &fakeIdentity{}, entered: make(chan struct{}, callers), gate: make(chan struct{})}
	h := testRouter(id)
	codes := make(chan int, callers)
	for range callers {
		go func() {
			codes <- do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil).Code
		}()
	}

	// Los rechazados responden al instante; los admitidos quedan bloqueados en Login.
	for range callers - loginMaxFailures {
		select {
		case code := <-codes:
			if code != http.StatusTooManyRequests {
				t.Fatalf("status = %d, want 429", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("faltan respuestas 429: llegaron más pedidos al caso de uso de los permitidos")
		}
	}
	for range loginMaxFailures {
		select {
		case <-id.entered:
		case <-time.After(5 * time.Second):
			t.Fatal("no llegaron al caso de uso los pedidos permitidos")
		}
	}

	close(id.gate)
	for range loginMaxFailures {
		if code := <-codes; code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401 (fallo admitido)", code)
		}
	}
	if rec := do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("tras cinco fallos, status = %d, want 429", rec.Code)
	}
}

// /me responde solo la cuenta del token: otro token da otra cuenta, y un user_id en la URL no cambia nada (ADR-0004 §14).
func TestMeReturnsOnlyTokenOwner(t *testing.T) {
	t.Parallel()
	owner := identidad.User{ID: "user-1", Email: "owner@kaizen.test", DisplayName: "Owner", Role: identidad.RoleAdmin}
	other := identidad.User{ID: "user-2", Email: "other@kaizen.test", DisplayName: "Other", Role: identidad.RoleMember}
	id := &fakeIdentity{users: map[string]identidad.User{"user-1": owner, "user-2": other}}
	h := testRouter(id)

	tests := []struct {
		name      string
		path      string
		token     string
		wantID    string
		wantEmail string
	}{
		{name: "token de user-1", path: "/api/v1/me", token: "bueno", wantID: "user-1", wantEmail: owner.Email},
		{name: "token de user-2", path: "/api/v1/me", token: "otro", wantID: "user-2", wantEmail: other.Email},
		{name: "user_id en la URL no cambia la cuenta", path: "/api/v1/me?user_id=user-2", token: "bueno", wantID: "user-1", wantEmail: owner.Email},
	}
	// Los casos comparten id.gotUser: quedan seriales.
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(h, http.MethodGet, tt.path, "", "", nil, map[string]string{"Authorization": "Bearer " + tt.token})
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
			}
			var body meBody
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body: %v", err)
			}
			if body.ID != tt.wantID || body.Email != tt.wantEmail || id.gotUser != tt.wantID {
				t.Fatalf("me = %+v, consultado %q; want user %q", body, id.gotUser, tt.wantID)
			}
		})
	}
}

func TestBearerToken(t *testing.T) {
	t.Parallel()
	tests := []struct {
		header string
		want   string
		ok     bool
	}{
		{header: "Bearer abc", want: "abc", ok: true},
		{header: "bearer abc", want: "abc", ok: true},
		{header: "Bearer", ok: false},
		{header: "Token abc", ok: false},
		{header: "", ok: false},
	}
	for _, tt := range tests {
		got, ok := bearerToken(tt.header)
		if got != tt.want || ok != tt.ok {
			t.Fatalf("bearerToken(%q) = (%q, %v), want (%q, %v)", tt.header, got, ok, tt.want, tt.ok)
		}
	}
}

func TestClientIPUsesRemoteAddrOnly(t *testing.T) {
	t.Parallel()
	tests := []struct {
		remote string
		want   string
	}{
		{remote: "192.0.2.10:5555", want: "192.0.2.10"},
		{remote: "sin-puerto", want: "sin-puerto"},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = tt.remote
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		if got := clientIP(req); got != tt.want {
			t.Fatalf("clientIP(%q) = %q, want %q", tt.remote, got, tt.want)
		}
	}
}

// panicIdentity revienta en los primeros panics logins (un fallo del caso de uso) y después responde como fakeIdentity.
type panicIdentity struct {
	*fakeIdentity
	panics int
}

func (p *panicIdentity) Login(ctx context.Context, email, password, userAgent string) (inbound.Session, error) {
	if p.panics > 0 {
		p.panics--
		panic("login roto")
	}
	return p.fakeIdentity.Login(ctx, email, password, userAgent)
}

// Un panic en Login no deja cupos tomados: tras seis panics seguidos, el login siguiente llega al caso de uso y no responde 429 (ADR-0004 §15).
func TestLoginPanicReleasesSlot(t *testing.T) {
	t.Parallel()
	id := &panicIdentity{fakeIdentity: &fakeIdentity{session: testSession()}, panics: loginMaxFailures + 1}
	h := testRouter(id)
	for i := range loginMaxFailures + 1 {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("login %d no llegó al caso de uso: quedó bloqueado por un cupo filtrado", i+1)
				}
			}()
			do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil)
		}()
	}
	rec := do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: el panic no debe contar como fallo ni dejar cupo tomado", rec.Code)
	}
	requireTestSession(t, rec)
}

// Bloqueo solo por intentos en vuelo: no hay fallos que esperar, así que Retry-After es 1 s y no el resto de la ventana.
func TestLoginRetryAfterInFlightOnly(t *testing.T) {
	t.Parallel()
	id := &gateIdentity{fakeIdentity: &fakeIdentity{}, entered: make(chan struct{}, loginMaxFailures), gate: make(chan struct{})}
	var once sync.Once
	unblock := func() { once.Do(func() { close(id.gate) }) }
	// El gate se suelta en cualquier salida: ningún pedido en vuelo queda colgado si el test falla.
	t.Cleanup(unblock)
	h := testRouter(id)
	codes := make(chan int, loginMaxFailures)
	for range loginMaxFailures {
		go func() {
			codes <- do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil).Code
		}()
	}
	for range loginMaxFailures {
		select {
		case <-id.entered:
		case <-time.After(5 * time.Second):
			t.Fatal("no llegaron al caso de uso los pedidos en vuelo")
		}
	}

	// El sexto va en otra goroutine: si el límite lo dejara pasar, quedaría bloqueado en el gate y el test no puede esperarlo en línea.
	sixth := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		sixth <- do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil)
	}()
	var rec *httptest.ResponseRecorder
	select {
	case rec = <-sixth:
	case <-time.After(5 * time.Second):
		unblock()
		t.Fatal("el sexto login no respondió: el límite lo dejó pasar al caso de uso con cinco intentos en vuelo")
	}
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if ra := rec.Header().Get("Retry-After"); ra != "1" {
		t.Fatalf("Retry-After = %q, want 1 (solo intentos en vuelo)", ra)
	}

	unblock()
	for range loginMaxFailures {
		if code := <-codes; code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401 (fallo admitido)", code)
		}
	}
}

// Con cinco fallos, Retry-After es el resto de la ventana: a los 10 minutos quedan 5 (ADR-0004 §15).
func TestLoginRetryAfterWindowRemainder(t *testing.T) {
	t.Parallel()
	clk := &relojMovible{now: testNow}
	id := &fakeIdentity{loginErr: identidad.ErrInvalidCredentials}
	h := NewRouter(discardLogger(), fakeReady{}, "dev", AuthDeps{Identity: id, Tokens: fakeVerifier{}, Clock: clk}, &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	for range loginMaxFailures {
		do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil)
	}
	clk.now = testNow.Add(10 * time.Minute)
	rec := do(h, http.MethodPost, "/api/v1/auth/login", validJSON, loginBody, nil, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if ra := rec.Header().Get("Retry-After"); ra != "300" {
		t.Fatalf("Retry-After = %q, want 300 (resto de la ventana)", ra)
	}
	if got := problemCode(t, rec); got != "rate-limited" {
		t.Fatalf("code = %q, want rate-limited", got)
	}
}

// PATCH /me pasa al caso de uso el user_id del token y la zona del cuerpo, sin cambiarla.
func TestUpdateMeSendsUserAndTimezone(t *testing.T) {
	t.Parallel()
	id := &fakeIdentity{}
	rec := do(testRouter(id), http.MethodPatch, "/api/v1/me", validJSON, `{"timezone":"Europe/Madrid"}`, nil, map[string]string{"Authorization": "Bearer bueno"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	if id.gotUser != "user-1" || id.gotTZ != "Europe/Madrid" {
		t.Fatalf("usuario = %q, zona = %q; want user-1 y Europe/Madrid", id.gotUser, id.gotTZ)
	}
}
