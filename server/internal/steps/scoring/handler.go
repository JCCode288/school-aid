package scoring

import (
	"github.com/labstack/echo/v4"

	"schoolaid/internal/platform/web"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/applications/{id}/score", Right: "CASE_CHECK", Handle: h.panel},
		{Method: "POST", Path: "/applications/{id}/overrides", Right: "SCORE_OVERRIDE", Handle: h.override},
		{Method: "POST", Path: "/overrides/{id}/revoke", Right: "SCORE_OVERRIDE", Handle: h.revoke},
		{Method: "GET", Path: "/rubrics", Right: "FORMULA_PROPOSE", Handle: h.formulas},
		{Method: "POST", Path: "/rubrics", Right: "FORMULA_PROPOSE", Handle: h.propose},
	}
}

func (h *Handler) panel(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	p, err := h.svc.Panel(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return web.OK(c, p)
}

func (h *Handler) override(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in OverrideInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	oid, err := h.svc.Override(c.Request().Context(), web.Actor(c), id, in)
	if err != nil {
		return err
	}
	return web.Created(c, map[string]any{"id": oid})
}

func (h *Handler) revoke(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	if err := h.svc.Revoke(c.Request().Context(), web.Actor(c), id); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) formulas(c echo.Context) error {
	fs, err := h.svc.Formulas(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": fs})
}

func (h *Handler) propose(c echo.Context) error {
	var f Formula
	if err := web.Bind(c, &f); err != nil {
		return err
	}
	id, err := h.svc.ProposeFormula(c.Request().Context(), web.Actor(c), f)
	if err != nil {
		return err
	}
	return web.Created(c, map[string]any{"id": id})
}
