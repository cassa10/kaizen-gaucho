package http

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
)

type fakeVisions struct{ user string }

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
