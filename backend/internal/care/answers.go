// @file answers.go
// @description GET and POST /api/care/answers/{token}: a contact (who never signs in) answers an ask from the links in an e-mail. No sign-in; the token is the credential, works once, and only its SHA-256 is stored.
// Used by: routes.go.
//
// The page shows the ask's text and nothing else about the household. The route is rate limited like invitations
// (server/middleware.go). An unknown, used or expired token is 404 whichever it is, so a guess learns nothing.
package care

import (
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/model"
)

func (s *Service) getAnswer(e *core.RequestEvent) error {
	link, err := s.linkByToken(e.Request.PathValue("token"))
	if err != nil {
		return fail(e, err)
	}
	ask, err := s.app.FindRecordById(tAsks, link.GetString("ask"))
	if err != nil {
		return notFound("Answer link")
	}
	name := ""
	if u, err := s.app.FindRecordById("users", ask.GetString("from")); err == nil {
		name = u.GetString("name")
	}
	answers := []string{}
	if ask.GetString("state") == model.AskAsked {
		answers = []string{"yes", "no"}
	}
	return e.JSON(http.StatusOK, map[string]any{"text": ask.GetString("text"), "from": map[string]any{"name": name}, "state": ask.GetString("state"), "answers": answers})
}

func (s *Service) postAnswer(e *core.RequestEvent) error {
	link, err := s.linkByToken(e.Request.PathValue("token"))
	if err != nil {
		return fail(e, err)
	}
	var body answerBody
	if err := e.BindBody(&body); err != nil || (body.Answer != "yes" && body.Answer != "no") {
		return badField("answer", `must be "yes" or "no"`)
	}
	if err := s.answer(e.Request.Context(), link.GetString("ask"), link.GetString("helper"), body.Answer); err != nil {
		return fail(e, err)
	}
	link.Set("usedAt", s.deps.Now().UTC().Format(time.RFC3339))
	if err := s.app.Save(link); err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"state": body.Answer})
}
