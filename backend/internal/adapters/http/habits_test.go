package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	habitapp "github.com/cassa10/kaizen-gaucho/backend/internal/app/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
	"github.com/getkin/kin-openapi/openapi3filter"
)

type fakeHabits struct {
	user  string
	items []habit.Habit
}

func (f *fakeHabits) List(_ context.Context, user string) ([]habit.Habit, error) {
	f.user = user
	return f.items, nil
}

func (f *fakeHabits) Create(_ context.Context, user string, h habit.Habit) (habit.Habit, error) {
	f.user = user
	h.ID = "10000000-0000-4000-8000-000000000001"
	f.items = append(f.items, h)
	return h, nil
}

func TestHabitRoutes(t *testing.T) {
	const path = "/api/v1/habits"
	_, spec := loadSpec(t)
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo)}))
	auth := map[string]string{"Authorization": bearerGood}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if rec := do(h, method, path, validJSON, "{}", nil, nil); rec.Code != 401 || repo.user != "" {
			t.Fatal(rec.Code, repo.user)
		}
	}
	for _, tc := range []struct {
		method string
		body   string
		status int
		want   []string
	}{
		{"GET", "", 200, []string{`"habits":[]`}},
		{"POST", `{"name":"  Caminar ","frequency":"weekly","goal_days":3}`, 201, []string{`"name":"Caminar"`, `"frequency":"weekly"`, `"goal_days":3`}},
		{"POST", `{"name":"Leer","frequency":"monthly","goal_days":31}`, 201, []string{`"goal_days":31`}},
		{"POST", `{"name":"Caminar","frequency":"weekly","goal_days":8}`, 422, []string{`"field":"goal_days"`, "1 a 7"}},
		{"POST", `{"name":"Leer","frequency":"monthly","goal_days":32}`, 422, []string{`"field":"goal_days"`, "1 a 31"}},
		{"POST", `{"name":"Leer","frequency":"monthly","goal_days":2.5}`, 422, []string{`"field":"goal_days"`}},
		{"POST", `{"name":"  ","frequency":"daily"}`, 422, []string{`"field":"name"`, `"field":"frequency"`, `"field":"goal_days"`}},
		{"POST", `{"name":"Ajeno","frequency":"weekly","goal_days":1,"user_id":"otro"}`, 400, nil},
		{"GET", "", 200, []string{`"name":"Caminar"`, `"name":"Leer"`}},
	} {
		repo.user = ""
		rec := do(h, tc.method, path+"?user_id=otra-cuenta", validJSON, tc.body, nil, auth)
		if user := repo.user; rec.Code != tc.status || (tc.status < 300 && user != "user-1") || (tc.status >= 400 && user != "") {
			t.Fatal(tc, rec.Code, rec.Body.String(), user)
		}
		for _, want := range tc.want {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("respuesta %s, falta %s", rec.Body.String(), want)
			}
		}
		req := httptest.NewRequest(tc.method, path, nil)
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
}
