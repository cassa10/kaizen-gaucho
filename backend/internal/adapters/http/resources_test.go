package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"

	app "github.com/cassa10/kaizen-gaucho/backend/internal/app/resource"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/resource"
)

const (
	resourceID      = "10000000-0000-4000-8000-000000000001"
	resourceMissing = "20000000-0000-4000-8000-000000000001"
)

// fakeResources responde como el repositorio: solo resourceID existe.
type fakeResources struct {
	user string
	list []resource.Resource
}

func (f *fakeResources) List(_ context.Context, user string) ([]resource.Resource, error) {
	f.user = user
	return f.list, nil
}

func (f *fakeResources) Save(_ context.Context, user string, r resource.Resource) (resource.Resource, error) {
	f.user = user
	if r.ID == "" {
		r.ID = resourceID
	}
	if r.ID != resourceID {
		return resource.Resource{}, resource.ErrNotFound
	}
	return r, nil
}

func (f *fakeResources) Delete(_ context.Context, user, id string) error {
	return f.exists(user, id)
}

func (f *fakeResources) Archive(_ context.Context, user, id string) error {
	return f.exists(user, id)
}

func (f *fakeResources) Unarchive(_ context.Context, user, id string) error {
	return f.exists(user, id)
}

func (f *fakeResources) exists(user, id string) error {
	f.user = user
	if id != resourceID {
		return resource.ErrNotFound
	}
	return nil
}

func TestResourceRoutes(t *testing.T) {
	const path = "/api/v1/resources"
	item := path + "/" + resourceID
	missing := path + "/" + resourceMissing
	_, spec := loadSpec(t)
	validate := func(req *http.Request, rec *httptest.ResponseRecorder) {
		t.Helper()
		route, params, err := spec.FindRoute(req)
		if err != nil {
			t.Fatal(err)
		}
		output := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, Route: route, PathParams: params},
			Status:                 rec.Code,
			Header:                 rec.Header(),
		}
		output.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(req.Context(), output); err != nil {
			t.Fatalf("respuesta no cumple el spec: %v (%s)", err, rec.Body)
		}
	}
	for _, tc := range []struct {
		method, url, body string
		status            int
		want              string
	}{
		{"GET", path, "", 200, `"resources":[]`},
		{"POST", path, `{"name":"Cocina"}`, 201, `"archived":false`},
		{"POST", path, `{"name":"Cocina","description":"Sartenes\nOllas"}`, 201, `"description":"Sartenes\nOllas"`},
		{"POST", path, `{"name":"   "}`, 422, `"field":"name"`},
		{"POST", path, `{"description":"sin nombre"}`, 422, `"field":"name"`},
		{"POST", path, `{"name":"Cocina","description":"` + strings.Repeat("a", 501) + `"}`, 422, `"field":"description"`},
		{"POST", path, `{"name":"Cocina","archived":true}`, 400, ""},
		{"PUT", item, `{"name":"Cocina"}`, 200, `"description":""`},
		{"PUT", item, `{"name":""}`, 422, `"field":"name"`},
		{"PUT", missing, `{"name":"Cocina"}`, 404, "resource-not-found"},
		{"PUT", path + "/bad", `{"name":"Cocina"}`, 404, "resource-not-found"},
		{"PUT", item + "/archive", "", 204, ""},
		{"PUT", missing + "/archive", "", 404, "resource-not-found"},
		{"PUT", path + "/bad/archive", "", 404, "resource-not-found"},
		{"DELETE", item + "/archive", "", 204, ""},
		{"DELETE", missing + "/archive", "", 404, "resource-not-found"},
		{"DELETE", item, "", 204, ""},
		{"DELETE", missing, "", 404, "resource-not-found"},
		{"DELETE", path + "/bad", "", 404, "resource-not-found"},
	} {
		repo := &fakeResources{}
		h := NewRouter(testDeps(RouterDeps{Resources: app.NewService(repo)}))
		if rec := do(h, tc.method, tc.url, validJSON, tc.body, nil, nil); rec.Code != 401 || repo.user != "" {
			t.Fatal(tc, rec.Code)
		}
		rec := do(h, tc.method, tc.url, validJSON, tc.body, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) || (repo.user != "" && repo.user != "user-1") {
			t.Fatal(tc, rec.Code, rec.Body.String(), repo.user)
		}
		validate(httptest.NewRequest(tc.method, tc.url, nil), rec)
	}
}

// La lista trae todos los campos requeridos del spec, también la descripción vacía y archived.
func TestResourceListContract(t *testing.T) {
	const path = "/api/v1/resources"
	_, spec := loadSpec(t)
	repo := &fakeResources{list: []resource.Resource{{ID: resourceID, Name: "Cocina", Archived: true}}}
	h := NewRouter(testDeps(RouterDeps{Resources: app.NewService(repo)}))
	rec := do(h, http.MethodGet, path, validJSON, "", nil, map[string]string{"Authorization": bearerGood})
	want := `{"resources":[{"id":"` + resourceID + `","name":"Cocina","description":"","archived":true}]}`
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatal(rec.Code, rec.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	route, params, err := spec.FindRoute(req)
	if err != nil {
		t.Fatal(err)
	}
	output := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, Route: route, PathParams: params},
		Status:                 rec.Code,
		Header:                 rec.Header(),
	}
	output.SetBodyBytes(rec.Body.Bytes())
	if err := openapi3filter.ValidateResponse(req.Context(), output); err != nil {
		t.Fatal(err)
	}
}
