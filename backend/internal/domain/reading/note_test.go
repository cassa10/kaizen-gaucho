package reading

import (
	"errors"
	"strings"
	"testing"
)

func TestNoteValidate(t *testing.T) {
	for _, tc := range []struct {
		edit func(*Note)
		want error
	}{
		{func(n *Note) {}, nil},
		{func(n *Note) { n.Title = " " }, ErrTitle},
		{func(n *Note) { n.URL = "a.com" }, ErrURL},
		{func(n *Note) { n.Author = strings.Repeat("a", 101) }, ErrAuthor},
		{func(n *Note) { n.Comment = " " + strings.Repeat("á", 500) + "\n" }, nil},
		{func(n *Note) { n.Comment = strings.Repeat("á", 501) }, ErrComment},
		{func(n *Note) { n.Comment = "a\x00" }, ErrComment},
	} {
		in := Note{Title: "Nota"}
		tc.edit(&in)
		if _, err := in.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v, want %v", in, err, tc.want)
		}
	}
	got, err := Note{Title: " Nota ", URL: " https://a.com ", Author: " Ana ", Comment: "\n uno\ndos \t"}.Validate()
	if err != nil || got != (Note{Title: "Nota", URL: "https://a.com", Author: "Ana", Comment: "uno\ndos"}) {
		t.Fatal(got, err)
	}
}
