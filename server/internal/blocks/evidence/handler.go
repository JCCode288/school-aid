package evidence

import (
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/web"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes() []web.Route {
	return []web.Route{
		{Method: "GET", Path: "/evidence-types", Right: "SETTINGS_MANAGE", Handle: h.kinds},
		{Method: "POST", Path: "/evidence-types", Right: "SETTINGS_MANAGE", Handle: h.addKind},
		{Method: "PATCH", Path: "/evidence-types/{code}", Right: "SETTINGS_MANAGE", Handle: h.changeKind},
		{Method: "GET", Path: "/applications/{id}/documents", Right: "APPLICATION_READ", Handle: h.album},
		{Method: "POST", Path: "/applications/{id}/documents", Right: "APPLICATION_FILL", Handle: h.upload, MaxBody: MaxFileBytes + (1 << 20)},
		{Method: "POST", Path: "/applications/{id}/visit-photos", Right: "VISIT_RECORD", Handle: h.visitPhoto, MaxBody: MaxFileBytes + (1 << 20)},
		{Method: "PATCH", Path: "/documents/{id}", Right: "APPLICATION_READ", Handle: h.change},
		{Method: "GET", Path: "/files/{id}", Right: "APPLICATION_READ", Handle: h.file},
	}
}

func (h *Handler) kinds(c echo.Context) error {
	ks, err := h.svc.AllKinds(c.Request().Context())
	if err != nil {
		return err
	}
	return web.OK(c, map[string]any{"items": ks})
}

func (h *Handler) addKind(c echo.Context) error {
	var k Kind
	if err := web.Bind(c, &k); err != nil {
		return err
	}
	if err := h.svc.SaveKind(c.Request().Context(), web.Actor(c), k, true); err != nil {
		return err
	}
	return web.Created(c, map[string]string{"code": k.Code})
}

func (h *Handler) changeKind(c echo.Context) error {
	var k Kind
	if err := web.Bind(c, &k); err != nil {
		return err
	}
	k.Code = c.Param("code")
	if err := h.svc.SaveKind(c.Request().Context(), web.Actor(c), k, false); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) album(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	a, err := h.svc.Album(c.Request().Context(), web.Actor(c), id)
	if err != nil {
		return err
	}
	return web.OK(c, a)
}

// ReadUpload takes the form fields and the file of one multipart upload.
func ReadUpload(c echo.Context) (AddInput, io.Closer, error) {
	var in AddInput
	mr, err := c.Request().MultipartReader()
	if err != nil {
		return in, nil, contract.Invalid("invalid_request", "file")
	}
	fields := map[string]string{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			return in, nil, contract.Invalid("file_missing", "file")
		}
		if err != nil {
			return in, nil, err
		}
		if part.FormName() == "file" {
			in.FileName, in.Body = part.FileName(), part
			break
		}
		v, _ := io.ReadAll(io.LimitReader(part, 4096))
		fields[part.FormName()] = string(v)
	}
	if in.ID, err = uuid.Parse(fields["id"]); err != nil {
		return in, nil, contract.Invalid("id_required", "id")
	}
	in.Type, in.Source = fields["type"], fields["source"]
	if v, ok := fields["caption"]; ok {
		in.Caption = &v
	}
	if v := fields["taken_at"]; v != "" {
		in.TakenAt = &v
	}
	if v := fields["replaces_id"]; v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return in, nil, contract.Invalid("retake_target_invalid", "replaces_id")
		}
		in.ReplacesID = &id
	}
	if v := fields["reading_id"]; v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return in, nil, contract.Invalid("value_not_allowed", "reading_id")
		}
		in.ReadingID = &id
	}
	return in, nil, nil
}

func (h *Handler) upload(c echo.Context) error {
	app, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	in, _, err := ReadUpload(c)
	if err != nil {
		return err
	}
	in.App = app
	d, err := h.svc.AddByFamily(c.Request().Context(), web.Actor(c), in)
	if err != nil {
		return err
	}
	return web.Created(c, d)
}

func (h *Handler) change(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	var ch Change
	if err := web.Bind(c, &ch); err != nil {
		return err
	}
	if err := h.svc.Change(c.Request().Context(), web.Actor(c), id, ch); err != nil {
		return err
	}
	return web.NoContent(c)
}

func (h *Handler) file(c echo.Context) error {
	id, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	f, err := h.svc.Open(ctx, web.Actor(c), id, c.QueryParam("size") == "preview")
	if err != nil {
		return err
	}
	defer f.Body.Close()
	if err := db.CommitNow(ctx); err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store, private")
	c.Response().Header().Set("Content-Disposition", "inline")
	return c.Stream(http.StatusOK, f.Mime, f.Body)
}

func (h *Handler) visitPhoto(c echo.Context) error {
	app, err := web.Param(c, "id")
	if err != nil {
		return err
	}
	in, _, err := ReadUpload(c)
	if err != nil {
		return err
	}
	in.App = app
	d, err := h.svc.AddByVisitor(c.Request().Context(), web.Actor(c), in)
	if err != nil {
		return err
	}
	return web.Created(c, d)
}
