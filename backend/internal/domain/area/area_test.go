package area

import (
	"strings"
	"testing"
)

func TestEmojiCatalog(t *testing.T) {
	count := 0
	for _, group := range EmojiGroups {
		for _, emoji := range group {
			count++
			a, err := (Area{Name: "Área", Color: "red", Emoji: emoji}).Validate()
			if err != nil || a.Emoji != emoji {
				t.Fatal(emoji, a, err)
			}
		}
	}
	if count != 3963 || len(EmojiGroups) != 9 {
		t.Fatal(count, len(EmojiGroups))
	}
	a, err := (Area{Name: "Pareja", Color: "red", Emoji: " ❤ "}).Validate()
	if err != nil || a.Emoji != "❤️" {
		t.Fatal(a, err)
	}
}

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
