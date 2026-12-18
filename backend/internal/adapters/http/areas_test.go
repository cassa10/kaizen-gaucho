package http

import (
	"context"
	"strings"
	"testing"

	app "github.com/cassa10/kaizen-gaucho/backend/internal/app/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
)

type fakeAreas struct{ user string }

func (f *fakeAreas) List(_ context.Context, user string) ([]area.Area, error) {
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

func TestAreaRoutes(t *testing.T) {
	const path = "/api/v1/areas"
	const item = path + "/" + kanbanSegmentID
	for _, tc := range []struct {
		method, url, body string
		status            int
		want              string
	}{
		{"GET", path + "/emojis", "", 200, "🇦🇷"},
		{"GET", path, "", 200, `"areas":[]`},
		{"POST", path, `{"name":"Pareja","color":"red","emoji":"❤️"}`, 201, `"emoji":"❤️"`},
		{"PUT", item, `{"name":"Salud","color":"green"}`, 200, `"emoji":""`},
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
