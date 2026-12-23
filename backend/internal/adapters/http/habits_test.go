package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	habitapp "github.com/cassa10/kaizen-gaucho/backend/internal/app/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
	"github.com/getkin/kin-openapi/openapi3filter"
)

type fakeHabits struct {
	user        string
	items       []habit.Tracking
	date        string
	completed   *bool
	setError    error
	edited      habit.Habit
	lifecycleID string
	archived    bool
}

func (f *fakeHabits) UserTimezone(_ context.Context, _ string) (string, error) {
	return "America/Argentina/Buenos_Aires", nil
}

func (f *fakeHabits) Progress(_ context.Context, user, id, date string) (habit.Progress, error) {
	f.user, f.date = user, date
	if id != "10000000-0000-4000-8000-000000000001" {
		return habit.Progress{}, habit.ErrNotFound
	}
	goal := 3
	weekly := make([]habit.Period, 6)
	monthly := make([]habit.Period, 6)
	for i := range weekly {
		weekly[i] = habit.Period{StartsOn: "2028-04-24", GoalDays: &goal, CompletedDays: 2, InProgress: i == 5}
		monthly[i] = habit.Period{StartsOn: "2028-04-01", CompletedDays: 5, InProgress: i == 5}
	}
	return habit.Progress{HasRecords: true, Streak: habit.Streak{Current: 4, Best: 6, Paused: true}, Weekly: weekly, Monthly: monthly}, nil
}

func (f *fakeHabits) SetCompletion(_ context.Context, user, id, date string, completed bool) error {
	f.user, f.date, f.completed = user, date, &completed
	return f.setError
}

func (f *fakeHabits) List(_ context.Context, user, date string, archived bool) ([]habit.Tracking, error) {
	f.user, f.archived = user, archived
	return f.items, nil
}

func (f *fakeHabits) Create(_ context.Context, user string, h habit.Habit) (habit.Habit, error) {
	f.user = user
	h.ID = "10000000-0000-4000-8000-000000000001"
	f.items = append(f.items, habit.Tracking{Habit: h})
	return h, nil
}

func (f *fakeHabits) Update(_ context.Context, user, date string, edit habit.Habit) error {
	f.user, f.date, f.edited = user, date, edit
	return f.setError
}

func (f *fakeHabits) Archive(_ context.Context, user, id, date string) error {
	f.user, f.lifecycleID, f.date = user, id, date
	return f.setError
}

func (f *fakeHabits) Unarchive(_ context.Context, user, id, date string) error {
	f.user, f.lifecycleID, f.date = user, id, date
	return f.setError
}

func TestArchivedHabitRoutes(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	const archivePath = "/api/v1/habits/" + id + "/archive"
	const listPath = "/api/v1/habits/archived"
	_, spec := loadSpec(t)
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
	auth := map[string]string{"Authorization": bearerGood}
	if rec := do(h, http.MethodGet, listPath, "", "", nil, nil); rec.Code != 401 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if rec := do(h, method, archivePath, "", "", nil, nil); rec.Code != 401 {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
	for _, tc := range []struct {
		method, path string
		status       int
		repoError    error
	}{
		{http.MethodGet, listPath, 200, nil},
		{http.MethodPut, archivePath, 204, nil},
		{http.MethodPut, archivePath, 404, habit.ErrNotFound},
		{http.MethodDelete, archivePath, 204, nil},
		{http.MethodDelete, archivePath, 404, habit.ErrNotFound},
	} {
		repo.user, repo.lifecycleID, repo.setError = "", "", tc.repoError
		req := httptest.NewRequest(tc.method, tc.path, nil)
		route, params, err := spec.FindRoute(req)
		if err != nil {
			t.Fatal(err)
		}
		rec := do(h, tc.method, tc.path, "", "", nil, auth)
		if rec.Code != tc.status || repo.user != "user-1" {
			t.Fatal(rec.Code, rec.Body.String(), repo.user)
		}
		if tc.method == http.MethodGet && !repo.archived {
			t.Fatal("no pidió los hábitos archivados")
		}
		if tc.method != http.MethodGet && repo.lifecycleID != id {
			t.Fatal(repo.lifecycleID)
		}
		if tc.method == http.MethodPut && repo.date != "2028-04-30" {
			t.Fatal(repo.date)
		}
		output := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, Route: route, PathParams: params},
			Status:                 rec.Code, Header: rec.Header(),
		}
		output.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(req.Context(), output); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fakeHabits) Delete(_ context.Context, user, id string) error {
	f.user, f.lifecycleID = user, id
	return f.setError
}

func TestDeleteHabitRoute(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	const path = "/api/v1/habits/" + id
	_, spec := loadSpec(t)
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, nil)}))
	for _, tc := range []struct {
		name, url string
		auth      map[string]string
		repoError error
		status    int
		called    bool
	}{
		{"sin sesión", path, nil, nil, 401, false},
		{"ID inválido", "/api/v1/habits/invalido", map[string]string{"Authorization": bearerGood}, nil, 404, false},
		{"ajeno o inexistente", path, map[string]string{"Authorization": bearerGood}, habit.ErrNotFound, 404, true},
		{"error de persistencia", path, map[string]string{"Authorization": bearerGood}, errors.New("db"), 500, true},
		{"propio", path, map[string]string{"Authorization": bearerGood}, nil, 204, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo.user, repo.lifecycleID, repo.setError = "", "", tc.repoError
			req := httptest.NewRequest(http.MethodDelete, tc.url+"?user_id=otra-cuenta", nil)
			route, params, err := spec.FindRoute(req)
			if err != nil {
				t.Fatal(err)
			}
			rec := do(h, http.MethodDelete, req.URL.String(), "", "", nil, tc.auth)
			if rec.Code != tc.status || tc.status == 404 && !strings.Contains(rec.Body.String(), "habit-not-found") {
				t.Fatal(rec.Code, rec.Body.String())
			}
			if tc.called && (repo.user != "user-1" || repo.lifecycleID != id) || !tc.called && repo.user != "" {
				t.Fatal(repo.user, repo.lifecycleID)
			}
			output := &openapi3filter.ResponseValidationInput{
				RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, Route: route, PathParams: params},
				Status:                 rec.Code, Header: rec.Header(),
			}
			output.SetBodyBytes(rec.Body.Bytes())
			if err := openapi3filter.ValidateResponse(req.Context(), output); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUpdateHabitRoute(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	const path = "/api/v1/habits/" + id
	const body = `{"name":" Leer más ","frequency":"monthly","goal_days":12}`
	_, spec := loadSpec(t)
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
	if rec := do(h, http.MethodPut, path, validJSON, body, nil, nil); rec.Code != 401 || repo.user != "" {
		t.Fatal(rec.Code, repo.user)
	}
	req := httptest.NewRequest(http.MethodPut, path, nil)
	route, params, err := spec.FindRoute(req)
	if err != nil {
		t.Fatal(err)
	}
	auth := map[string]string{"Authorization": bearerGood}
	for _, tc := range []struct {
		path, body, code string
		status           int
		err              error
	}{
		{path, body, "", 204, nil},
		{path, body, "habit-not-found", 404, habit.ErrNotFound},
		{"/api/v1/habits/invalido", body, "habit-not-found", 404, nil},
		{path, `{"name":" ","frequency":"daily","goal_days":1.5}`, "validation-error", 422, nil},
		{path, `{"name":"Leer","frequency":"weekly","goal_days":8}`, "validation-error", 422, nil},
		{path, `{"name":"Leer","frequency":"weekly","goal_days":3,"user_id":"otro"}`, "bad-request", 400, nil},
	} {
		repo.user, repo.edited, repo.setError = "", habit.Habit{}, tc.err
		rec := do(h, http.MethodPut, tc.path+"?user_id=otra-cuenta", validJSON, tc.body, nil, auth)
		if rec.Code != tc.status || (tc.code != "" && !strings.Contains(rec.Body.String(), tc.code)) {
			t.Fatal(tc, rec.Code, rec.Body.String())
		}
		if tc.path == path && tc.body == body {
			want := habit.Habit{ID: id, Name: "Leer más", Frequency: habit.Monthly, GoalDays: 12}
			if repo.user != "user-1" || repo.date != "2028-04-30" || repo.edited != want {
				t.Fatal(repo.user, repo.date, repo.edited)
			}
		} else if repo.user != "" {
			t.Fatal(repo.user)
		}
		output := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, Route: route, PathParams: params},
			Status:                 rec.Code, Header: rec.Header(),
		}
		output.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(req.Context(), output); err != nil {
			t.Fatal(err)
		}
	}
}

// El cuerpo del PUT reemplaza el peso: ausente o nulo lo quita (want 0 significa sin peso).
func TestUpdateHabitWeight(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	const path = "/api/v1/habits/" + id
	const base = `{"name":"Leer","frequency":"monthly","goal_days":12`
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
	auth := map[string]string{"Authorization": bearerGood}
	for _, tc := range []struct {
		body string
		want int
	}{
		{base + `,"weight":7}`, 7},
		{base + `,"weight":1}`, 1},
		{base + `,"weight":100}`, 100},
		{base + `,"weight":null}`, 0},
		{base + `}`, 0},
	} {
		repo.user, repo.edited = "", habit.Habit{}
		if rec := do(h, http.MethodPut, path, validJSON, tc.body, nil, auth); rec.Code != 204 {
			t.Fatal(tc.body, rec.Code, rec.Body.String())
		}
		if got := repo.edited.Weight; (got == nil) != (tc.want == 0) || got != nil && *got != tc.want {
			t.Fatal(tc.body, got)
		}
	}
	for _, weight := range []string{`0`, `101`, `-3`, `1.5`, `"mucho"`} {
		repo.user, repo.edited = "", habit.Habit{}
		body := base + `,"weight":` + weight + `}`
		rec := do(h, http.MethodPut, path, validJSON, body, nil, auth)
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), `"field":"weight"`) || repo.user != "" {
			t.Fatal(body, rec.Code, rec.Body.String())
		}
	}
}

// El cuerpo del PUT reemplaza el emoji: ausente, nulo o vacío lo quita.
func TestUpdateHabitEmoji(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	const path = "/api/v1/habits/" + id
	const base = `{"name":"Leer","frequency":"monthly","goal_days":12`
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
	auth := map[string]string{"Authorization": bearerGood}
	for _, tc := range []struct {
		body string
		want *string
	}{
		{base + `,"emoji":"📚"}`, strPtr("📚")},
		{base + `,"emoji":" 📚 "}`, strPtr("📚")},
		{base + `,"emoji":"\u2764"}`, strPtr("\u2764\ufe0f")},
		{base + `,"emoji":null}`, nil},
		{base + `,"emoji":""}`, nil},
		{base + `}`, nil},
	} {
		repo.user, repo.edited = "", habit.Habit{}
		if rec := do(h, http.MethodPut, path, validJSON, tc.body, nil, auth); rec.Code != 204 {
			t.Fatal(tc.body, rec.Code, rec.Body.String())
		}
		if got := repo.edited.Emoji; (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Fatal(tc.body, got)
		}
	}
	for _, emoji := range []string{`"🏃🏃"`, `"ab"`, `"✓"`, `5`, `["🏃"]`} {
		repo.user, repo.edited = "", habit.Habit{}
		body := base + `,"emoji":` + emoji + `}`
		rec := do(h, http.MethodPut, path, validJSON, body, nil, auth)
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), `"field":"emoji"`) || repo.user != "" {
			t.Fatal(body, rec.Code, rec.Body.String())
		}
	}
}

// El cuerpo del PUT reemplaza la hora de aviso: ausente, nula o vacía la quita.
func TestUpdateHabitReminderTime(t *testing.T) {
	const path = "/api/v1/habits/10000000-0000-4000-8000-000000000001"
	const base = `{"name":"Leer","frequency":"monthly","goal_days":12`
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
	auth := map[string]string{"Authorization": bearerGood}
	for _, tc := range []struct {
		body string
		want *string
	}{
		{base + `,"reminder_time":"07:30"}`, strPtr("07:30")},
		{base + `,"reminder_time":null}`, nil},
		{base + `,"reminder_time":""}`, nil},
		{base + `}`, nil},
	} {
		repo.user, repo.edited = "", habit.Habit{}
		if rec := do(h, http.MethodPut, path, validJSON, tc.body, nil, auth); rec.Code != 204 {
			t.Fatal(tc.body, rec.Code, rec.Body.String())
		}
		if got := repo.edited.ReminderTime; (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Fatal(tc.body, got)
		}
	}
	for _, at := range []string{`"24:00"`, `"9:05"`, `"09:05:00"`, `"ab"`, `930`, `["09:00"]`} {
		repo.user, repo.edited = "", habit.Habit{}
		body := base + `,"reminder_time":` + at + `}`
		rec := do(h, http.MethodPut, path, validJSON, body, nil, auth)
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), `"field":"reminder_time"`) || repo.user != "" {
			t.Fatal(body, rec.Code, rec.Body.String())
		}
	}
}

func TestHabitProgressRoute(t *testing.T) {
	const path = "/api/v1/habits/10000000-0000-4000-8000-000000000001/progress"
	_, spec := loadSpec(t)
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
	if rec := do(h, http.MethodGet, path, "", "", nil, nil); rec.Code != 401 || repo.user != "" {
		t.Fatal(rec.Code, repo.user)
	}
	auth := map[string]string{"Authorization": bearerGood}
	for _, url := range []string{"/api/v1/habits/invalido/progress", "/api/v1/habits/10000000-0000-4000-8000-000000000002/progress"} {
		rec := do(h, http.MethodGet, url, "", "", nil, auth)
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), "habit-not-found") {
			t.Fatal(url, rec.Code, rec.Body.String())
		}
	}
	rec := do(h, http.MethodGet, path+"?user_id=otra-cuenta", "", "", nil, auth)
	if rec.Code != 200 || repo.user != "user-1" || repo.date != "2028-04-30" {
		t.Fatal(rec.Code, repo.user, repo.date, rec.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	route, params, err := spec.FindRoute(req)
	if err != nil {
		t.Fatal(err)
	}
	output := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, Route: route, PathParams: params},
		Status:                 rec.Code, Header: rec.Header(),
	}
	output.SetBodyBytes(rec.Body.Bytes())
	if err := openapi3filter.ValidateResponse(req.Context(), output); err != nil {
		t.Fatal(err)
	}
	var progress struct {
		HasRecords bool              `json:"has_records"`
		Streak     habitStreakBody   `json:"streak"`
		Weekly     []habitPeriodBody `json:"weekly"`
		Monthly    []habitPeriodBody `json:"monthly"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &progress); err != nil {
		t.Fatal(err)
	}
	week, month := progress.Weekly[5], progress.Monthly[5]
	if !progress.HasRecords || progress.Streak != (habitStreakBody{4, 6, true}) || !week.InProgress || week.StartsOn != "2028-04-24" || week.CompletedDays != 2 ||
		week.GoalDays == nil || *week.GoalDays != 3 || !month.InProgress || month.CompletedDays != 5 || month.GoalDays != nil {
		t.Fatal(rec.Body.String())
	}
}

func TestSetHabitToday(t *testing.T) {
	const path = "/api/v1/habits/10000000-0000-4000-8000-000000000001/today"
	_, spec := loadSpec(t)
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
	auth := map[string]string{"Authorization": bearerGood}
	if rec := do(h, http.MethodPut, path, validJSON, "{}", nil, nil); rec.Code != 401 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	req := httptest.NewRequest(http.MethodPut, path, nil)
	route, params, err := spec.FindRoute(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, body, code string
		status           int
		write            bool
		err              error
	}{
		{path, `{"date":"2028-04-30","completed":true}`, "", 204, true, nil},
		{path, `{"date":"2028-04-30","completed":false}`, "", 204, true, nil},
		{path, `{"date":"2028-05-01","completed":false}`, "habit-day-changed", 409, false, nil},
		{path, `{"date":"2028-02-30","completed":null}`, "validation-error", 422, false, nil},
		{path, `{"date":"2028-04-30","completed":false,"user_id":"otro"}`, "bad-request", 400, false, nil},
		{"/api/v1/habits/invalido/today", `{}`, "habit-not-found", 404, false, nil},
		{path, `{"date":"2028-04-30","completed":false}`, "habit-not-found", 404, true, habit.ErrNotFound},
	} {
		repo.user, repo.date, repo.completed, repo.setError = "", "", nil, tc.err
		rec := do(h, http.MethodPut, tc.path+"?user_id=otra-cuenta", validJSON, tc.body, nil, auth)
		if rec.Code != tc.status || (tc.code != "" && !strings.Contains(rec.Body.String(), tc.code)) {
			t.Fatal(tc, rec.Code, rec.Body.String())
		}
		if tc.write {
			if repo.date != "2028-04-30" || repo.user != "user-1" || repo.completed == nil || *repo.completed != strings.Contains(tc.body, "true") {
				t.Fatal(tc, repo)
			}
		} else if repo.user != "" {
			t.Fatal(tc, repo)
		}
		output := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, Route: route, PathParams: params},
			Status:                 rec.Code, Header: rec.Header(),
		}
		output.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(req.Context(), output); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHabitRoutes(t *testing.T) {
	const path = "/api/v1/habits"
	_, spec := loadSpec(t)
	repo := &fakeHabits{}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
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
		{"GET", "", 200, []string{`"habits":[]`, `"date":"2028-04-30"`}},
		{"POST", `{"name":"  Caminar ","frequency":"weekly","goal_days":3}`, 201, []string{`"name":"Caminar"`, `"frequency":"weekly"`, `"goal_days":3`}},
		{"POST", `{"name":"Leer","frequency":"monthly","goal_days":31}`, 201, []string{`"goal_days":31`}},
		{"POST", `{"name":"Caminar","frequency":"weekly","goal_days":8}`, 422, []string{`"field":"goal_days"`, "1 a 7"}},
		{"POST", `{"name":"Leer","frequency":"monthly","goal_days":32}`, 422, []string{`"field":"goal_days"`, "1 a 31"}},
		{"POST", `{"name":"Leer","frequency":"monthly","goal_days":2.5}`, 422, []string{`"field":"goal_days"`}},
		{"POST", `{"name":"  ","frequency":"daily"}`, 422, []string{`"field":"name"`, `"field":"frequency"`, `"field":"goal_days"`}},
		{"POST", `{"name":"Ajeno","frequency":"weekly","goal_days":1,"user_id":"otro"}`, 400, nil},
		{"POST", `{"name":"Pesado","frequency":"weekly","goal_days":2,"weight":50}`, 201, []string{`"weight":50`}},
		{"POST", `{"name":"Liviano","frequency":"weekly","goal_days":2,"weight":null}`, 201, []string{`"weight":null`}},
		{"POST", `{"name":"Liviano","frequency":"weekly","goal_days":2,"weight":0}`, 422, []string{`"field":"weight"`, "1 a 100"}},
		{"POST", `{"name":"Liviano","frequency":"weekly","goal_days":2,"weight":101}`, 422, []string{`"field":"weight"`}},
		{"POST", `{"name":"Liviano","frequency":"weekly","goal_days":2,"weight":1.5}`, 422, []string{`"field":"weight"`}},
		{"POST", `{"name":"Con emoji","frequency":"weekly","goal_days":2,"emoji":"🏃"}`, 201, []string{`"emoji":"🏃"`}},
		{"POST", `{"name":"Sin emoji","frequency":"weekly","goal_days":2,"emoji":null}`, 201, []string{`"emoji":null`}},
		{"POST", `{"name":"Vacío","frequency":"weekly","goal_days":2,"emoji":""}`, 201, []string{`"emoji":null`}},
		{"POST", `{"name":"Dos","frequency":"weekly","goal_days":2,"emoji":"🏃🏃"}`, 422, []string{`"field":"emoji"`, "un solo emoji"}},
		{"POST", `{"name":"Texto","frequency":"weekly","goal_days":2,"emoji":"ab"}`, 422, []string{`"field":"emoji"`}},
		{"POST", `{"name":"Símbolo","frequency":"weekly","goal_days":2,"emoji":"✓"}`, 422, []string{`"field":"emoji"`}},
		{"POST", `{"name":"Canónico","frequency":"weekly","goal_days":2,"emoji":"\u2764"}`, 201, []string{"\"emoji\":\"\u2764\ufe0f\""}},
		{"POST", `{"name":"Número","frequency":"weekly","goal_days":2,"emoji":5}`, 422, []string{`"field":"emoji"`}},
		{"POST", `{"name":"Con hora","frequency":"weekly","goal_days":2,"reminder_time":"21:05"}`, 201, []string{`"reminder_time":"21:05"`}},
		{"POST", `{"name":"Sin hora","frequency":"weekly","goal_days":2}`, 201, []string{`"reminder_time":null`}},
		{"POST", `{"name":"Mala hora","frequency":"weekly","goal_days":2,"reminder_time":"25:00"}`, 422, []string{`"field":"reminder_time"`, "00:00 a 23:59"}},
		{"GET", "", 200, []string{`"name":"Caminar"`, `"name":"Leer"`, `"completed_today":false`, `"completed_days":0`, `"next_goal":{"starts_on":"2028-05-01","frequency":"weekly","goal_days":4}`, `"weight":50`, `"emoji":"🏃"`, `"reminder_time":"21:05"`}},
	} {
		repo.user = ""
		if tc.method == http.MethodGet && len(repo.items) > 0 {
			repo.items[0].NextGoal = &habit.GoalChange{StartsOn: "2028-05-01", Frequency: habit.Weekly, GoalDays: 4}
		}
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

func TestHabitListSuggestion(t *testing.T) {
	repo := &fakeHabits{items: []habit.Tracking{
		{Habit: habit.Habit{ID: "10000000-0000-4000-8000-000000000001", Name: "Caminar", Frequency: habit.Weekly, GoalDays: 3}, Suggestion: &habit.Suggestion{CompletedDays: 4, ExpectedDays: 12}},
		{Habit: habit.Habit{ID: "10000000-0000-4000-8000-000000000002", Name: "Leer", Frequency: habit.Monthly, GoalDays: 5}},
	}}
	h := NewRouter(testDeps(RouterDeps{Habits: habitapp.NewService(repo, monthlyClock{time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})}))
	rec := do(h, http.MethodGet, "/api/v1/habits", validJSON, "", nil, map[string]string{"Authorization": bearerGood})
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `"suggestion":{"completed_days":4,"expected_days":12}`) || strings.Count(body, `"suggestion"`) != 1 {
		t.Fatal(rec.Code, body)
	}
}
