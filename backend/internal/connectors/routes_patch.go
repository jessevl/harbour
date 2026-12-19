// @file routes_patch.go
// @description PATCH /api/connectors/{id}.
// Used by: routes.go.
package connectors

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func (h *handlers) patch(e *core.RequestEvent) error {
	_, rec, err := h.owned(e, false)
	if err != nil {
		return err
	}
	var in PatchInput
	if err := e.BindBody(&in); err != nil {
		return router.NewBadRequestError("Send the fields to change.", nil)
	}
	if err := h.reg.Patch(e.Request.Context(), rec.Id, in); err != nil {
		return apiError(e, err)
	}
	cur, err := h.reg.load(rec.Id)
	if err != nil {
		return apiError(e, err)
	}
	v, err := h.reg.Full(e.Request.Context(), cur)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, v)
}
