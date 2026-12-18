package review

import (
	"github.com/labstack/echo/v4"

	"schoolaid/internal/platform/web"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/applications/{id}/checks", Right: "CASE_CHECK", Handle: h.checks},
		{Method: "POST", Path: "/applications/{id}/checks", Right: "CASE_CHECK", Handle: h.addCheck},
		{Method: "GET", Path: "/applications/{id}/identity", Right: "CASE_CHECK", Handle: h.identity},
		{Method: "POST", Path: "/applications/{id}/identity", Right: "CASE_CHECK", Handle: h.confirm},
		{Method: "POST", Path: "/applications/{id}/request-revision", Right: "CASE_CHECK", Handle: h.revision},
		{Method: "POST", Path: "/applications/{id}/recommendation", Right: "CASE_CHECK", Handle: h.recommend},
	}
}

func (h *Handler) checks(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	cs, err := h.svc.Checks(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": cs})
}

func (h *Handler) addCheck(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in CheckInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.SaveCheck(c.Request().Context(), web.Actor(c), id, in); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) identity(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	v, err := h.svc.Identity(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return web.OK(c, v)
}

func (h *Handler) confirm(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		Result string `json:"result"`
		Note   string `json:"note"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.ConfirmIdentity(c.Request().Context(), web.Actor(c), id, in.Result, in.Note); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) revision(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in Correction
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.RequestCorrection(c.Request().Context(), web.Actor(c), id, in); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) recommend(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in Choice
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.Recommend(c.Request().Context(), web.Actor(c), id, in); err != nil {
		return err
	}
	return web.NoContent(c)
}
