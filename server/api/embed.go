// Package api holds the OpenAPI file. It is generated from the server's routes with `server spec`,
// committed, and read by the web app's type generator.
package api

import _ "embed"

//go:embed openapi.json
var Spec []byte
