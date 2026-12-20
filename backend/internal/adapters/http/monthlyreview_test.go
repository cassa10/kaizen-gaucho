package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/app/monthlyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/getkin/kin-openapi/openapi3filter"
)

type monthlyClock struct{ time.Time }

func (clock monthlyClock) Now() time.Time { return clock.Time }

type monthlyContractRepo struct{ user string }

func (m *monthlyContractRepo) Schedule(_ context.Context, user string) (monthlyreview.Schedule, error) {
	m.user = user
	return monthlyreview.Schedule{
		Timezone: "UTC", Since: time.Date(2028, 2, 1, 0, 0, 0, 0, time.UTC),
		Rule: &settings.MonthlyReview{Kind: settings.MonthlyKindLastDay, Time: "12:00"},
	}, nil
}

func (*monthlyContractRepo) Reviews(context.Context, string) ([]monthlyreview.Review, error) {
	return nil, nil
}

func (m *monthlyContractRepo) Advance(_ context.Context, user string, review monthlyreview.Review) (monthlyreview.Review, error) {
	m.user = user
	return review, nil
}

func TestContractMonthlyReviews(t *testing.T) {
	_, spec := loadSpec(t)
	const path = "/api/v1/monthly-reviews"
	repo := &monthlyContractRepo{}
	svc := monthlyreview.NewService(repo, monthlyClock{time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC)})
	handler := NewRouter(testDeps(RouterDeps{MonthlyReviews: svc}))
	for _, tc := range []struct {
		method, suffix, body, want string
		status                     int
	}{
		{http.MethodGet, "", "", `"reviews":[{"month_start":"2028-02-01","steps_completed":0}]`, 200},
		{http.MethodPut, "/2028-02-01", `{"steps_completed":5}`, `"steps_completed":5`, 200},
		{http.MethodPut, "/2028-03-01", `{"steps_completed":1}`, "todavía no está pendiente", 422},
		{http.MethodPut, "/2028-02-02", `{"steps_completed":1}`, "primer día del mes", 422},
		{http.MethodPut, "/2028-02-01", `{}`, "cantidad de pasos", 422},
		{http.MethodPut, "/2028-02-01", `{"steps_completed":1,"user_id":"otro"}`, "bad-request", 400},
	} {
		p := path + tc.suffix
		rec := do(handler, tc.method, p, validJSON, tc.body, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s %s con %s: %d %s", tc.method, p, tc.body, rec.Code, rec.Body.String())
		}
		req := httptest.NewRequest(tc.method, p, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", validJSON)
		route, params, err := spec.FindRoute(req)
		if err != nil {
			t.Fatal(err)
		}
		input := &openapi3filter.RequestValidationInput{
			Request: req, Route: route, PathParams: params,
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		}
		if tc.status == 200 {
			if err := openapi3filter.ValidateRequest(req.Context(), input); err != nil {
				t.Fatal(err)
			}
			if repo.user != "user-1" {
				t.Fatalf("no usó el usuario del token: %q", repo.user)
			}
		}
		output := &openapi3filter.ResponseValidationInput{RequestValidationInput: input, Status: rec.Code, Header: rec.Header()}
		output.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(req.Context(), output); err != nil {
			t.Fatal(err)
		}
		if rec := do(handler, tc.method, p, validJSON, tc.body, nil, nil); rec.Code != http.StatusUnauthorized {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
}

func TestMonthlyReviewMissingUser(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/monthly-reviews", nil)
	(&monthlyReviewHandler{}).failMonthlyReview(rec, req, identidad.ErrNotFound)
	if rec.Code != http.StatusNotFound {
		t.Fatal(rec.Code, rec.Body.String())
	}
}
