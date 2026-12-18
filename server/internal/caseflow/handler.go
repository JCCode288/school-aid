package caseflow

import (
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/web"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/periods", Right: "PERIOD_MANAGE", Handle: h.periods},
		{Method: "POST", Path: "/periods", Right: "PERIOD_MANAGE", Handle: h.addPeriod},
		{Method: "PATCH", Path: "/periods/{id}", Right: "PERIOD_MANAGE", Handle: h.updatePeriod},
		{Method: "GET", Path: "/periods/current", Right: "APPLICATION_READ", Handle: h.current},
		{Method: "GET", Path: "/periods/{id}/form", Right: "APPLICATION_READ", Handle: h.form},
		{Method: "POST", Path: "/applications", Right: "APPLICATION_FILL", Handle: h.start},
		{Method: "POST", Path: "/applications/{id}/submit", Right: "APPLICATION_FILL", Handle: h.submit},
		{Method: "GET", Path: "/applications/{id}/status", Right: "APPLICATION_READ", Handle: h.status},
		{Method: "GET", Path: "/applications/{id}/history", Right: "CASE_CHECK", Handle: h.history},
		{Method: "GET", Path: "/queue", Right: "CASE_CHECK", Handle: h.queue},
	}
}

func (h *Handler) periods(c echo.Context) error {
	ps, err := h.svc.Periods(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": ps})
}

func (h *Handler) addPeriod(c echo.Context) error {
	var in PeriodInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	id, err := h.svc.AddPeriod(c.Request().Context(), web.Actor(c), in)
	if err != nil {
		return err
	}
	return web.Created(c, map[string]any{"id": id})
}

func (h *Handler) updatePeriod(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in PeriodInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.UpdatePeriod(c.Request().Context(), web.Actor(c), id, in); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) current(c echo.Context) error {
	p, open, err := h.svc.CurrentPeriod(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"period": p, "is_open": open})
}

func (h *Handler) form(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	f, err := h.svc.Form(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return web.OK(c, f)
}

func (h *Handler) start(c echo.Context) error {
	var in struct {
		ID       *uuid.UUID `json:"id"`
		PeriodID uuid.UUID  `json:"period_id"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	id := uuid.New()
	if in.ID != nil {
		id = *in.ID
	}
	app, err := h.svc.StartApplication(c.Request().Context(), web.Actor(c), in.PeriodID, id)
	if err != nil {
		return err
	}
	return web.Created(c, map[string]any{"id": app})
}

func (h *Handler) submit(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	if err := h.svc.Submit(c.Request().Context(), web.Actor(c), id); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) status(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	st, err := h.svc.Status(c.Request().Context(), web.Actor(c), id)
	if err != nil {
		return err
	}
	return web.OK(c, st)
}

func (h *Handler) history(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	es, err := h.svc.History(c.Request().Context(), web.Actor(c), id)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": es})
}

func (h *Handler) queue(c echo.Context) error {
	period, err := uuid.Parse(c.QueryParam("period"))
	if err != nil {
		return contract.Invalid("required", "period")
	}
	f := QueueFilter{Period: period, Search: strings.TrimSpace(c.QueryParam("q")), Sort: c.QueryParam("sort"), Status: []string{}}
	if s := c.QueryParam("status"); s != "" {
		f.Status = strings.Split(s, ",")
	}
	if c.QueryParam("mine") == "true" {
		me := web.Actor(c).UserID
		f.Mine = &me
	}
	f.Limit, _ = strconv.Atoi(c.QueryParam("limit"))
	f.Offset, _ = strconv.Atoi(c.QueryParam("offset"))
	rows, counts, err := h.svc.Queue(c.Request().Context(), web.Actor(c), f)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": rows, "counts": counts})
}
