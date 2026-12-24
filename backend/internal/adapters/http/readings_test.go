package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"

	app "github.com/cassa10/kaizen-gaucho/backend/internal/app/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

const (
	readingID      = "10000000-0000-4000-8000-000000000001"
	readingMissing = "20000000-0000-4000-8000-000000000001"
)

// fakeReadings responde como el repositorio: solo readingID existe.
type fakeReadings struct {
	user  string
	list  []reading.Reading
	notes []reading.Note
}

func (f *fakeReadings) List(_ context.Context, user string) ([]reading.Reading, error) {
	f.user = user
	return f.list, nil
}

func (f *fakeReadings) Save(_ context.Context, user string, r reading.Reading) (reading.Reading, error) {
	f.user = user
	if r.ID == "" {
		r.ID = readingID
	}
	if r.ID != readingID {
		return reading.Reading{}, reading.ErrNotFound
	}
	return r, nil
}

func (f *fakeReadings) Delete(_ context.Context, user, id string) error {
	f.user = user
	if id != readingID {
		return reading.ErrNotFound
	}
	return nil
}

func (f *fakeReadings) ListNotes(_ context.Context, user string) ([]reading.Note, error) {
	f.user = user
	return f.notes, nil
}

var unfiled = reading.Place{Type: reading.PlaceUnfiled}

// PlaceNote: el único destino propio es readingID.
func (f *fakeReadings) PlaceNote(_ context.Context, user, id string, p reading.Place) (reading.Note, error) {
	f.user = user
	if id != readingID {
		return reading.Note{}, reading.ErrNoteNotFound
	}
	if p.ID != nil {
		if *p.ID != readingID {
			return reading.Note{}, reading.ErrPlaceID
		}
		name := "Destino"
		p.Name = &name
	}
	return reading.Note{ID: id, Title: "Nota", Place: p}, nil
}

func (f *fakeReadings) SaveNote(_ context.Context, user string, n reading.Note) (reading.Note, error) {
	f.user = user
	if n.ID == "" {
		n.ID = readingID
	}
	if n.ID != readingID {
		return reading.Note{}, reading.ErrNoteNotFound
	}
	n.Place = unfiled
	return n, nil
}

func (f *fakeReadings) DeleteNote(_ context.Context, user, id string) error {
	f.user = user
	if id != readingID {
		return reading.ErrNoteNotFound
	}
	return nil
}

func (f *fakeReadings) Convert(_ context.Context, user, id, comment string) (reading.Note, error) {
	f.user = user
	if id != readingID {
		return reading.Note{}, reading.ErrNotFound
	}
	return reading.Note{ID: id, Title: "Nota", Comment: comment, Place: unfiled}, nil
}

func validateReadingResponse(t *testing.T, req *http.Request, rec *httptest.ResponseRecorder) {
	t.Helper()
	_, spec := loadSpec(t)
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

func TestReadingRoutes(t *testing.T) {
	const path = "/api/v1/readings"
	item := path + "/" + readingID
	missing := path + "/" + readingMissing
	valid := `{"title":"Nota","status":"reading"}`
	for _, tc := range []struct {
		method, url, body string
		status            int
		want              string
	}{
		{"GET", path, "", 200, `"readings":[]`},
		{"POST", path, `{"title":"Nota"}`, 201, `"status":"unread","rating":null`},
		{"POST", path, `{"title":"Nota","url":"https://a.com","author":"Ana"}`, 201, `"url":"https://a.com","author":"Ana"`},
		{"POST", path, `{"title":" "}`, 422, `"field":"title"`},
		{"POST", path, `{"title":"Nota","url":"javascript:alert(1)"}`, 422, `"field":"url"`},
		{"POST", path, `{"title":"Nota","author":"` + strings.Repeat("a", 101) + `"}`, 422, `"field":"author"`},
		{"POST", path, `{"title":"Nota","status":"read"}`, 400, ""},
		{"POST", path, `{"title":"Nota","rating":5}`, 400, ""},
		{"PUT", item, `{"title":"Nota","status":"read","rating":4}`, 200, `"status":"read","rating":4`},
		{"PUT", item, valid, 200, `"rating":null`},
		{"PUT", item, `{"title":"Nota","status":"read","rating":null}`, 200, `"rating":null`},
		{"PUT", item, `{"title":"","status":"read"}`, 422, `"field":"title"`},
		{"PUT", item, `{"title":"Nota"}`, 422, `"field":"status"`},
		{"PUT", item, `{"title":"Nota","status":"otro"}`, 422, `"field":"status"`},
		{"PUT", item, `{"title":"Nota","status":"read","rating":6}`, 422, `"field":"rating"`},
		{"PUT", item, `{"title":"Nota","status":"read","rating":0}`, 422, `"field":"rating"`},
		{"PUT", missing, valid, 404, "reading-not-found"},
		{"PUT", path + "/bad", valid, 404, "reading-not-found"},
		{"DELETE", item, "", 204, ""},
		{"DELETE", missing, "", 404, "reading-not-found"},
		{"DELETE", path + "/bad", "", 404, "reading-not-found"},
	} {
		repo := &fakeReadings{}
		h := NewRouter(testDeps(RouterDeps{Readings: app.NewService(repo)}))
		if rec := do(h, tc.method, tc.url, validJSON, tc.body, nil, nil); rec.Code != 401 || repo.user != "" {
			t.Fatal(tc, rec.Code)
		}
		rec := do(h, tc.method, tc.url, validJSON, tc.body, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) || (repo.user != "" && repo.user != "user-1") {
			t.Fatal(tc, rec.Code, rec.Body.String(), repo.user)
		}
		validateReadingResponse(t, httptest.NewRequest(tc.method, tc.url, nil), rec)
	}
}

// La lista trae todos los campos requeridos del spec, también los vacíos y el puntaje en null.
func TestReadingListContract(t *testing.T) {
	const path = "/api/v1/readings"
	repo := &fakeReadings{list: []reading.Reading{{ID: readingID, Title: "Nota", Status: reading.StatusRead}}}
	h := NewRouter(testDeps(RouterDeps{Readings: app.NewService(repo)}))
	rec := do(h, http.MethodGet, path, validJSON, "", nil, map[string]string{"Authorization": bearerGood})
	want := `{"readings":[{"id":"` + readingID + `","title":"Nota","url":"","author":"","status":"read","rating":null}]}`
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatal(rec.Code, rec.Body.String())
	}
	validateReadingResponse(t, httptest.NewRequest(http.MethodGet, path, nil), rec)
}

func TestNoteRoutes(t *testing.T) {
	const path = "/api/v1/notes"
	item := path + "/" + readingID
	missing := path + "/" + readingMissing
	convert := "/api/v1/readings/" + readingID + "/note"
	valid := `{"title":"Nota"}`
	long := strings.Repeat("a", 501)
	for _, tc := range []struct {
		method, url, body string
		status            int
		want              string
	}{
		{"GET", path, "", 200, `"notes":[]`},
		{"POST", path, `{"title":"Nota","url":"https://a.com","author":"Ana","comment":" uno\ndos "}`, 201, `"comment":"uno\ndos","rating":null`},
		{"POST", path, `{"title":" "}`, 422, `"field":"title"`},
		{"POST", path, `{"title":"Nota","url":"a.com"}`, 422, `"field":"url"`},
		{"POST", path, `{"title":"Nota","author":"` + strings.Repeat("a", 101) + `"}`, 422, "La fuente admite hasta 100"},
		{"POST", path, `{"title":"Nota","comment":"` + long + `"}`, 422, `"field":"comment"`},
		{"POST", path, `{"title":"Nota","rating":5}`, 400, ""},
		{"PUT", item, valid, 200, `"url":"","author":"","comment":""`},
		{"PUT", item, `{"title":"Nota","rating":5}`, 400, ""},
		{"PUT", item, `{"title":""}`, 422, `"field":"title"`},
		{"PUT", missing, valid, 404, "note-not-found"},
		{"PUT", path + "/bad", valid, 404, "note-not-found"},
		{"PUT", item + "/place", `{"type":"project","id":"` + readingID + `"}`, 200, `"place":{"type":"project","id":"` + readingID + `","name":"Destino"}`},
		{"PUT", item + "/place", `{"type":"area","id":"` + readingID + `"}`, 200, `"type":"area"`},
		{"PUT", item + "/place", `{"type":"resource","id":"` + readingID + `"}`, 200, `"type":"resource"`},
		{"PUT", item + "/place", `{"type":"archive"}`, 200, `"place":{"type":"archive","id":null,"name":null}`},
		{"PUT", item + "/place", `{"type":"unfiled","id":null}`, 200, `"type":"unfiled"`},
		{"PUT", item + "/place", `{}`, 422, `"field":"type"`},
		{"PUT", item + "/place", `{"type":"otro","id":"bad"}`, 422, `"field":"type"`},
		{"PUT", item + "/place", `{"type":"project"}`, 422, `"field":"id"`},
		{"PUT", item + "/place", `{"type":"area","id":null}`, 422, `"field":"id"`},
		{"PUT", item + "/place", `{"type":"resource","id":"bad"}`, 422, `"field":"id"`},
		{"PUT", item + "/place", `{"type":"project","id":"` + readingMissing + `"}`, 422, `"field":"id"`},
		{"PUT", item + "/place", `{"type":"archive","id":"` + readingID + `"}`, 422, `"field":"id"`},
		{"PUT", item + "/place", `{"type":"unfiled","id":"bad"}`, 422, `"field":"id"`},
		{"PUT", item + "/place", `{"type":"archive","name":"x"}`, 400, ""},
		{"PUT", missing + "/place", `{"type":"archive"}`, 404, "note-not-found"},
		{"PUT", path + "/bad/place", `{"type":"archive"}`, 404, "note-not-found"},
		{"DELETE", item, "", 204, ""},
		{"DELETE", missing, "", 404, "note-not-found"},
		{"DELETE", path + "/bad", "", 404, "note-not-found"},
		{"POST", convert, `{}`, 200, `"comment":""`},
		{"POST", convert, `{"comment":" sí "}`, 200, `"comment":"sí"`},
		{"POST", convert, `{"comment":"` + long + `"}`, 422, `"field":"comment"`},
		{"POST", convert, `{"rating":5}`, 400, ""},
		{"POST", "/api/v1/readings/" + readingMissing + "/note", `{}`, 404, "reading-not-found"},
		{"POST", "/api/v1/readings/bad/note", `{}`, 404, "reading-not-found"},
	} {
		repo := &fakeReadings{}
		h := NewRouter(testDeps(RouterDeps{Readings: app.NewService(repo)}))
		if rec := do(h, tc.method, tc.url, validJSON, tc.body, nil, nil); rec.Code != 401 || repo.user != "" {
			t.Fatal(tc, rec.Code)
		}
		rec := do(h, tc.method, tc.url, validJSON, tc.body, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) || (repo.user != "" && repo.user != "user-1") {
			t.Fatal(tc, rec.Code, rec.Body.String(), repo.user)
		}
		validateReadingResponse(t, httptest.NewRequest(tc.method, tc.url, nil), rec)
	}
}

func TestNoteListContract(t *testing.T) {
	const path = "/api/v1/notes"
	repo := &fakeReadings{notes: []reading.Note{{ID: readingID, Title: "Nota", Place: unfiled, Pending: true}}}
	h := NewRouter(testDeps(RouterDeps{Readings: app.NewService(repo)}))
	rec := do(h, http.MethodGet, path, validJSON, "", nil, map[string]string{"Authorization": bearerGood})
	want := `{"notes":[{"id":"` + readingID + `","title":"Nota","url":"","author":"","comment":"","rating":null,"place":{"type":"unfiled","id":null,"name":null},"pending":true}]}`
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatal(rec.Code, rec.Body.String())
	}
	validateReadingResponse(t, httptest.NewRequest(http.MethodGet, path, nil), rec)
}
