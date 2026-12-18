package approval

import (
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"schoolaid/internal/platform/web"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/approval-requests", Right: "CASE_CHECK", Handle: h.list},
		{Method: "POST", Path: "/approval-requests/{id}/votes", Right: "CASE_CHECK", Handle: h.vote},
		{Method: "POST", Path: "/approval-requests/votes", Right: "CASE_CHECK", Handle: h.voteMany},
		{Method: "GET", Path: "/workflows", Right: "WORKFLOW_MANAGE", Handle: h.workflows},
		{Method: "PUT", Path: "/workflows/{action}", Right: "WORKFLOW_MANAGE", Handle: h.setApprovers},
	}
}

func (h *Handler) list(c echo.Context) error {
	var app *uuid.UUID
	if v := c.QueryParam("application"); v != "" {
		id, err := uuid.Parse(v)
		if err == nil {
			app = &id
		}
	}
	rs, err := h.svc.Requests(c.Request().Context(), web.Actor(c), c.QueryParam("status"), c.QueryParam("action"), app)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": rs})
}

type voteInput struct {
	Vote string `json:"vote"`
	Note string `json:"note"`
}

func (h *Handler) vote(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in voteInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	status, err := h.svc.Vote(c.Request().Context(), web.Actor(c), id, in.Vote, in.Note)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]string{"status": status})
}

func (h *Handler) voteMany(c echo.Context) error {
	var in struct {
		IDs  []uuid.UUID `json:"ids"`
		Vote string      `json:"vote"`
		Note string      `json:"note"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.VoteMany(c.Request().Context(), web.Actor(c), in.IDs, in.Vote, in.Note)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": out})
}

func (h *Handler) workflows(c echo.Context) error {
	ws, err := h.svc.Workflows(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": ws})
}

func (h *Handler) setApprovers(c echo.Context) error {
	var in struct {
		Approvers []uuid.UUID `json:"approvers"`
		AllowOwn  bool        `json:"allow_own"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.SetApprovers(c.Request().Context(), web.Actor(c), c.Param("action"), in.Approvers, in.AllowOwn); err != nil {
		return err
	}
	return web.NoContent(c)
}
