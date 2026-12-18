package location

import (
	"github.com/labstack/echo/v4"

	"schoolaid/internal/platform/web"
)

type Handler struct {
	svc     *Service
	mapsKey string
}

func NewHandler(svc *Service, mapsKey string) *Handler { return &Handler{svc: svc, mapsKey: mapsKey} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/map-config", Right: web.SignedIn, Handle: h.mapConfig},
		{Method: "GET", Path: "/regions", Right: "APPLICATION_READ", Handle: h.regions},
		{Method: "GET", Path: "/villages", Right: "APPLICATION_READ", Handle: h.villages},
		{Method: "POST", Path: "/applications/{id}/readings", Right: "APPLICATION_FILL", Handle: h.reading},
		{Method: "PUT", Path: "/applications/{id}/home", Right: "APPLICATION_FILL", Handle: h.home},
		{Method: "GET", Path: "/applications/{id}/location", Right: "APPLICATION_READ", Handle: h.view},
		{Method: "POST", Path: "/applications/{id}/visit-readings", Right: "VISIT_RECORD", Handle: h.visitReading},
		{Method: "PUT", Path: "/applications/{id}/visit-home", Right: "VISIT_RECORD", Handle: h.visitHome},
		{Method: "PUT", Path: "/applications/{id}/route-km", Right: "CASE_CHECK", Handle: h.routeKm},
	}
}

func (h *Handler) mapConfig(c echo.Context) error {
	return web.OK(c, MapConfig{Key: h.mapsKey})
}

func (h *Handler) regions(c echo.Context) error {
	rs, err := h.svc.Regions(c.Request().Context(), c.QueryParam("parent"))
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": rs})
}

func (h *Handler) villages(c echo.Context) error {
	rs, err := h.svc.Villages(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": rs})
}

func (h *Handler) reading(c echo.Context) error {
	app, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in ReadingInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	id, err := h.svc.AddReading(c.Request().Context(), web.Actor(c), "APPLICATION_FILL", app, in)
	if err != nil {
		return err
	}
	return web.Created(c, map[string]any{"id": id})
}

func (h *Handler) home(c echo.Context) error {
	app, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in HomeInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.SetHomeByFamily(c.Request().Context(), web.Actor(c), app, in); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) view(c echo.Context) error {
	app, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	v, err := h.svc.View(c.Request().Context(), web.Actor(c), app)
	if err != nil {
		return err
	}
	return web.OK(c, v)
}

func (h *Handler) routeKm(c echo.Context) error {
	app, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		RouteKm *float64 `json:"route_km"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.SetRouteKm(c.Request().Context(), web.Actor(c), app, in.RouteKm); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) visitReading(c echo.Context) error {
	app, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in ReadingInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	in.Purpose = "SURVEY"
	id, err := h.svc.AddReading(c.Request().Context(), web.Actor(c), "VISIT_RECORD", app, in)
	if err != nil {
		return err
	}
	return web.Created(c, map[string]any{"id": id})
}

func (h *Handler) visitHome(c echo.Context) error {
	app, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in HomeInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.SetHomeByVisitor(c.Request().Context(), web.Actor(c), app, in); err != nil {
		return err
	}
	return web.NoContent(c)
}
