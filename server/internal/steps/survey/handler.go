package survey

import (
	"github.com/labstack/echo/v4"

	"schoolaid/internal/platform/sheets"
	"schoolaid/internal/platform/web"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/visits", Right: "VISIT_RECORD", Handle: h.list},
		{Method: "GET", Path: "/visits/form.xlsx", Right: "VISIT_RECORD", Handle: h.form},
		{Method: "POST", Path: "/visits/checked", Right: "VISIT_RECORD", Handle: h.checked, MaxBody: 4 << 20},
		{Method: "POST", Path: "/visits/random", Right: "VISIT_ASSIGN", Handle: h.random},
		{Method: "GET", Path: "/visits/{id}", Right: "VISIT_RECORD", Handle: h.get},
		{Method: "PUT", Path: "/visits/{id}", Right: "VISIT_RECORD", Handle: h.record},
		{Method: "POST", Path: "/applications/{id}/survey", Right: "VISIT_ASSIGN", Handle: h.assign},
		{Method: "GET", Path: "/applications/{id}/survey", Right: "CASE_CHECK", Handle: h.ofCase},
		{Method: "GET", Path: "/survey-questions", Right: "VISIT_RECORD", Handle: h.questions},
		{Method: "POST", Path: "/survey-questions", Right: "SETTINGS_MANAGE", Handle: h.addQuestion},
		{Method: "PATCH", Path: "/survey-questions/{code}", Right: "SETTINGS_MANAGE", Handle: h.changeQuestion},
	}
}

func (h *Handler) list(c echo.Context) error {
	vs, err := h.svc.Visits(c.Request().Context(), web.Actor(c), c.QueryParam("open") == "true")
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": vs})
}

func (h *Handler) form(c echo.Context) error {
	body, err := h.svc.FormFile(c.Request().Context(), web.Actor(c))
	if err != nil {
		return err
	}
	return web.Excel(c, sheets.FileName("formulir", "kunjungan", "rumah"), body)
}

func (h *Handler) checked(c echo.Context) error {
	var in struct {
		Visits []CheckedVisit `json:"visits"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.RecordChecked(c.Request().Context(), web.Actor(c), in.Visits)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": out})
}

func (h *Handler) random(c echo.Context) error {
	var in RandomInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	n, err := h.svc.PickRandom(c.Request().Context(), web.Actor(c), in)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]int{"picked": n})
}

func (h *Handler) get(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	v, err := h.svc.Visit(c.Request().Context(), web.Actor(c), id)
	if err != nil {
		return err
	}
	return web.OK(c, v)
}

func (h *Handler) record(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in Visit
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.Record(c.Request().Context(), web.Actor(c), id, in); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) assign(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in AssignInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.Assign(c.Request().Context(), web.Actor(c), id, in); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) ofCase(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	v, err := h.svc.VisitOf(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"visit": v})
}

func (h *Handler) questions(c echo.Context) error {
	qs, err := h.svc.Questions(c.Request().Context(), c.QueryParam("all") == "true")
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": qs})
}

func (h *Handler) addQuestion(c echo.Context) error {
	var q Question
	if err := web.Bind(c, &q); err != nil {
		return err
	}
	if err := h.svc.SaveQuestion(c.Request().Context(), web.Actor(c), q, true); err != nil {
		return err
	}
	return web.Created(c, map[string]string{"code": q.Code})
}

func (h *Handler) changeQuestion(c echo.Context) error {
	var q Question
	if err := web.Bind(c, &q); err != nil {
		return err
	}
	q.Code = c.Param("code")
	if err := h.svc.SaveQuestion(c.Request().Context(), web.Actor(c), q, false); err != nil {
		return err
	}
	return web.NoContent(c)
}
