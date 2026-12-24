package reading

import (
	"errors"
	"testing"
)

func TestPlaceValidate(t *testing.T) {
	id, empty := "id", ""
	for _, tc := range []struct {
		place Place
		want  error
	}{
		{Place{Type: PlaceUnfiled}, nil},
		{Place{Type: PlaceArchive}, nil},
		{Place{Type: PlaceProject, ID: &id}, nil},
		{Place{Type: PlaceArea, ID: &id}, nil},
		{Place{Type: PlaceResource, ID: &id}, nil},
		{Place{Type: PlaceProject}, ErrPlaceID},
		{Place{Type: PlaceArea, ID: &empty}, ErrPlaceID},
		{Place{Type: PlaceUnfiled, ID: &id}, ErrPlaceID},
		{Place{Type: PlaceArchive, ID: &empty}, ErrPlaceID},
		{Place{}, ErrPlaceType},
		{Place{Type: "otro", ID: &id}, ErrPlaceType},
	} {
		if err := tc.place.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v, want %v", tc.place, err, tc.want)
		}
	}
}
