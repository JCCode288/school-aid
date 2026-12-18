package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

const (
	Public   = "PUBLIC"
	SignedIn = "SIGNED_IN"
)

type Route struct {
	Method, Path, Right string
	Handle              echo.HandlerFunc
	MaxBody             int64
	In, Out             any
	Query               []string
	Upload              bool
	File                string
	Created             bool
	NoBody              bool
}

type Sessions interface {
	Authenticate(ctx context.Context, c Claims) (contract.Actor, error)
}

type Server struct {
	Echo     *echo.Echo
	pool     *db.Pool
	tokens   *Tokens
	sessions Sessions
	mounted  map[string]string
	routes   []Route
}

const baseCSP = "default-src 'self'; img-src 'self' blob: data:; style-src 'self' 'unsafe-inline'; worker-src 'self' blob:; connect-src 'self'; frame-ancestors 'none'"

const mapsCSP = "default-src 'self'; script-src 'self' https://*.googleapis.com https://*.gstatic.com https://*.google.com blob:; " +
	"img-src 'self' blob: data: https://*.googleapis.com https://*.gstatic.com https://*.google.com https://*.googleusercontent.com; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; worker-src 'self' blob:; " +
	"connect-src 'self' https://*.googleapis.com https://*.google.com https://*.gstatic.com data: blob:; frame-src https://*.google.com; frame-ancestors 'none'"

func New(pool *db.Pool, tokens *Tokens, sessions Sessions, mapsEnabled bool) *Server {
	policy := baseCSP
	if mapsEnabled {
		policy = mapsCSP
	}
	e := echo.New()
	e.HideBanner, e.HidePort = true, true
	e.IPExtractor = echo.ExtractIPFromXFFHeader(echo.TrustLoopback(true), echo.TrustPrivateNet(true))
	e.HTTPErrorHandler = handleError
	e.Use(middleware.RequestID())
	e.Use(middleware.Recover())
	e.Use(accessLog)
	e.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		XSSProtection: "0", ContentTypeNosniff: "nosniff", XFrameOptions: "DENY",
		ReferrerPolicy: "no-referrer", HSTSMaxAge: 31536000,
		ContentSecurityPolicy: policy,
	}))
	return &Server{Echo: e, pool: pool, tokens: tokens, sessions: sessions, mounted: map[string]string{}}
}

func (s *Server) Mount(routes ...Route) {
	for _, r := range routes {
		if r.Right == "" {
			panic("route without a right: " + r.Method + " " + r.Path)
		}
		s.mounted[r.Method+" "+r.Path] = r.Right
		s.routes = append(s.routes, r)
		s.Echo.Add(r.Method, "/api"+echoPath(r.Path), s.wrap(r))
	}
}

func (s *Server) CheckSpec(spec *openapi3.T) error {
	inSpec := map[string]string{}
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			right, _ := op.Extensions["x-permission"].(string)
			if public, _ := op.Extensions["x-public"].(bool); public {
				right = Public
			}
			if right == "" {
				return fmt.Errorf("%s %s names no right in the OpenAPI file", method, path)
			}
			inSpec[method+" "+path] = right
		}
	}
	var problems []string
	for k, right := range s.mounted {
		if inSpec[k] != right {
			problems = append(problems, fmt.Sprintf("%s: server %q, spec %q", k, right, inSpec[k]))
		}
	}
	for k := range inSpec {
		if _, ok := s.mounted[k]; !ok {
			problems = append(problems, k+": in the spec, not on the server")
		}
	}
	sort.Strings(problems)
	if len(problems) > 0 {
		return errors.New("routes and spec differ:\n  " + strings.Join(problems, "\n  "))
	}
	return nil
}

func (s *Server) Rights() map[string]string { return s.mounted }

type RouteType struct {
	In, Out any
	Query   []string
	Upload  bool
	File    string
	Created bool
	NoBody  bool
}

func (s *Server) Annotate(types map[string]RouteType) error {
	seen := map[string]bool{}
	for i := range s.routes {
		r := &s.routes[i]
		t, ok := types[r.Method+" "+r.Path]
		if !ok {
			continue
		}
		seen[r.Method+" "+r.Path] = true
		r.In, r.Out, r.Query, r.Upload, r.File, r.Created, r.NoBody = t.In, t.Out, t.Query, t.Upload, t.File, t.Created, t.NoBody
	}
	for k := range types {
		if !seen[k] {
			return fmt.Errorf("types for a route that does not exist: %s", k)
		}
	}
	return nil
}

func (s *Server) wrap(r Route) echo.HandlerFunc {
	limit := r.MaxBody
	if limit == 0 {
		limit = 1 << 20
	}
	return func(c echo.Context) error {
		req := c.Request()
		req.Body = http.MaxBytesReader(c.Response(), req.Body, limit)
		c.Response().Header().Set("Cache-Control", "no-store")

		var claims *Claims
		if r.Right != Public {
			cl, err := s.bearer(req)
			if err != nil {
				return err
			}
			claims = &cl
		}
		var school *contract.ID
		if claims != nil {
			school = &claims.SchoolID
		}
		ctx, unit, err := s.pool.Begin(req.Context(), school)
		if err != nil {
			return err
		}
		defer unit.Rollback()
		if claims != nil {
			actor, err := s.sessions.Authenticate(ctx, *claims)
			if err != nil {
				return err
			}
			if r.Right != SignedIn && actor.Reach(r.Right) == contract.ReachNone {
				return contract.Forbidden("right_missing")
			}
			ctx = contract.WithActor(ctx, actor)
		}
		c.SetRequest(req.WithContext(ctx))

		buf := &bufferedWriter{inner: c.Response().Writer, unit: unit}
		c.Response().Writer = buf
		if err := r.Handle(c); err != nil {
			unit.Rollback()
			c.Response().Writer = buf.inner
			resetResponse(c)
			return db.Problem(err)
		}
		if err := unit.Commit(); err != nil {
			c.Response().Writer = buf.inner
			resetResponse(c)
			return db.Problem(err)
		}
		return buf.flush()
	}
}

func (s *Server) bearer(req *http.Request) (Claims, error) {
	h := req.Header.Get("Authorization")
	token, ok := strings.CutPrefix(h, "Bearer ")
	if !ok || token == "" {
		return Claims{}, contract.Unauthorized("token_missing")
	}
	c, err := s.tokens.Parse(token)
	if errors.Is(err, ErrTokenExpired) {
		return c, contract.Unauthorized("token_expired")
	}
	if err != nil {
		return c, contract.Unauthorized("token_invalid")
	}
	return c, nil
}

type bufferedWriter struct {
	inner  http.ResponseWriter
	unit   *db.Unit
	buf    bytes.Buffer
	status int
	direct bool
}

func (b *bufferedWriter) Header() http.Header { return b.inner.Header() }

func (b *bufferedWriter) WriteHeader(code int) {
	if b.unit.Committed() {
		b.direct = true
		b.inner.WriteHeader(code)
		return
	}
	b.status = code
}

func (b *bufferedWriter) Write(p []byte) (int, error) {
	if b.direct {
		return b.inner.Write(p)
	}
	if b.unit.Committed() {
		if err := b.flush(); err != nil {
			return 0, err
		}
		b.direct = true
		return b.inner.Write(p)
	}
	return b.buf.Write(p)
}

func (b *bufferedWriter) Flush() {
	if f, ok := b.inner.(http.Flusher); ok && b.direct {
		f.Flush()
	}
}

func (b *bufferedWriter) flush() error {
	if b.direct {
		return nil
	}
	b.direct = true
	if b.status != 0 {
		b.inner.WriteHeader(b.status)
	}
	_, err := b.inner.Write(b.buf.Bytes())
	return err
}

func resetResponse(c echo.Context) {
	r := c.Response()
	r.Committed = false
	r.Status = http.StatusOK
	r.Size = 0
	for k := range r.Header() {
		if k != "X-Request-Id" && k != "Cache-Control" {
			r.Header().Del(k)
		}
	}
}

func handleError(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	var p *contract.Problem
	var he *echo.HTTPError
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &p):
	case errors.As(err, &mbe):
		p = &contract.Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	case errors.As(err, &he):
		p = &contract.Problem{Status: he.Code, Code: httpCode(he.Code)}
	default:
		slog.Error("request failed", "request_id", c.Response().Header().Get(echo.HeaderXRequestID),
			"route", c.Path(), "error", err.Error())
		p = &contract.Problem{Status: http.StatusInternalServerError, Code: "internal_error"}
	}
	c.JSON(p.Status, p)
}

func httpCode(status int) string {
	switch status {
	case http.StatusNotFound:
		return "not_found"
	case http.StatusMethodNotAllowed:
		return "method_not_allowed"
	case http.StatusRequestEntityTooLarge:
		return "too_large"
	case http.StatusBadRequest:
		return "invalid_request"
	case http.StatusTooManyRequests:
		return "too_many_tries"
	}
	return "internal_error"
}

func accessLog(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		start := time.Now()
		err := next(c)
		if err != nil {
			c.Error(err)
		}
		if strings.HasPrefix(c.Request().URL.Path, "/api") {
			slog.Info("request", "request_id", c.Response().Header().Get(echo.HeaderXRequestID),
				"method", c.Request().Method, "route", c.Path(), "status", c.Response().Status,
				"ms", time.Since(start).Milliseconds())
		}
		return nil
	}
}

func echoPath(p string) string {
	var b strings.Builder
	for _, part := range strings.Split(p, "/") {
		if part == "" {
			continue
		}
		b.WriteByte('/')
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			b.WriteString(":" + part[1:len(part)-1])
			continue
		}
		b.WriteString(part)
	}
	return b.String()
}

func ClientIP(c echo.Context) string {
	ip := c.RealIP()
	if h, _, err := net.SplitHostPort(ip); err == nil {
		return h
	}
	return ip
}
