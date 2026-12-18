package intake

import (
	"github.com/labstack/echo/v4"

	"schoolaid/internal/platform/web"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/applications/mine", Right: "APPLICATION_FILL", Handle: h.mine},
		{Method: "GET", Path: "/applications/{id}", Right: "APPLICATION_READ", Handle: h.get},
		{Method: "PUT", Path: "/applications/{id}", Right: "APPLICATION_FILL", Handle: h.save},
		{Method: "POST", Path: "/applications/{id}/nik-check", Right: "APPLICATION_FILL", Handle: h.checkNIK},
		{Method: "PUT", Path: "/applications/{id}/nik", Right: "APPLICATION_FILL", Handle: h.setNIK},
		{Method: "PUT", Path: "/applications/{id}/staff-nik", Right: "CASE_CHECK", Handle: h.staffNIK},
		{Method: "POST", Path: "/applications/{id}/nik/open", Right: "NIK_OPEN", Handle: h.openNIK},
		{Method: "PUT", Path: "/applications/{id}/consent", Right: "APPLICATION_FILL", Handle: h.consent},
		{Method: "POST", Path: "/applications/{id}/withdraw", Right: "APPLICATION_FILL", Handle: h.withdraw},
		{Method: "GET", Path: "/consent-text", Right: "APPLICATION_READ", Handle: h.consentText},
		{Method: "POST", Path: "/consent-texts", Right: "SETTINGS_MANAGE", Handle: h.addConsentText},
	}
}

func (h *Handler) mine(c echo.Context) error {
	v, err := h.svc.Mine(c.Request().Context(), web.Actor(c))
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"application": v})
}

func (h *Handler) get(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	v, err := h.svc.Get(c.Request().Context(), web.Actor(c), id)
	if err != nil {
		return err
	}
	return web.OK(c, v)
}

func (h *Handler) save(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in SaveInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	v, err := h.svc.Save(c.Request().Context(), web.Actor(c), id, in)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]int{"lock_version": v})
}

type nikInput struct {
	NIK    *string `json:"nik"`
	Reason string  `json:"reason,omitempty"`
}

func (h *Handler) checkNIK(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in nikInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	nik := ""
	if in.NIK != nil {
		nik = *in.NIK
	}
	out, err := h.svc.CheckNIK(c.Request().Context(), web.Actor(c), id, nik)
	if err != nil {
		return err
	}
	return web.OK(c, out)
}

func (h *Handler) setNIK(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in nikInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.SetNIK(c.Request().Context(), web.Actor(c), id, in.NIK)
	if err != nil {
		return err
	}
	return web.OK(c, out)
}

func (h *Handler) staffNIK(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in nikInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	nik := ""
	if in.NIK != nil {
		nik = *in.NIK
	}
	out, err := h.svc.SetNIKByStaff(c.Request().Context(), web.Actor(c), id, nik, in.Reason)
	if err != nil {
		return err
	}
	return web.OK(c, out)
}

func (h *Handler) openNIK(c echo.Context) error {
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
	nik, err := h.svc.OpenNIK(c.Request().Context(), web.Actor(c), id, in.Reason)
	if err != nil {
		return err
	}
	return web.OK(c, map[string]string{"nik": nik})
}

func (h *Handler) consent(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in ConsentInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.GiveConsent(c.Request().Context(), web.Actor(c), id, in); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) withdraw(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	if err := h.svc.Withdraw(c.Request().Context(), web.Actor(c), id); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) consentText(c echo.Context) error {
	t, err := h.svc.ConsentText(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"text": t})
}

func (h *Handler) addConsentText(c echo.Context) error {
	var in ConsentText
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.AddConsentText(c.Request().Context(), web.Actor(c), in); err != nil {
		return err
	}
	return web.NoContent(c)
}
