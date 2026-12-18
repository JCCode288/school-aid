package identity

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/web"
)

type Handler struct {
	svc          *Service
	secureCookie bool
}

func NewHandler(svc *Service, secureCookie bool) *Handler {
	return &Handler{svc: svc, secureCookie: secureCookie}
}

func (h *Handler) cookieName() string {
	if h.secureCookie {
		return "__Host-aid_refresh"
	}
	return "aid_refresh"
}

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/setup", Right: web.Public, Handle: h.setupStatus},
		{Method: "POST", Path: "/setup", Right: web.Public, Handle: h.setup},
		{Method: "GET", Path: "/schools/{slug}", Right: web.Public, Handle: h.school},
		{Method: "POST", Path: "/auth/login", Right: web.Public, Handle: h.login},
		{Method: "POST", Path: "/auth/first-login", Right: web.Public, Handle: h.firstLogin},
		{Method: "POST", Path: "/auth/refresh", Right: web.Public, Handle: h.refresh},
		{Method: "POST", Path: "/auth/logout", Right: web.Public, Handle: h.logout},
		{Method: "POST", Path: "/auth/password", Right: web.SignedIn, Handle: h.password},
		{Method: "POST", Path: "/auth/second-factor", Right: web.SignedIn, Handle: h.giveSecondFactor},
		{Method: "POST", Path: "/auth/second-factor/setup", Right: web.SignedIn, Handle: h.startSecondFactor},
		{Method: "POST", Path: "/auth/second-factor/confirm", Right: web.SignedIn, Handle: h.confirmSecondFactor},
		{Method: "GET", Path: "/me", Right: web.SignedIn, Handle: h.me},
		{Method: "GET", Path: "/roles", Right: "ACCESS_MANAGE", Handle: h.roles},
		{Method: "GET", Path: "/users", Right: "ACCESS_MANAGE", Handle: h.users},
		{Method: "POST", Path: "/users", Right: "ACCESS_MANAGE", Handle: h.addUser},
		{Method: "PATCH", Path: "/users/{id}", Right: "ACCESS_MANAGE", Handle: h.updateUser},
		{Method: "PUT", Path: "/users/{id}/roles", Right: "ACCESS_MANAGE", Handle: h.setRoles},
		{Method: "POST", Path: "/users/{id}/first-code", Right: "ACCESS_MANAGE", Handle: h.firstCode},
		{Method: "GET", Path: "/students", Right: "STUDENT_LIST", Handle: h.students},
		{Method: "POST", Path: "/students/import", Right: "STUDENT_LIST", Handle: h.importStudents, MaxBody: 8 << 20},
	}
}

func (h *Handler) setupStatus(c echo.Context) error {
	needed, err := h.svc.SetupNeeded(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]bool{"needed": needed})
}

func (h *Handler) setup(c echo.Context) error {
	var in SetupInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	id, err := h.svc.RegisterSchool(c.Request().Context(), in)
	if err != nil {
		return err
	}
	return web.Created(c, map[string]any{"school_id": id, "slug": in.Slug})
}

func (h *Handler) school(c echo.Context) error {
	s, err := h.svc.School(c.Request().Context(), c.Param("slug"))
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"name": s.Name, "slug": s.Slug, "time_zone": s.TimeZone, "phone": s.Phone})
}

type loginInput struct {
	School   string `json:"school"`
	Login    string `json:"login"`
	Password string `json:"password"`
}

func (h *Handler) login(c echo.Context) error {
	var in loginInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.SignIn(c.Request().Context(), in.School, in.Login, in.Password, web.ClientIP(c))
	if err != nil {
		return err
	}
	return h.signedIn(c, out)
}

type firstLoginInput struct {
	School   string `json:"school"`
	Login    string `json:"login"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

func (h *Handler) firstLogin(c echo.Context) error {
	var in firstLoginInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.FirstSignIn(c.Request().Context(), in.School, in.Login, in.Code, in.Password, web.ClientIP(c))
	if err != nil {
		return err
	}
	return h.signedIn(c, out)
}

func (h *Handler) refresh(c echo.Context) error {
	ck, err := c.Cookie(h.cookieName())
	if err != nil {
		return contract.Unauthorized("session_ended")
	}
	out, err := h.svc.Refresh(c.Request().Context(), ck.Value)
	if err != nil {
		h.clearCookie(c)
		return err
	}
	return h.signedIn(c, out)
}

func (h *Handler) logout(c echo.Context) error {
	if ck, err := c.Cookie(h.cookieName()); err == nil {
		if err := h.svc.SignOut(c.Request().Context(), ck.Value); err != nil {
			return err
		}
	}
	h.clearCookie(c)
	return web.NoContent(c)
}

func (h *Handler) signedIn(c echo.Context, out SignedIn) error {
	c.SetCookie(&http.Cookie{Name: h.cookieName(), Value: out.Refresh, Path: "/", Expires: out.RefreshUntil,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteStrictMode})
	return web.OK(c, out)
}

func (h *Handler) clearCookie(c echo.Context) {
	c.SetCookie(&http.Cookie{Name: h.cookieName(), Value: "", Path: "/", Expires: time.Unix(0, 0), MaxAge: -1,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteStrictMode})
}

func (h *Handler) password(c echo.Context) error {
	var in struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.ChangePassword(c.Request().Context(), web.Actor(c), in.Current, in.New); err != nil {
		return err
	}
	return web.NoContent(c)
}

type codeInput struct {
	Code string `json:"code"`
}

func (h *Handler) giveSecondFactor(c echo.Context) error {
	var in codeInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.GiveSecondFactor(c.Request().Context(), web.Actor(c), in.Code); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) startSecondFactor(c echo.Context) error {
	url, err := h.svc.StartSecondFactor(c.Request().Context(), web.Actor(c))
	if err != nil {
		return err
	}
	return web.OK(c, map[string]string{"otpauth_url": url})
}

func (h *Handler) confirmSecondFactor(c echo.Context) error {
	var in codeInput
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	codes, err := h.svc.ConfirmSecondFactor(c.Request().Context(), web.Actor(c), in.Code)
	if err != nil {
		return err
	}
	return web.OK(c, map[string][]string{"recovery_codes": codes})
}

func (h *Handler) me(c echo.Context) error {
	me, err := h.svc.Me(c.Request().Context(), web.Actor(c))
	if err != nil {
		return err
	}
	return web.OK(c, me)
}

func (h *Handler) roles(c echo.Context) error {
	rs, err := h.svc.Roles(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": rs})
}

func (h *Handler) users(c echo.Context) error {
	us, err := h.svc.Users(c.Request().Context(), c.QueryParam("staff") == "true")
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": us})
}

func (h *Handler) addUser(c echo.Context) error {
	var in NewUser
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.AddUser(c.Request().Context(), web.Actor(c), in)
	if err != nil {
		return err
	}
	return web.Created(c, out)
}

func (h *Handler) updateUser(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in UserChange
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.UpdateUser(c.Request().Context(), web.Actor(c), id, in); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) setRoles(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		Roles []string `json:"roles"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	if err := h.svc.SetRoles(c.Request().Context(), web.Actor(c), id, in.Roles); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) firstCode(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.IssueFirstCode(c.Request().Context(), web.Actor(c), id)
	if err != nil {
		return err
	}
	return web.Created(c, out)
}

func (h *Handler) students(c echo.Context) error {
	ss, err := h.svc.Students(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": ss})
}

func (h *Handler) importStudents(c echo.Context) error {
	var in struct {
		Rows []StudentRow `json:"rows"`
	}
	if err := web.Bind(c, &in); err != nil {
		return err
	}
	out, err := h.svc.ImportStudents(c.Request().Context(), web.Actor(c), in.Rows)
	if err != nil {
		return err
	}
	return web.OK(c, out)
}
