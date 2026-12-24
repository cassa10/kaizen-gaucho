package reading

import (
	"errors"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	rating := func(n int) *int { return &n }
	longURL := "https://a.com/" + strings.Repeat("a", 2048-len("https://a.com/"))
	ok := Reading{Title: "Nota", Status: StatusUnread}
	for _, tc := range []struct {
		edit func(*Reading)
		want error
	}{
		{func(r *Reading) {}, nil},
		{func(r *Reading) { r.Title = strings.Repeat("á", 200) }, nil},
		{func(r *Reading) { r.Title = " \u3000\t" }, ErrTitle},
		{func(r *Reading) { r.Title = strings.Repeat("á", 201) }, ErrTitle},
		{func(r *Reading) { r.Title = "a\x00" }, ErrTitle},
		{func(r *Reading) { r.Author = strings.Repeat("á", 100) }, nil},
		{func(r *Reading) { r.Author = strings.Repeat("á", 101) }, ErrAuthor},
		{func(r *Reading) { r.Author = "a\x00" }, ErrAuthor},
		{func(r *Reading) { r.URL = "  " }, nil},
		{func(r *Reading) { r.URL = "http://a.com" }, nil},
		{func(r *Reading) { r.URL = "HTTPS://a.com/x?y=1#z" }, nil},
		{func(r *Reading) { r.URL = longURL }, nil},
		{func(r *Reading) { r.URL = longURL + "a" }, ErrURL},
		{func(r *Reading) { r.URL = "javascript:alert(1)" }, ErrURL},
		{func(r *Reading) { r.URL = "data:text/html,hola" }, ErrURL},
		{func(r *Reading) { r.URL = "ftp://a.com" }, ErrURL},
		{func(r *Reading) { r.URL = "a.com" }, ErrURL},
		{func(r *Reading) { r.URL = "//a.com" }, ErrURL},
		{func(r *Reading) { r.URL = "https:a.com" }, ErrURL},
		{func(r *Reading) { r.URL = "http://:80" }, ErrURL},
		{func(r *Reading) { r.URL = "http://a b.com" }, ErrURL},
		{func(r *Reading) { r.URL = "http://a.com:99999" }, ErrURL},
		{func(r *Reading) { r.URL = "http://a.com:8080" }, nil},
		{func(r *Reading) { r.URL = "http://a.com/50%off" }, ErrURL},
		{func(r *Reading) { r.URL = "http://a.com/50%25?q=50%off" }, nil},
		{func(r *Reading) { r.URL = "http://a.com/\x00" }, ErrURL},
		{func(r *Reading) { r.Status = StatusReading }, nil},
		{func(r *Reading) { r.Status = StatusRead }, nil},
		{func(r *Reading) { r.Status = "" }, ErrStatus},
		{func(r *Reading) { r.Status = "otro" }, ErrStatus},
		{func(r *Reading) { r.Rating = rating(1) }, nil},
		{func(r *Reading) { r.Rating = rating(5) }, nil},
		{func(r *Reading) { r.Rating = rating(0) }, ErrRating},
		{func(r *Reading) { r.Rating = rating(6) }, ErrRating},
	} {
		in := ok
		tc.edit(&in)
		if _, err := in.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v, want %v", in, err, tc.want)
		}
	}
	got, err := Reading{Title: " Nota ", URL: " https://a.com\n", Author: " Ana ", Status: StatusRead}.Validate()
	if err != nil || got != (Reading{Title: "Nota", URL: "https://a.com", Author: "Ana", Status: StatusRead}) {
		t.Fatal(got, err)
	}
}
