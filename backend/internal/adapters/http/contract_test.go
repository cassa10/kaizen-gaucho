package http

import (
	"context"
	"net/http"
	"net/http/httptest"

	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/go-chi/chi/v5"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

// specPath es el contrato: las respuestas se validan contra api/openapi.yaml.
const specPath = "../../../api/openapi.yaml"

// specPrefix es el server del spec (`/api/v1`): las rutas del router lo llevan y las del spec no.
const specPrefix = "/api/v1"

func loadSpec(t *testing.T) (*openapi3.T, routers.Router) {
	t.Helper()
	ctx := context.Background()
	doc, err := openapi3.NewLoader().LoadFromFile(specPath)
	if err != nil {
		t.Fatalf("cargar spec: %v", err)
	}
	if err := doc.Validate(ctx); err != nil {
		t.Fatalf("spec inválido: %v", err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatalf("router del spec: %v", err)
	}
	return doc, router
}

func TestContract(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, router := loadSpec(t)

	tests := []struct {
		name   string
		path   string // petición real contra el handler
		opPath string // operación del spec contra la que se valida la respuesta
	}{
		{name: "health 200", path: "/api/v1/health", opPath: "/api/v1/health"},
		// El spec no modela rutas inexistentes: el problem del 404 se valida contra la respuesta default de /health (Problem).
		{name: "404 problem", path: "/api/v1/nope", opPath: "/api/v1/health"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := serve(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodGet, tt.path, nil)

			opReq := httptest.NewRequest(http.MethodGet, tt.opPath, nil)
			route, pathParams, err := router.FindRoute(opReq)
			if err != nil {
				t.Fatalf("FindRoute(%s): %v", tt.opPath, err)
			}
			in := &openapi3filter.ResponseValidationInput{
				RequestValidationInput: &openapi3filter.RequestValidationInput{
					Request:    opReq,
					PathParams: pathParams,
					Route:      route,
				},
				Status: rec.Code,
				Header: rec.Header(),
			}
			in.SetBodyBytes(rec.Body.Bytes())
			if err := openapi3filter.ValidateResponse(ctx, in); err != nil {
				t.Fatalf("respuesta no cumple el spec: %v", err)
			}
		})
	}
}

// authCase es una petición a una operación de identidad. Cada caso se valida en request y en response.
type authCase struct {
	name       string
	method     string
	path       string
	ctype      string
	body       string
	cookie     *http.Cookie
	header     map[string]string
	identity   *fakeIdentity
	warmFails  int  // intentos fallidos previos (para llegar al 429)
	invalidReq bool // petición inválida a propósito: solo se valida la response
	wantStatus int
}

func TestContractAuth(t *testing.T) {
	t.Parallel()
	_, router := loadSpec(t)
	ctx := context.Background()
	cookie := &http.Cookie{Name: refreshCookie, Value: "old-raw"}
	bad := identidad.ErrInvalidCredentials

	tests := []authCase{
		{name: "login 200", method: http.MethodPost, path: "/api/v1/auth/login", ctype: validJSON, body: loginBody, identity: &fakeIdentity{session: testSession()}, wantStatus: 200},
		{name: "login 401", method: http.MethodPost, path: "/api/v1/auth/login", ctype: validJSON, body: loginBody, identity: &fakeIdentity{loginErr: bad}, wantStatus: 401},
		{name: "login 422", method: http.MethodPost, path: "/api/v1/auth/login", ctype: validJSON, body: `{"email":"x"}`, identity: &fakeIdentity{}, invalidReq: true, wantStatus: 422},
		{name: "login 429", method: http.MethodPost, path: "/api/v1/auth/login", ctype: validJSON, body: loginBody, identity: &fakeIdentity{loginErr: bad}, warmFails: loginMaxFailures, wantStatus: 429},
		{name: "login 400 content-type", method: http.MethodPost, path: "/api/v1/auth/login", ctype: "text/plain", body: loginBody, identity: &fakeIdentity{}, invalidReq: true, wantStatus: 400},
		{name: "refresh 200", method: http.MethodPost, path: "/api/v1/auth/refresh", ctype: validJSON, body: "{}", cookie: cookie, identity: &fakeIdentity{session: testSession()}, wantStatus: 200},
		{name: "refresh 401", method: http.MethodPost, path: "/api/v1/auth/refresh", ctype: validJSON, body: "{}", cookie: cookie, identity: &fakeIdentity{refreshErr: identidad.ErrInvalidRefresh}, wantStatus: 401},
		{name: "refresh 400 content-type", method: http.MethodPost, path: "/api/v1/auth/refresh", cookie: cookie, identity: &fakeIdentity{}, invalidReq: true, wantStatus: 400},
		{name: "logout 204", method: http.MethodPost, path: "/api/v1/auth/logout", ctype: validJSON, body: "{}", cookie: cookie, identity: &fakeIdentity{}, wantStatus: 204},
		{name: "logout 400 content-type", method: http.MethodPost, path: "/api/v1/auth/logout", identity: &fakeIdentity{}, invalidReq: true, wantStatus: 400},
		{name: "me 200", method: http.MethodGet, path: "/api/v1/me", header: map[string]string{"Authorization": "Bearer bueno"}, identity: &fakeIdentity{user: identidad.User{ID: "user-1", Email: "dueno@kaizen.test", DisplayName: "Ana", Role: identidad.RoleAdmin, Timezone: "America/Argentina/Buenos_Aires"}}, wantStatus: 200},
		{name: "me 401", method: http.MethodGet, path: "/api/v1/me", identity: &fakeIdentity{}, wantStatus: 401},
		{name: "me patch 200", method: http.MethodPatch, path: "/api/v1/me", ctype: validJSON, body: `{"timezone":"Europe/Madrid"}`, header: map[string]string{"Authorization": "Bearer bueno"}, identity: &fakeIdentity{user: identidad.User{ID: "user-1", Email: "dueno@kaizen.test", DisplayName: "Ana", Role: identidad.RoleAdmin, Timezone: "Europe/Madrid"}}, wantStatus: 200},
		{name: "me patch 422 zona inválida", method: http.MethodPatch, path: "/api/v1/me", ctype: validJSON, body: `{"timezone":"Local"}`, header: map[string]string{"Authorization": "Bearer bueno"}, identity: &fakeIdentity{tzErr: identidad.ErrInvalidTimezone}, wantStatus: 422},
		{name: "me patch 422 falta timezone", method: http.MethodPatch, path: "/api/v1/me", ctype: validJSON, body: `{}`, header: map[string]string{"Authorization": "Bearer bueno"}, identity: &fakeIdentity{tzErr: identidad.ErrInvalidTimezone}, invalidReq: true, wantStatus: 422},
		{name: "me patch 401", method: http.MethodPatch, path: "/api/v1/me", ctype: validJSON, body: `{"timezone":"UTC"}`, identity: &fakeIdentity{}, wantStatus: 401},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(tt.identity), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
			for range tt.warmFails {
				do(h, tt.method, tt.path, tt.ctype, tt.body, tt.cookie, tt.header)
			}
			rec := do(h, tt.method, tt.path, tt.ctype, tt.body, tt.cookie, tt.header)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			// Las rutas de auth no se guardan en caché, en éxito ni en error.
			if cc, pragma := rec.Header().Get("Cache-Control"), rec.Header().Get("Pragma"); cc != "no-store" || pragma != "no-cache" {
				t.Fatalf("Cache-Control = %q, Pragma = %q, want no-store y no-cache", cc, pragma)
			}

			// Request: la misma petición que mandamos, validada contra el spec. El body se consume: se arma de nuevo.
			reqIn := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			if tt.ctype != "" {
				reqIn.Header.Set("Content-Type", tt.ctype)
			}
			if tt.cookie != nil {
				reqIn.AddCookie(tt.cookie)
			}
			for k, v := range tt.header {
				reqIn.Header.Set(k, v)
			}
			route, pathParams, err := router.FindRoute(reqIn)
			if err != nil {
				t.Fatalf("FindRoute: %v", err)
			}
			reqVal := &openapi3filter.RequestValidationInput{
				Request:    reqIn,
				PathParams: pathParams,
				Route:      route,
				Options:    &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
			}
			if !tt.invalidReq {
				if err := openapi3filter.ValidateRequest(ctx, reqVal); err != nil {
					t.Fatalf("petición no cumple el spec: %v", err)
				}
			}

			// Response: status, headers y body contra el spec de la misma operación.
			respIn := &openapi3filter.ResponseValidationInput{
				RequestValidationInput: &openapi3filter.RequestValidationInput{
					Request:    reqIn,
					PathParams: pathParams,
					Route:      route,
					Options:    &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
				},
				Status: rec.Code,
				Header: rec.Header(),
			}
			respIn.SetBodyBytes(rec.Body.Bytes())
			if err := openapi3filter.ValidateResponse(ctx, respIn); err != nil {
				t.Fatalf("respuesta no cumple el spec: %v (headers %v)", err, rec.Header())
			}
		})
	}
}

// Toda operación del spec la sirve el router (no cae en el 404 de ruta inexistente) y no responde 5xx con los fakes.
func TestContractSpecOperationsAreRouted(t *testing.T) {
	t.Parallel()
	doc, _ := loadSpec(t)
	h := testRouter(&fakeIdentity{})
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			rec := do(h, method, specPrefix+path, "", "", nil, nil)
			if rec.Code == http.StatusNotFound && problemCode(t, rec) == "not-found" {
				t.Errorf("%s %s está en el spec y el router no la sirve", method, specPrefix+path)
			}
			if rec.Code >= http.StatusInternalServerError {
				t.Errorf("%s %s responde %d: un error de servidor no es un resultado válido de esta petición", method, specPrefix+path, rec.Code)
			}
		}
	}
}

// Las operaciones efectivamente registradas deben coincidir con el spec.
func TestContractRoutedOperationsAreInSpec(t *testing.T) {
	t.Parallel()
	doc, _ := loadSpec(t)
	router := newRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	routed := make(map[string]bool)
	if err := chi.Walk(router, func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if relative, ok := strings.CutPrefix(path, specPrefix+"/"); ok {
			path = "/" + relative
			routed[method+" "+path] = true
			item := doc.Paths.Find(path)
			if item == nil || item.GetOperation(method) == nil {
				t.Errorf("%s %s se sirve pero no está en el spec", method, path)
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("recorrer rutas: %v", err)
	}
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			if !routed[method+" "+path] {
				t.Errorf("%s %s está en el spec pero no se registró", method, path)
			}
		}
	}
}
