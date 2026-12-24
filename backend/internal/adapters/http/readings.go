package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/go-chi/chi/v5"
)

type readingBody struct {
	ID     string         `json:"id"`
	Title  string         `json:"title"`
	URL    string         `json:"url"`
	Author string         `json:"author"`
	Status reading.Status `json:"status"`
	Rating *int           `json:"rating"`
}

// readingInput es el cuerpo del alta: estado y puntaje son campos desconocidos hasta editar.
type readingInput struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Author string `json:"author"`
}

type noteBody struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Author  string `json:"author"`
	Comment string `json:"comment"`
	Rating  *int   `json:"rating"`

	Place   placeBody `json:"place"`
	Pending bool      `json:"pending"`
}

type placeBody struct {
	Type reading.PlaceType `json:"type"`
	ID   *string           `json:"id"`
	Name *string           `json:"name"`
}

func toNoteBody(n reading.Note) noteBody {
	return noteBody{ID: n.ID, Title: n.Title, URL: n.URL, Author: n.Author, Comment: n.Comment, Rating: n.Rating, Place: placeBody(n.Place), Pending: n.Pending}
}

type noteInput struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Author  string `json:"author"`
	Comment string `json:"comment"`
}

func registerReadings(mux chi.Router, logger *slog.Logger, svc inbound.Readings, creations Creations) {
	const path = "/api/v1/readings"
	fail := func(w http.ResponseWriter, r *http.Request, err error) {
		switch {
		case errors.Is(err, reading.ErrNotFound):
			writeProblem(w, r, http.StatusNotFound, "reading-not-found", "La lectura no existe.")
		case errors.Is(err, reading.ErrTitle):
			writeValidation(w, r, []fieldError{{Field: "title", Message: "Escribí entre 1 y 200 caracteres, sin caracteres NUL."}})
		case errors.Is(err, reading.ErrURL):
			writeValidation(w, r, []fieldError{{Field: "url", Message: "El enlace tiene que empezar con http:// o https://, tener un sitio y no pasar de 2048 caracteres."}})
		case errors.Is(err, reading.ErrAuthor):
			writeValidation(w, r, []fieldError{{Field: "author", Message: "El autor admite hasta 100 caracteres, sin caracteres NUL."}})
		case errors.Is(err, reading.ErrStatus):
			writeValidation(w, r, []fieldError{{Field: "status", Message: "Elegí sin empezar, en curso o leída."}})
		case errors.Is(err, reading.ErrRating):
			writeValidation(w, r, []fieldError{{Field: "rating", Message: "El puntaje va de 1 a 5."}})
		case errors.Is(err, reading.ErrNoteNotFound):
			writeProblem(w, r, http.StatusNotFound, "note-not-found", "La nota no existe.")
		case errors.Is(err, reading.ErrComment):
			writeValidation(w, r, []fieldError{{Field: "comment", Message: "El comentario admite hasta 500 caracteres, sin caracteres NUL."}})
		case errors.Is(err, reading.ErrPlaceType):
			writeValidation(w, r, []fieldError{{Field: "type", Message: "Elegí sin clasificar, proyecto, área, recurso o archivo."}})
		case errors.Is(err, reading.ErrPlaceID):
			writeValidation(w, r, []fieldError{{Field: "id", Message: "Ese lugar no está disponible. Elegí otro."}})
		default:
			errorWriter{logger: logger}.fail(w, r, err)
		}
	}
	save := func(w http.ResponseWriter, r *http.Request, status int, item reading.Reading) {
		saved, err := svc.Save(r.Context(), userIDFrom(r.Context()), item)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, status, readingBody(saved))
	}
	mux.Get(path, func(w http.ResponseWriter, r *http.Request) {
		list, err := svc.List(r.Context(), userIDFrom(r.Context()))
		if err != nil {
			fail(w, r, err)
			return
		}
		body := make([]readingBody, len(list))
		for i, item := range list {
			body[i] = readingBody(item)
		}
		writeJSON(w, http.StatusOK, struct {
			Readings []readingBody `json:"readings"`
		}{body})
	})
	mux.With(idempotent(creations)).Post(path, func(w http.ResponseWriter, r *http.Request) {
		var in readingInput
		if !readJSONBody(w, r, &in) {
			return
		}
		save(w, r, http.StatusCreated, reading.Reading{Title: in.Title, URL: in.URL, Author: in.Author})
	})
	mux.Put(path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			readingInput
			Status reading.Status `json:"status"`
			Rating *int           `json:"rating"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, reading.ErrNotFound)
			return
		}
		save(w, r, http.StatusOK, reading.Reading{ID: id, Title: in.Title, URL: in.URL, Author: in.Author, Status: in.Status, Rating: in.Rating})
	})
	mux.Delete(path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, reading.ErrNotFound)
			return
		}
		if err := svc.Delete(r.Context(), userIDFrom(r.Context()), id); err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	const notesPath = "/api/v1/notes"
	// En las notas el campo author se presenta como «Fuente».
	noteFail := func(w http.ResponseWriter, r *http.Request, err error) {
		if errors.Is(err, reading.ErrAuthor) {
			writeValidation(w, r, []fieldError{{Field: "author", Message: "La fuente admite hasta 100 caracteres, sin caracteres NUL."}})
			return
		}
		fail(w, r, err)
	}
	saveNote := func(w http.ResponseWriter, r *http.Request, status int, item reading.Note) {
		saved, err := svc.SaveNote(r.Context(), userIDFrom(r.Context()), item)
		if err != nil {
			noteFail(w, r, err)
			return
		}
		writeJSON(w, status, toNoteBody(saved))
	}
	mux.Post(path+"/{id}/note", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Comment string `json:"comment"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, reading.ErrNotFound)
			return
		}
		note, err := svc.Convert(r.Context(), userIDFrom(r.Context()), id, in.Comment)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, toNoteBody(note))
	})
	mux.Get(notesPath, func(w http.ResponseWriter, r *http.Request) {
		list, err := svc.ListNotes(r.Context(), userIDFrom(r.Context()))
		if err != nil {
			fail(w, r, err)
			return
		}
		body := make([]noteBody, len(list))
		for i, item := range list {
			body[i] = toNoteBody(item)
		}
		writeJSON(w, http.StatusOK, struct {
			Notes []noteBody `json:"notes"`
		}{body})
	})
	mux.With(idempotent(creations)).Post(notesPath, func(w http.ResponseWriter, r *http.Request) {
		var in noteInput
		if !readJSONBody(w, r, &in) {
			return
		}
		saveNote(w, r, http.StatusCreated, reading.Note{Title: in.Title, URL: in.URL, Author: in.Author, Comment: in.Comment})
	})
	mux.Put(notesPath+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in noteInput
		if !readJSONBody(w, r, &in) {
			return
		}
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, reading.ErrNoteNotFound)
			return
		}
		saveNote(w, r, http.StatusOK, reading.Note{ID: id, Title: in.Title, URL: in.URL, Author: in.Author, Comment: in.Comment})
	})
	mux.Put(notesPath+"/{id}/place", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Type reading.PlaceType `json:"type"`
			ID   *string           `json:"id"`
		}
		if !readJSONBody(w, r, &in) {
			return
		}
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, reading.ErrNoteNotFound)
			return
		}
		if in.ID != nil {
			// Un id que no es uuid queda vacío: el dominio lo rechaza después de mirar el tipo.
			target, _ := canonicalUUID(*in.ID)
			in.ID = &target
		}
		note, err := svc.PlaceNote(r.Context(), userIDFrom(r.Context()), id, reading.Place{Type: in.Type, ID: in.ID})
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, toNoteBody(note))
	})
	mux.Delete(notesPath+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := canonicalUUID(chi.URLParam(r, "id"))
		if !ok {
			fail(w, r, reading.ErrNoteNotFound)
			return
		}
		if err := svc.DeleteNote(r.Context(), userIDFrom(r.Context()), id); err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
