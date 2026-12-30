package bootstrap_test

import (
	"fmt"
	"io"
	"maps"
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

// automaticHeadersProtocols are the protocols the headers net/http writes on its own are
// tested with, on both sides of the gateway: each one has an implementation of its own.
var automaticHeadersProtocols = []struct {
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

// exchangeHeaders sends a request with the given headers through a gateway with the given
// configuration, to a backend that answers with the given headers. It returns the headers
// the backend and the client get. A header without values is not sent.
func exchangeHeaders(
	t *testing.T,
	cfgYAML string,
	start func(server *httptest.Server),
	protoMajor int,
	requestHeaders, responseHeaders http.Header) (http.Header, http.Header) {
	t.Helper()
	const body = "<html></html>"
	seen := make(chan *http.Request, 1)
	backend := httptest.NewUnstartedServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			seen <- request
			maps.Copy(writer.Header(), responseHeaders)
			_, _ = io.WriteString(writer, body)
		}))
	start(backend)
	t.Cleanup(backend.Close)
	cfg := readYAMLConfig(t, withBackend(cfgYAML, backend.URL))
	gatewayServer := newEndToEndGateway(t, bootstrap.NewOptionsBuilder(cfg).Build())
	start(gatewayServer)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, gatewayServer.URL, nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}
	request.Header = requestHeaders

	res := doEndToEndRequest(t, gatewayServer.Client(), request)

	received := <-seen
	if received.ProtoMajor != protoMajor || res.protoMajor != protoMajor {
		t.Errorf("expected HTTP/%d in both connections, actual HTTP/%d to the backend and HTTP/%d to the client",
			protoMajor, received.ProtoMajor, res.protoMajor)
	}
	if string(res.body) != body {
		t.Errorf("expected the body of the backend, actual %q", res.body)
	}
	return received.Header, res.header
}

// net/http writes a User-Agent in the requests that have none, and a Date and a
// Content-Type in the responses: a header that a filter removes must not come back with
// another value.
func TestEndToEnd_RemovedHeadersAreNotReplaced(t *testing.T) {
	for _, tt := range automaticHeadersProtocols {
		t.Run(tt.name, func(t *testing.T) {
			toBackend, toClient := exchangeHeaders(t, removedHeadersYAML, tt.start, tt.protoMajor,
				http.Header{"User-Agent": {"client"}, "X-Client": {"client"}},
				http.Header{
					"Date":         {"Tue, 01 Jan 2030 00:00:00 GMT"},
					"Content-Type": {"application/x-backend"},
					"X-Backend":    {"backend"},
				})

			assertHeaders(t, "backend", toBackend, map[string][]string{
				"User-Agent": nil,
				"X-Client":   {"client"},
			})
			assertHeaders(t, "client", toClient, map[string][]string{
				"Date":         nil,
				"Content-Type": nil,
				"X-Backend":    {"backend"},
			})
		})
	}
}

const noFiltersYAML = `
gateway:
  httpclient:
    insecure-tls-verify: true
    enable-http2: true
  routes:
    - id: r1
      uri: %BACKEND%
`

// The gateway must not speak for the client or for the backend: it does not name a client
// that did not, nor guess the type of a body. A Date is different, as a proxy has to add it
// to the responses that come without it (RFC 9110 section 6.6.1).
func TestEndToEnd_MissingHeadersAreNotAdded(t *testing.T) {
	for _, tt := range automaticHeadersProtocols {
		t.Run(tt.name, func(t *testing.T) {
			toBackend, toClient := exchangeHeaders(t, noFiltersYAML, tt.start, tt.protoMajor,
				http.Header{"User-Agent": nil, "X-Client": {"client"}},
				http.Header{"Date": nil, "Content-Type": nil, "X-Backend": {"backend"}})

			assertHeaders(t, "backend", toBackend, map[string][]string{
				"User-Agent": nil,
				"X-Client":   {"client"},
			})
			assertHeaders(t, "client", toClient, map[string][]string{
				"Content-Type": nil,
				"X-Backend":    {"backend"},
			})
			if _, err := http.ParseTime(toClient.Get("Date")); err != nil {
				t.Errorf("expected the client to receive the date of the gateway, actual %q", toClient["Date"])
			}
		})
	}
}

// The headers of the messages that have them are forwarded as they are.
func TestEndToEnd_PresentHeadersAreForwarded(t *testing.T) {
	for _, tt := range automaticHeadersProtocols {
		t.Run(tt.name, func(t *testing.T) {
			response := http.Header{
				"Date":         {"Tue, 01 Jan 2030 00:00:00 GMT"},
				"Content-Type": {"application/x-backend"},
			}

			toBackend, toClient := exchangeHeaders(t, noFiltersYAML, tt.start, tt.protoMajor,
				http.Header{"User-Agent": {"client"}}, response)

			assertHeaders(t, "backend", toBackend, map[string][]string{"User-Agent": {"client"}})
			assertHeaders(t, "client", toClient, response)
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
