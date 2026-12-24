package resource

import (
	"errors"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name        string
		description string
		want        error
	}{
		{"", "", ErrName},
		{" \t ", "", ErrName},
		{"\t", "", ErrName},
		{"\u00a0\u00a0", "", ErrName},
		{"\u3000", "", ErrName},
		{strings.Repeat("á", 61), "", ErrName},
		{"Cocina\x00", "", ErrName},
		{"Cocina", strings.Repeat("á", 501), ErrDescription},
		{"Cocina", "nota\x00", ErrDescription},
	} {
		if _, err := (Resource{Name: tc.name, Description: tc.description}).Validate(); !errors.Is(err, tc.want) {
			t.Fatal(tc, err)
		}
	}
}

func TestValidateTrimsAndAcceptsLimits(t *testing.T) {
	name := strings.Repeat("á", 60)
	desc := "uno\n" + strings.Repeat("á", 496)
	r, err := (Resource{ID: "id", Name: " " + name + " ", Description: "  " + desc + "\n", Archived: true}).Validate()
	if err != nil || r.Name != name || r.Description != desc || r.ID != "id" || !r.Archived {
		t.Fatal(r, err)
	}
	if r, err := (Resource{Name: "Cocina"}).Validate(); err != nil || r.Description != "" {
		t.Fatal(r, err)
	}
}
