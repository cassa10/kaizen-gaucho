package area

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	for _, a := range []Area{
		{Name: strings.Repeat("á", 61), Color: "red"},
		{Name: "a\x00", Color: "red"},
		{Name: "Salud", Color: ""},
		{Name: "Familia", Color: "green", Emoji: "👨‍👩‍👧‍👦❤️"},
	} {
		if _, err := a.Validate(); err == nil {
			t.Fatal(a)
		}
	}
	for _, emoji := range Emojis {
		name := strings.Repeat("á", 60)
		a, err := (Area{Name: " " + name + " ", Color: "red", Emoji: emoji}).Validate()
		if err != nil || a.Name != name || a.Emoji != emoji {
			t.Fatal(a, err)
		}
	}
}
