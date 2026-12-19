// @file routes.go
// @description The HTTP handlers of docs/api/contacts.md. Each starts with household.Require; a body is checked before the caller's rights, so an empty request is a 400 for everyone.
// Used by: internal/server (registerRoutes).
package contacts

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/visibility"
)

// RegisterRoutes binds the contacts endpoints.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/contacts/books", s.h(s.books_))
	r.POST("/api/contacts/folders", s.h(s.createFolder))
	r.PATCH("/api/contacts/folders/{id}", s.h(s.patchFolder))
	r.DELETE("/api/contacts/folders/{id}", s.h(s.deleteFolder))

	r.GET("/api/contacts/changes", s.h(s.changes))
	r.GET("/api/contacts/cards/{id}", s.h(s.getCard))
	r.GET("/api/contacts/cards/{id}/photo", s.h(s.photo))
	r.GET("/api/contacts/cards/{id}/with-us", s.h(s.withUs))
	r.POST("/api/contacts/cards", s.h(s.createCard))
	r.POST("/api/contacts/homes", s.h(s.createHome))
	r.PATCH("/api/contacts/cards/{id}", s.h(s.patchCard))
	r.POST("/api/contacts/cards/{id}/move", s.h(s.moveCard))
	r.DELETE("/api/contacts/cards/{id}", s.h(s.deleteCard))

	r.GET("/api/contacts/coming-up", s.h(s.comingUp))
	r.GET("/api/contacts/duplicates", s.h(s.duplicates))
	r.POST("/api/contacts/duplicates/dismiss", s.h(s.dismiss))
	r.POST("/api/contacts/merge", s.h(s.merge))
	r.POST("/api/contacts/parse", s.h(s.parse))
	r.POST("/api/contacts/import", s.h(s.importFile))
	r.GET("/api/contacts/export", s.h(s.export))
	r.GET("/api/contacts/me/card", s.h(s.myCard))

	for _, exit := range []string{
		"GET /api/contacts/changes", "GET /api/contacts/cards/{id}", "GET /api/contacts/export",
		"GET /api/contacts/books", "GET /api/contacts/coming-up", "GET /api/contacts/cards/{id}/with-us", "GET /api/contacts/duplicates",
		"POST /api/contacts/cards/{id}/move", "POST /api/contacts/merge", "PATCH /api/contacts/cards/{id}",
	} {
		visibility.Exit(exit)
	}
}

func (s *Service) h(fn func(e *core.RequestEvent, v visibility.Viewer) error) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		p, err := household.Require(e)
		if err != nil {
			return err
		}
		if err := fn(e, visibility.ViewerOf(p.Record())); err != nil {
			return fail(e, err)
		}
		return nil
	}
}

func bind(e *core.RequestEvent, into any) error {
	if err := e.BindBody(into); err != nil {
		return badFields("The request body is not readable.", map[string]string{"body": err.Error()})
	}
	return nil
}

func id(e *core.RequestEvent) string { return e.Request.PathValue("id") }

func (s *Service) books_(e *core.RequestEvent, v visibility.Viewer) error {
	out, err := s.Books(e.Request.Context(), v)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) createFolder(e *core.RequestEvent, v visibility.Viewer) error {
	var in FolderInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.CreateFolder(e.Request.Context(), v, in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) patchFolder(e *core.RequestEvent, v visibility.Viewer) error {
	var in FolderInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.PatchFolder(e.Request.Context(), v, id(e), in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) deleteFolder(e *core.RequestEvent, v visibility.Viewer) error {
	if err := s.DeleteFolder(e.Request.Context(), v, id(e)); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) changes(e *core.RequestEvent, v visibility.Viewer) error {
	q := e.Request.URL.Query()
	out, err := s.Changes(e.Request.Context(), v, q.Get("book"), q.Get("since"))
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) getCard(e *core.RequestEvent, v visibility.Viewer) error {
	out, err := s.Card(e.Request.Context(), v, id(e))
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) photo(e *core.RequestEvent, v visibility.Viewer) error {
	data, ct, err := s.Photo(e.Request.Context(), v, id(e))
	if err != nil {
		return err
	}
	e.Response.Header().Set("Content-Type", ct)
	e.Response.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	e.Response.Header().Set("Content-Disposition", `inline; filename="photo"`)
	e.Response.Header().Set("Cache-Control", "private, max-age=3600")
	_, err = e.Response.Write(data)
	return err
}

func (s *Service) withUs(e *core.RequestEvent, v visibility.Viewer) error {
	out, err := s.WithUs(e.Request.Context(), v, id(e))
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) createCard(e *core.RequestEvent, v visibility.Viewer) error {
	var in CreateCardInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.CreateCard(e.Request.Context(), v, in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) createHome(e *core.RequestEvent, v visibility.Viewer) error {
	var in CreateHomeInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.CreateHome(e.Request.Context(), v, in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) patchCard(e *core.RequestEvent, v visibility.Viewer) error {
	var in PatchCardInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.PatchCard(e.Request.Context(), v, id(e), in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) moveCard(e *core.RequestEvent, v visibility.Viewer) error {
	var in MoveInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.MoveCard(e.Request.Context(), v, id(e), in, e.Request.Header.Get("If-Match"))
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) deleteCard(e *core.RequestEvent, v visibility.Viewer) error {
	with := e.Request.URL.Query().Get("withMembers") == "true"
	if err := s.DeleteCard(e.Request.Context(), v, id(e), with, e.Request.Header.Get("If-Match")); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) comingUp(e *core.RequestEvent, v visibility.Viewer) error {
	weeks, _ := strconv.Atoi(e.Request.URL.Query().Get("weeks"))
	out, err := s.ComingUp(e.Request.Context(), v, weeks)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) duplicates(e *core.RequestEvent, v visibility.Viewer) error {
	out, err := s.Duplicates(e.Request.Context(), v)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) dismiss(e *core.RequestEvent, v visibility.Viewer) error {
	var in struct {
		Cards []string `json:"cards"`
	}
	if err := bind(e, &in); err != nil {
		return err
	}
	if err := s.Dismiss(e.Request.Context(), v, in.Cards); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) merge(e *core.RequestEvent, v visibility.Viewer) error {
	var in MergeInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.MergeCards(e.Request.Context(), v, in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) parse(e *core.RequestEvent, v visibility.Viewer) error {
	var in struct {
		Text string `json:"text"`
	}
	if err := bind(e, &in); err != nil {
		return err
	}
	ctx := ParseContext{Region: s.region()}
	if recs, err := household.People(s.app); err == nil {
		for _, p := range recs {
			ctx.People = append(ctx.People, ParsePerson{ID: p.Id, Name: p.GetString("name"), Role: p.GetString("role"), Group: p.GetString("schoolGroup")})
		}
	}
	res := Parse(in.Text, ctx)
	// Existing cards that share a key with the result.
	seen := map[string]bool{}
	keys := resultKeys(res, ctx.Region)
	books, _ := s.books(e.Request.Context(), v)
	for _, k := range keys {
		hits, err := s.store.ByKey(e.Request.Context(), k)
		if err != nil {
			continue
		}
		for _, h := range hits {
			for _, b := range books {
				if b.C.ID == h.Collection && !seen[h.Object] {
					seen[h.Object] = true
					res.Matches = append(res.Matches, h.Object)
				}
			}
		}
	}
	return e.JSON(http.StatusOK, res)
}

func (s *Service) importFile(e *core.RequestEvent, v visibility.Viewer) error {
	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, MaxImportBytes+(1<<20))
	if err := e.Request.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &reqError{Status: http.StatusRequestEntityTooLarge, Message: "The file is over 20 MiB."}
		}
		return badFields("Send the file as multipart form data.", map[string]string{"file": "multipart form data with a file"})
	}
	file, header, err := e.Request.FormFile("file")
	if err != nil {
		return badFields("Send a file.", map[string]string{"file": "required"})
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxImportBytes+1))
	if err != nil {
		return err
	}
	if len(data) > MaxImportBytes {
		return &reqError{Status: http.StatusRequestEntityTooLarge, Message: "The file is over 20 MiB."}
	}
	o := ImportOptions{Book: e.Request.FormValue("book"), Folder: e.Request.FormValue("folder"), OnDuplicate: e.Request.FormValue("onDuplicate"), User: v.User}
	if o.OnDuplicate == "" {
		o.OnDuplicate = "skip"
	}
	if o.OnDuplicate != "skip" && o.OnDuplicate != "add" && o.OnDuplicate != "merge" {
		return badFields("Unknown onDuplicate.", map[string]string{"onDuplicate": "skip, add or merge"})
	}
	ctx := e.Request.Context()
	if _, err := s.writableBook(ctx, v, o.Book); err != nil {
		return err
	}
	cards, err := SplitFile(header.Filename, data)
	if err != nil {
		return badFields(err.Error(), map[string]string{"file": err.Error()})
	}
	if len(cards) == 0 {
		return badFields("There are no cards in the file.", map[string]string{"file": "no cards found"})
	}
	if len(cards) <= ImmediateImport {
		res, err := s.RunImport(ctx, cards, o, nil)
		if err != nil {
			return err
		}
		return e.JSON(http.StatusOK, res)
	}
	job, err := s.StartImport(ctx, v, header.Filename, data, o, len(cards))
	if err != nil {
		return err
	}
	return e.JSON(http.StatusAccepted, map[string]any{"job": job})
}

func (s *Service) export(e *core.RequestEvent, v visibility.Viewer) error {
	q := e.Request.URL.Query()
	data, err := s.Export(e.Request.Context(), v, q.Get("book"), q.Get("folder"))
	if err != nil {
		return err
	}
	e.Response.Header().Set("Content-Type", "text/vcard; charset=utf-8")
	e.Response.Header().Set("Content-Disposition", `attachment; filename="contacts.vcf"`)
	_, err = e.Response.Write(data)
	return err
}

func (s *Service) myCard(e *core.RequestEvent, v visibility.Viewer) error {
	data, err := s.MyCard(e.Request.Context(), v)
	if err != nil {
		return err
	}
	e.Response.Header().Set("Content-Type", "text/vcard; charset=utf-8")
	_, err = e.Response.Write(data)
	return err
}
