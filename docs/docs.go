// Package docs embeds the OpenAPI specification served by the API at /swagger.
package docs

import _ "embed"

// SwaggerYAML is the raw OpenAPI 3.0 document, embedded into the binary.
//
//go:embed swagger.yaml
var SwaggerYAML []byte
