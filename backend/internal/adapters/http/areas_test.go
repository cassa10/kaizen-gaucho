package http

import (
	"context"
	"strings"
	"testing"

	app "github.com/cassa10/kaizen-gaucho/backend/internal/app/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
)

type fakeAreas struct{ user string }

func (f *fakeAreas) List(_ context.Context, user string) ([]area.Summary, error) {
	f.user = user
	return nil, nil
}
func (f *fakeAreas) Save(_ context.Context, user string, a area.Area) (area.Area, error) {
	f.user = user
	return a, nil
}
func (f *fakeAreas) Delete(_ context.Context, user, id string) error {
	f.user = user
	return area.ErrNotFound
}

func (f *fakeAreas) Rate(_ context.Context, user, _ string, v int) (area.Score, error) {
	f.user = user
	return area.Score{Value: v}, nil
}
func (f *fakeAreas) History(_ context.Context, user, _ string) ([]area.Score, error) {
	f.user = user
	return nil, nil
}
func (f *fakeAreas) DeleteScore(_ context.Context, user, id, scoreID string) error {
	f.user = user
	if id != kanbanSegmentID || scoreID != "10000000-0000-4000-8000-000000000001" {
		return area.ErrScoreNotFound
	}
	return nil
}
func TestAreaRoutes(t *testing.T) {
	const path = "/api/v1/areas"
	const item = path + "/" + kanbanSegmentID
	for _, tc := range []struct {
		method, url, body string
		status            int
		want              string
	}{
		{"DELETE", item + "/scores/10000000-0000-4000-8000-000000000001", "", 204, ""},
		{"DELETE", item + "/scores/20000000-0000-4000-8000-000000000001", "", 404, "area-score-not-found"},
		{"DELETE", item + "/scores/bad", "", 404, "area-score-not-found"},
		{"GET", item + "/scores", "", 200, "[]"},
		{"POST", item + "/scores", `{"score":10}`, 201, `"score":10`},
		{"POST", item + "/scores", `{"score":1}`, 201, `"scored_at"`},
		{"POST", item + "/scores", `{"score":0}`, 422, `"field":"score"`},
		{"POST", item + "/scores", `{"score":11}`, 422, `"field":"score"`},
		{"POST", item + "/scores", `{"score":2.5}`, 400, ""},
		{"GET", path + "/bad/scores", "", 404, "area-not-found"},
		{"GET", path + "/emojis", "", 200, "🇦🇷"},
		{"GET", path, "", 200, `"areas":[]`},
		{"POST", path, `{"name":"Pareja","color":"red","emoji":"❤️"}`, 201, `"emoji":"❤️"`},
		{"PUT", item, `{"name":"Salud","color":"green"}`, 200, `"emoji":""`},
		{"PUT", item, `{"name":"Salud","color":"green","priority":true}`, 200, `"priority":true`},
		{"DELETE", item, "", 404, "area-not-found"},
		{"POST", path, `{"segment_id":"otro"}`, 400, ""},
		{"POST", path, `{"name":"Salud","color":"green","emoji":"hola"}`, 422, `"field":"emoji"`},
		{"POST", path, `{"name":"Salud","color":"blue"}`, 422, `"field":"color"`},
		{"PUT", path + "/bad", `{}`, 404, "area-not-found"},
	} {
		repo := &fakeAreas{}
		h := NewRouter(testDeps(RouterDeps{Areas: app.NewService(repo)}))
		if rec := do(h, tc.method, tc.url, validJSON, tc.body, nil, nil); rec.Code != 401 || repo.user != "" {
			t.Fatal(rec.Code)
		}
		rec := do(h, tc.method, tc.url, validJSON, tc.body, nil, map[string]string{"Authorization": bearerGood})
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) || (repo.user != "" && repo.user != "user-1") {
			t.Fatal(tc, rec.Code, rec.Body.String(), repo.user)
		}
	}
}
