package resource

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/resource"
)

type fakeRepo struct {
	saved resource.Resource
	calls []string
	err   error
}

func (f *fakeRepo) List(context.Context, string) ([]resource.Resource, error) {
	f.calls = append(f.calls, "list")
	return []resource.Resource{f.saved}, nil
}
func (f *fakeRepo) Save(_ context.Context, _ string, r resource.Resource) (resource.Resource, error) {
	f.saved = r
	return r, nil
}
func (f *fakeRepo) Delete(_ context.Context, _, id string) error {
	f.calls = append(f.calls, "delete "+id)
	return f.err
}
func (f *fakeRepo) Archive(_ context.Context, _, id string) error {
	f.calls = append(f.calls, "archive "+id)
	return f.err
}
func (f *fakeRepo) Unarchive(_ context.Context, _, id string) error {
	f.calls = append(f.calls, "unarchive "+id)
	return f.err
}

func TestSaveValidates(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	for _, tc := range []struct {
		name, description string
		want              error
	}{
		{" ", "", resource.ErrName},
		{"Cocina", strings.Repeat("a", 501), resource.ErrDescription},
	} {
		if _, err := svc.Save(ctx, "u", resource.Resource{Name: tc.name, Description: tc.description}); !errors.Is(err, tc.want) || repo.saved.Name != "" {
			t.Fatal(err, repo.saved)
		}
	}
	saved, err := svc.Save(ctx, "u", resource.Resource{ID: "id", Name: " Cocina ", Description: " Sartenes\n", Archived: true})
	if err != nil || saved.Name != "Cocina" || saved.Description != "Sartenes" || saved.ID != "id" || repo.saved != saved {
		t.Fatal(saved, err)
	}
}

func TestListArchiveDelete(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	if list, err := svc.List(ctx, "u"); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	if err := svc.Archive(ctx, "u", "a"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Unarchive(ctx, "u", "a"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, "u", "a"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"list", "archive a", "unarchive a", "delete a"}; !reflect.DeepEqual(repo.calls, want) {
		t.Fatal(repo.calls)
	}
	repo.err = resource.ErrNotFound
	for _, op := range []func(context.Context, string, string) error{svc.Archive, svc.Unarchive, svc.Delete} {
		if err := op(ctx, "u", "b"); !errors.Is(err, resource.ErrNotFound) {
			t.Fatal(err)
		}
	}
}
