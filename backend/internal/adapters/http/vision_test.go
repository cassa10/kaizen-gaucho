package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
	"github.com/getkin/kin-openapi/openapi3filter"
)

type fakeVisions struct {
	user       string
	history    []vision.Annual
	historyErr error
}

func (f *fakeVisions) History(_ context.Context, user string) ([]vision.Annual, error) {
	f.user = user
	return f.history, f.historyErr
}

func (f *fakeVisions) Current(_ context.Context, user string) (vision.Annual, error) {
	f.user = user
	return vision.Annual{Year: 2026, RenewalDue: true}, nil
}
func (f *fakeVisions) Put(_ context.Context, user string, year int, text string) (vision.Annual, error) {
	f.user = user
	if year != 2026 {
		return vision.Annual{}, vision.ErrWrongYear
	}
	if text == "" {
		return vision.Annual{}, vision.ErrInvalidText
	}
	return vision.Annual{Year: year, Text: text, UpdatedAt: time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)}, nil
}
func TestVisionHistoryContract(t *testing.T) {
	const path = "/api/v1/annual-vision/history"
	_, spec := loadSpec(t)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	route, params, err := spec.FindRoute(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		history []vision.Annual
		err     error
		status  int
		want    string
	}{
		{"vacío", nil, nil, 200, "[]"},
		{"con visiones", []vision.Annual{{Year: 2025, Text: "Una visión"}, {Year: 2023, Text: "Otra visión"}}, nil, 200, `[{"year":2025,"text":"Una visión"},{"year":2023,"text":"Otra visión"}]`},
		{"error", nil, errors.New("falló la consulta"), 500, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeVisions{history: tc.history, historyErr: tc.err}
			h := NewRouter(testDeps(RouterDeps{Visions: f}))
			if rec := do(h, http.MethodGet, path, validJSON, "", nil, nil); rec.Code != 401 || f.user != "" {
				t.Fatal(rec.Code, f.user)
			}
			rec := do(h, http.MethodGet, path+"?user_id=otra-cuenta", validJSON, "", nil, map[string]string{"Authorization": bearerGood})
			if rec.Code != tc.status || f.user != "user-1" || (tc.want != "" && strings.TrimSpace(rec.Body.String()) != tc.want) {
				t.Fatal(rec.Code, rec.Body.String(), f.user)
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
		})
	}
}

func TestVisionRoutes(t *testing.T) {
	const path = "/api/v1/annual-vision"
	for _, tc := range []struct {
		method, body string
		status       int
		want         string
	}{
		{http.MethodGet, "", 200, `{"year":2026,"text":"","renewal_due":true}`},
		{http.MethodPut, `{"year":2026,"text":"Mi visión"}`, 200, `{"year":2026,"text":"Mi visión","updated_on":"2026-12-17","renewal_due":false}`},
		{http.MethodPut, `{"year":2025,"text":"Otra"}`, 422, `"field":"year"`},
		{http.MethodPut, `{"year":2026}`, 422, `"field":"text"`},
		{http.MethodPut, `{"user_id":"otro"}`, 400, ""},
	} {
		f := &fakeVisions{}
		h := NewRouter(testDeps(RouterDeps{Visions: f}))
		if rec := do(h, tc.method, path, validJSON, tc.body, nil, nil); rec.Code != 401 || f.user != "" {
			t.Fatal(rec.Code, f.user)
		}
		rec := do(h, tc.method, path, validJSON, tc.body, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) || (tc.status != 400 && f.user != "user-1") {
			t.Fatal(rec.Code, rec.Body.String(), f.user)
		}
	}
}
