package decision

import (
	"github.com/labstack/echo/v4"

	"schoolaid/internal/platform/web"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "POST", Path: "/applications/{id}/proposal", Right: "RESULT_PROPOSE", Handle: h.propose},
		{Method: "POST", Path: "/applications/{id}/reopen", Right: "RESULT_PROPOSE", Handle: h.reopen},
		{Method: "GET", Path: "/periods/{id}/proposals", Right: "RESULT_PROPOSE", Handle: h.proposals},
		{Method: "POST", Path: "/periods/{id}/proposals", Right: "RESULT_PROPOSE", Handle: h.proposeMany},
		{Method: "GET", Path: "/periods/{id}/results", Right: "RESULT_EXPORT", Handle: h.results},
		{Method: "GET", Path: "/periods/{id}/results.xlsx", Right: "RESULT_EXPORT", Handle: h.resultsFile},
	}
}

func (h *Handler) propose(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		Result string `json:"result"`
		Reason string `json:"reason"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.Propose(c.Request().Context(), web.Actor(c), Proposal{ApplicationID: id, Result: in.Result, Reason: in.Reason}); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) reopen(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.Reopen(c.Request().Context(), web.Actor(c), id, in.Reason); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) proposals(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	p, err := h.svc.Proposals(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return web.OK(c, p)
}

func (h *Handler) proposeMany(c echo.Context) error {
	var in struct {
		Items []Proposal `json:"items"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.ProposeMany(c.Request().Context(), web.Actor(c), in.Items)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": out})
}

func (h *Handler) results(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	rs, err := h.svc.Results(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": rs})
}

func (h *Handler) resultsFile(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	body, name, err := h.svc.ResultsFile(c.Request().Context(), web.Actor(c), id)
	if err != nil {
		return err
	}
	return web.Excel(c, name, body)
}
