package entity

import (
	"testing"

	"go.opentelemetry.io/collector/pdata/pcommon"
	semconv "go.opentelemetry.io/otel/semconv/v1.41.0"

	"github.com/stretchr/testify/assert"

	"github.com/ExplorViz/otel-collector/common/attrib"
)

func exampleResource() *pcommon.Resource {
	r := pcommon.NewResource()
	r.Attributes().PutStr(string(semconv.ServiceNameKey), "example-service")
	return &r
}

func exampleScope() *pcommon.InstrumentationScope {
	sc := pcommon.NewInstrumentationScope()
	sc.SetName("example-scope")
	return &sc
}

func exampleTelemetryReader() attrib.TelemetryReader {
	attrs := pcommon.NewMap()
	tr := attrib.TelemetryReader{
		Resource: exampleResource(),
		Scope:    exampleScope(),
		Attrs:    &attrs,
	}
	return tr
}

func TestExtractHTTPServerEntity(t *testing.T) {
	tr := exampleTelemetryReader()
	tr.Attrs.PutStr("http.method", "GET")
	tr.Attrs.PutStr("http.route", "/api/products/[productId]")

	entity, err := extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "example-service", entity.ServiceName)
	assert.Equal(t, "example-scope", entity.ScopeName)
	assert.Equal(t, "GET", entity.Method)
	assert.Equal(t, "/api/products/[productId]", entity.Route)
	assert.NotEmpty(t, entity.TelemetryKey())
}

func TestExtractHTTPServerEntityNoMethod(t *testing.T) {
	tr := exampleTelemetryReader()
	tr.Attrs.PutStr("http.route", "/api/products/[productId]")

	entity, err := extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "example-service", entity.ServiceName)
	assert.Equal(t, "example-scope", entity.ScopeName)
	assert.Equal(t, "", entity.Method)
	assert.Equal(t, "/api/products/[productId]", entity.Route)
	assert.NotEmpty(t, entity.TelemetryKey())
}

func TestExtractHTTPServerEntityURLTemplate(t *testing.T) {
	tr := exampleTelemetryReader()
	tr.Attrs.PutStr("http.method", "GET")
	tr.Attrs.PutStr("url.template", "/api/products/[productId]")

	entity, err := extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "example-service", entity.ServiceName)
	assert.Equal(t, "example-scope", entity.ScopeName)
	assert.Equal(t, "GET", entity.Method)
	assert.Equal(t, "/api/products/[productId]", entity.Route)
	assert.NotEmpty(t, entity.TelemetryKey())
}

func TestExtractHTTPServerEntityURLPath(t *testing.T) {
	tr := exampleTelemetryReader()

	// Regular API path

	tr.Attrs.PutStr("http.method", "GET")
	tr.Attrs.PutStr("url.path", "/api/products")

	entity, err := extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "example-service", entity.ServiceName)
	assert.Equal(t, "example-scope", entity.ScopeName)
	assert.Equal(t, "GET", entity.Method)
	assert.Equal(t, "/api/products", entity.Route)
	assert.NotEmpty(t, entity.TelemetryKey())

	// Static resource

	tr.Attrs.PutStr("url.path", "/productImages/telescope.jpg")

	entity, err = extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, HTTPStaticResourceRoute, entity.Route)

	// High-cardinality path segment

	tr.Attrs.PutStr("url.path", "/api/products/RWFzdGVyIEVnZyA6RA==")

	entity, err = extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "/api/products/"+highCardinalityPathSegmentReplacement, entity.Route)

	// API version specifier

	tr.Attrs.PutStr("url.path", "/api/v1/products")

	entity, err = extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "/api/v1/products", entity.Route)
}

func TestExtractHTTPServerEntityURLFull(t *testing.T) {
	tr := exampleTelemetryReader()

	// Regular API path

	tr.Attrs.PutStr("http.method", "GET")
	tr.Attrs.PutStr("url.full", "http://localhost:8080/api/products?q=somequerytoignore")

	entity, err := extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "example-service", entity.ServiceName)
	assert.Equal(t, "example-scope", entity.ScopeName)
	assert.Equal(t, "GET", entity.Method)
	assert.Equal(t, "/api/products", entity.Route)
	assert.NotEmpty(t, entity.TelemetryKey())

	// Static resource

	tr.Attrs.PutStr("url.full", "http://localhost:8080/productImages/telescope.jpg?q=somequerytoignore")

	entity, err = extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, HTTPStaticResourceRoute, entity.Route)

	// High-cardinality path segment

	tr.Attrs.PutStr("url.full", "http://localhost:8080/api/products/RWFzdGVyIEVnZyA6RA==")

	entity, err = extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "/api/products/"+highCardinalityPathSegmentReplacement, entity.Route)

	// API version specifier

	tr.Attrs.PutStr("url.full", "/api/v1/products")

	entity, err = extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "/api/v1/products", entity.Route)
}

func TestExtractHTTPServerEntityDeprecatedHTTPUrl(t *testing.T) {
	tr := exampleTelemetryReader()
	tr.Attrs.PutStr("http.method", "GET")
	tr.Attrs.PutStr("http.url", "http://localhost:8080/api/products?q=somequerytoignore")

	entity, err := extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "example-service", entity.ServiceName)
	assert.Equal(t, "example-scope", entity.ScopeName)
	assert.Equal(t, "GET", entity.Method)
	assert.Equal(t, "/api/products", entity.Route)
	assert.NotEmpty(t, entity.TelemetryKey())

	tr.Attrs.PutStr("http.url", "http://localhost:8080/productImages/telescope.jpg?q=somequerytoignore")

	entity, err = extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, HTTPStaticResourceRoute, entity.Route)
}

func TestExtractHTTPServerEntityDeprecatedHTTPTarget(t *testing.T) {
	tr := exampleTelemetryReader()
	tr.Attrs.PutStr("http.method", "GET")
	tr.Attrs.PutStr("http.target", "/api/products?q=somequerytoignore")

	entity, err := extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, "example-service", entity.ServiceName)
	assert.Equal(t, "example-scope", entity.ScopeName)
	assert.Equal(t, "GET", entity.Method)
	assert.Equal(t, "/api/products", entity.Route)
	assert.NotEmpty(t, entity.TelemetryKey())

	tr.Attrs.PutStr("http.url", "/productImages/telescope.jpg?q=somequerytoignore")

	entity, err = extractHTTPServerEntity(tr)

	assert.Nil(t, err)
	assert.Equal(t, HTTPStaticResourceRoute, entity.Route)
}

func TestExtractHTTPServerEntityMissingServiceName(t *testing.T) {
	tr := exampleTelemetryReader()
	tr.Resource.Attributes().Remove(string(semconv.ServiceNameKey))

	_, err := extractHTTPServerEntity(tr)

	assert.NotNil(t, err)
}

func TestExtractHTTPServerEntityMissingRoute(t *testing.T) {
	tr := exampleTelemetryReader()
	tr.Attrs.PutStr("http.method", "GET")

	_, err := extractHTTPServerEntity(tr)

	assert.NotNil(t, err)
}
