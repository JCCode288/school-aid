package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"schoolaid/internal/contract"
)

// Bind reads a JSON body strictly: unknown fields are refused.
func Bind(c echo.Context, v any) error {
	dec := json.NewDecoder(c.Request().Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return err
		}
		if errors.Is(err, io.EOF) {
			return contract.Invalid("body_missing", "")
		}
		return contract.Invalid("invalid_request", "")
	}
	return nil
}

func Param(c echo.Context, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		return id, contract.NotFound()
	}
	return id, nil
}

func Actor(c echo.Context) contract.Actor {
	a, _ := contract.ActorFrom(c.Request().Context())
	return a
}

func OK(c echo.Context, v any) error { return c.JSON(http.StatusOK, v) }

func Created(c echo.Context, v any) error { return c.JSON(http.StatusCreated, v) }

func NoContent(c echo.Context) error { return c.NoContent(http.StatusNoContent) }

// Excel sends a generated workbook; the caller has already written its history row.
func Excel(c echo.Context, name string, body []byte) error {
	c.Response().Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	return c.Blob(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", body)
}
