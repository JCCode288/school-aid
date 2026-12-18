package web

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Items is the shape of every list answer.
type Items[T any] struct {
	Items []T `json:"items"`
}

// Spec builds the OpenAPI document from the mounted routes and their request and answer types.
// The file in the repository is generated from it, and the app's types are generated from that file.
func (s *Server) Spec(version string) *openapi3.T {
	t := &openapi3.T{
		OpenAPI: "3.0.3",
		Info:    &openapi3.Info{Title: "Bantuan Siswa API", Version: version},
		Servers: openapi3.Servers{{URL: "/api"}},
		Paths:   openapi3.NewPaths(),
		Components: &openapi3.Components{Schemas: openapi3.Schemas{}, SecuritySchemes: openapi3.SecuritySchemes{
			"bearer": &openapi3.SecuritySchemeRef{Value: openapi3.NewJWTSecurityScheme()},
		}},
	}
	g := &schemaGen{schemas: t.Components.Schemas}
	g.schemas["Problem"] = openapi3.NewSchemaRef("", openapi3.NewObjectSchema().
		WithProperty("code", openapi3.NewStringSchema()).WithProperty("field", openapi3.NewStringSchema()).
		WithProperty("details", openapi3.NewSchema()).WithRequired([]string{"code"}))
	sort.Slice(s.routes, func(i, j int) bool { return s.routes[i].Path+s.routes[i].Method < s.routes[j].Path+s.routes[j].Method })
	for _, r := range s.routes {
		item := t.Paths.Value(r.Path)
		if item == nil {
			item = &openapi3.PathItem{}
			t.Paths.Set(r.Path, item)
		}
		op := openapi3.NewOperation()
		op.OperationID = operationID(r.Method, r.Path)
		op.Extensions = map[string]any{}
		if r.Right == Public {
			op.Extensions["x-public"] = true
			op.Security = &openapi3.SecurityRequirements{}
		} else {
			op.Extensions["x-permission"] = r.Right
			op.Security = &openapi3.SecurityRequirements{{"bearer": []string{}}}
		}
		for _, name := range pathParams(r.Path) {
			op.AddParameter(openapi3.NewPathParameter(name).WithSchema(openapi3.NewStringSchema()))
		}
		for _, q := range r.Query {
			op.AddParameter(openapi3.NewQueryParameter(q).WithSchema(openapi3.NewStringSchema()))
		}
		switch {
		case r.Upload:
			op.RequestBody = &openapi3.RequestBodyRef{Value: openapi3.NewRequestBody().WithRequired(true).
				WithContent(openapi3.NewContentWithFormDataSchema(openapi3.NewObjectSchema().
					WithProperty("id", openapi3.NewStringSchema()).WithProperty("type", openapi3.NewStringSchema()).
					WithProperty("caption", openapi3.NewStringSchema()).WithProperty("source", openapi3.NewStringSchema()).
					WithProperty("replaces_id", openapi3.NewStringSchema()).WithProperty("reading_id", openapi3.NewStringSchema()).
					WithProperty("taken_at", openapi3.NewStringSchema()).
					WithProperty("file", openapi3.NewStringSchema().WithFormat("binary"))))}
		case r.In != nil:
			op.RequestBody = &openapi3.RequestBodyRef{Value: openapi3.NewRequestBody().WithRequired(true).
				WithJSONSchemaRef(g.ref(reflect.TypeOf(r.In)))}
		}
		op.Responses = openapi3.NewResponses()
		switch {
		case r.File != "":
			op.AddResponse(200, openapi3.NewResponse().WithDescription("file").
				WithContent(openapi3.Content{r.File: openapi3.NewMediaType().WithSchema(openapi3.NewStringSchema().WithFormat("binary"))}))
		case r.Out != nil:
			code := 200
			if r.Method == "POST" && r.Created {
				code = 201
			}
			op.AddResponse(code, openapi3.NewResponse().WithDescription("ok").WithJSONSchemaRef(g.ref(reflect.TypeOf(r.Out))))
		default:
			op.AddResponse(204, openapi3.NewResponse().WithDescription("done"))
		}
		op.Responses.Set("default", &openapi3.ResponseRef{Value: openapi3.NewResponse().WithDescription("problem").
			WithJSONSchemaRef(openapi3.NewSchemaRef("#/components/schemas/Problem", nil))})
		item.SetOperation(r.Method, op)
	}
	return t
}

var paramPattern = regexp.MustCompile(`\{([a-z_]+)\}`)

func pathParams(p string) []string {
	var out []string
	for _, m := range paramPattern.FindAllStringSubmatch(p, -1) {
		out = append(out, m[1])
	}
	return out
}

func operationID(method, path string) string {
	var b strings.Builder
	b.WriteString(strings.ToLower(method))
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '-' || r == '.' || r == '_' }) {
		if strings.HasPrefix(part, "{") {
			part = "by" + strings.Trim(part, "{}")
		}
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

type schemaGen struct{ schemas openapi3.Schemas }

var (
	timeType    = reflect.TypeOf(time.Time{})
	uuidType    = reflect.TypeOf(uuid.UUID{})
	decimalType = reflect.TypeOf(decimal.Decimal{})
	rawJSON     = regexp.MustCompile(`^RawMessage$`)
)

func (g *schemaGen) ref(t reflect.Type) *openapi3.SchemaRef {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch {
	case t == timeType:
		return openapi3.NewSchemaRef("", openapi3.NewDateTimeSchema())
	case t == uuidType:
		return openapi3.NewSchemaRef("", openapi3.NewUUIDSchema())
	case t == decimalType:
		return openapi3.NewSchemaRef("", openapi3.NewFloat64Schema())
	case rawJSON.MatchString(t.Name()):
		return openapi3.NewSchemaRef("", openapi3.NewSchema())
	}
	switch t.Kind() {
	case reflect.String:
		return openapi3.NewSchemaRef("", openapi3.NewStringSchema())
	case reflect.Bool:
		return openapi3.NewSchemaRef("", openapi3.NewBoolSchema())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint8, reflect.Uint16, reflect.Uint32:
		return openapi3.NewSchemaRef("", openapi3.NewIntegerSchema())
	case reflect.Float32, reflect.Float64:
		return openapi3.NewSchemaRef("", openapi3.NewFloat64Schema())
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return openapi3.NewSchemaRef("", openapi3.NewStringSchema().WithFormat("byte"))
		}
		arr := openapi3.NewArraySchema()
		arr.Items = g.ref(t.Elem())
		return openapi3.NewSchemaRef("", arr)
	case reflect.Map:
		obj := openapi3.NewObjectSchema()
		obj.AdditionalProperties = openapi3.AdditionalProperties{Schema: g.ref(t.Elem())}
		return openapi3.NewSchemaRef("", obj)
	case reflect.Interface:
		return openapi3.NewSchemaRef("", openapi3.NewSchema())
	case reflect.Struct:
		name := schemaName(t)
		if _, ok := g.schemas[name]; !ok {
			g.schemas[name] = nil // stops recursion on self-referencing types
			obj := openapi3.NewObjectSchema()
			var required []string
			g.fields(t, obj, &required)
			obj.Required = required
			g.schemas[name] = openapi3.NewSchemaRef("", obj)
		}
		return openapi3.NewSchemaRef("#/components/schemas/"+name, nil)
	}
	return openapi3.NewSchemaRef("", openapi3.NewSchema())
}

func (g *schemaGen) fields(t reflect.Type, obj *openapi3.Schema, required *[]string) {
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" || !f.IsExported() {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				g.fields(ft, obj, required)
				continue
			}
		}
		if name == "" {
			name = f.Name
		}
		ref := g.ref(f.Type)
		nullable := f.Type.Kind() == reflect.Pointer || f.Type.Kind() == reflect.Slice || f.Type.Kind() == reflect.Map ||
			f.Type.Kind() == reflect.Interface
		if nullable && ref.Ref == "" && ref.Value != nil {
			ref.Value.Nullable = true
		}
		if nullable && ref.Ref != "" {
			ref = openapi3.NewSchemaRef("", &openapi3.Schema{Nullable: true, AllOf: openapi3.SchemaRefs{ref}})
		}
		obj.WithPropertyRef(name, ref)
		if !strings.Contains(opts, "omitempty") && f.Type.Kind() != reflect.Pointer {
			*required = append(*required, name)
		}
	}
}

func schemaName(t reflect.Type) string {
	name := t.Name()
	pkg := t.PkgPath()
	if i := strings.LastIndex(pkg, "/"); i >= 0 {
		pkg = pkg[i+1:]
	}
	clean := regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(name, "_")
	if strings.HasPrefix(name, "Items[") {
		inner := name[len("Items[") : len(name)-1]
		if i := strings.LastIndex(inner, "."); i >= 0 {
			inner = inner[i+1:]
		}
		inner = strings.TrimLeft(inner, "*[]")
		return "Items_" + regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(inner, "")
	}
	if pkg == "" || pkg == "web" {
		return clean
	}
	return strings.ToUpper(pkg[:1]) + pkg[1:] + clean
}

// RoutesWithoutTypes lists JSON routes that name no request or answer type; the spec test fails on them.
func (s *Server) RoutesWithoutTypes() []string {
	var out []string
	for _, r := range s.routes {
		if r.NoBody {
			continue
		}
		if (r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH") && r.In == nil && !r.Upload {
			out = append(out, fmt.Sprintf("%s %s: no request type", r.Method, r.Path))
		}
	}
	return out
}
