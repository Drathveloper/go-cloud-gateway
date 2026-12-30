package bootstrap_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/drathveloper/go-cloud-gateway/pkg/bootstrap"
)

const removedHeadersYAML = `
gateway:
  httpclient:
    insecure-tls-verify: true
    enable-http2: true
  routes:
    - id: r1
      uri: %BACKEND%
      filters:
        - name: RemoveRequestHeader
          args:
            name: user-agent
        - name: RemoveResponseHeader
          args:
            name: date
        - name: RemoveResponseHeader
          args:
            name: content-type
`

// net/http writes a User-Agent in the requests that have none, and a Date and a
// Content-Type in the responses: a header that a filter removes must not come back with
// another value.
func TestEndToEnd_RemovedHeadersAreNotReplaced(t *testing.T) {
	tests := []struct {
		start      func(server *httptest.Server)
		name       string
		protoMajor int
	}{
		{name: "HTTP/1", start: (*httptest.Server).Start, protoMajor: 1},
		{
			name: "HTTP/2",
			start: func(server *httptest.Server) {
				server.EnableHTTP2 = true
				server.StartTLS()
			},
			protoMajor: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seen := make(chan *http.Request, 1)
			backend := httptest.NewUnstartedServer(http.HandlerFunc(
				func(writer http.ResponseWriter, request *http.Request) {
					seen <- request
					writer.Header().Set("Date", "Tue, 01 Jan 2030 00:00:00 GMT")
					writer.Header().Set("Content-Type", "application/x-backend")
					writer.Header().Set("X-Backend", "backend")
					_, _ = io.WriteString(writer, "<html></html>")
				}))
			tt.start(backend)
			t.Cleanup(backend.Close)
			cfg := readYAMLConfig(t, withBackend(removedHeadersYAML, backend.URL))
			gatewayServer := newEndToEndGateway(t, bootstrap.NewOptionsBuilder(cfg).Build())
			tt.start(gatewayServer)
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, gatewayServer.URL, nil)
			if err != nil {
				t.Fatalf("failed to build request: %v", err)
			}
			request.Header.Set("User-Agent", "client")
			request.Header.Set("X-Client", "client")

			res := doEndToEndRequest(t, gatewayServer.Client(), request)

			received := <-seen
			if received.ProtoMajor != tt.protoMajor || res.protoMajor != tt.protoMajor {
				t.Errorf("expected HTTP/%d in both connections, actual HTTP/%d to the backend and HTTP/%d to the client",
					tt.protoMajor, received.ProtoMajor, res.protoMajor)
			}
			assertHeaders(t, "backend", received.Header, map[string][]string{
				"User-Agent": nil,
				"X-Client":   {"client"},
			})
			assertHeaders(t, "client", res.header, map[string][]string{
				"Date":         nil,
				"Content-Type": nil,
				"X-Backend":    {"backend"},
			})
			if string(res.body) != "<html></html>" {
				t.Errorf("expected the body of the backend, actual %q", res.body)
			}
		})
	}
}

// Accept-Encoding is the exception: a request that ends up without it is one the gateway
// negotiates gzip for, unless disable-compression is set.
func TestEndToEnd_RemovedAcceptEncoding(t *testing.T) {
	tests := []struct {
		name               string
		expected           []string
		disableCompression bool
	}{
		{name: "compression by the gateway", disableCompression: false, expected: []string{gzipEncoding}},
		{name: "no compression by the gateway", disableCompression: true, expected: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seen := make(chan http.Header, 1)
			backend := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
				seen <- request.Header
			}))
			t.Cleanup(backend.Close)
			gatewayServer := startEndToEndGateway(t, fmt.Sprintf(`
gateway:
  httpclient:
    disable-compression: %t
  routes:
    - id: r1
      uri: %s
      filters:
        - name: RemoveRequestHeader
          args:
            name: Accept-Encoding
`, tt.disableCompression, backend.URL))
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, gatewayServer.URL, nil)
			if err != nil {
				t.Fatalf("failed to build request: %v", err)
			}
			request.Header.Set(acceptEncodingHeader, "br")

			doEndToEndRequest(t, gatewayServer.Client(), request)

			assertHeaders(t, "backend", <-seen, map[string][]string{acceptEncodingHeader: tt.expected})
		})
	}
}
