package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// withBackend returns the YAML configuration with the URL of the backend in its place.
func withBackend(cfgYAML, backendURL string) string {
	return strings.ReplaceAll(cfgYAML, "%BACKEND%", backendURL)
}

// assertHeaders checks the values of the given headers. A header with no expected values
// must be absent.
func assertHeaders(t *testing.T, receiver string, actual http.Header, expected map[string][]string) {
	t.Helper()
	for name, values := range expected {
		if !slices.Equal(actual.Values(name), values) {
			t.Errorf("expected the %s to receive %s=%q, actual %q", receiver, name, values, actual.Values(name))
		}
	}
}

const connectionHeaderYAML = `
gateway:
  routes:
    - id: r1
      uri: %BACKEND%
      filters:
        - name: SetRequestHeader
          args:
            name: X-Route
            value: r1
        - name: AddRequestHeader
          args:
            name: X-Tag
            value: gateway
        - name: SetResponseHeader
          args:
            name: X-Frame-Options
            value: DENY
        - name: AddResponseHeader
          args:
            name: X-Tag
            value: gateway
`

// The Connection header names headers that are only meant for the next hop. It speaks for
// the peer that sent it, so it can take away headers of that peer but not the ones the
// gateway sets.
func TestEndToEnd_ConnectionHeaderDoesNotRemoveGatewayHeaders(t *testing.T) {
	seen := make(chan http.Header, 1)
	backend := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seen <- request.Header
		writer.Header().Set("Connection", "x-frame-options, X-Tag, X-Backend-Hop")
		writer.Header().Set("X-Frame-Options", "ALLOWALL")
		writer.Header().Set("X-Tag", "backend")
		writer.Header().Set("X-Backend-Hop", "backend")
		writer.Header().Set("X-Backend", "backend")
	}))
	t.Cleanup(backend.Close)
	gatewayServer := startEndToEndGateway(t, withBackend(connectionHeaderYAML, backend.URL))
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, gatewayServer.URL, nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}
	request.Host = "gw.example.org"
	request.Header = http.Header{
		"Connection": {
			"x-route, X-Tag, X-Client-Hop",
			"X-Forwarded-For, X-Forwarded-Host, X-Forwarded-Proto",
		},
		"X-Forwarded-For": {"198.51.100.1"},
		"X-Route":         {"client"},
		"X-Tag":           {"client"},
		"X-Client-Hop":    {"client"},
		"X-Client":        {"client"},
	}

	res := doEndToEndRequest(t, gatewayServer.Client(), request)

	assertHeaders(t, "backend", <-seen, map[string][]string{
		"X-Route":           {"r1"},
		"X-Tag":             {"gateway"},
		"X-Forwarded-For":   {"198.51.100.1, 127.0.0.1"},
		"X-Forwarded-Host":  {"gw.example.org"},
		"X-Forwarded-Proto": {"http"},
		"X-Client":          {"client"},
		"X-Client-Hop":      nil,
		"Connection":        nil,
	})
	assertHeaders(t, "client", res.header, map[string][]string{
		"X-Frame-Options": {"DENY"},
		"X-Tag":           {"gateway"},
		"X-Backend":       {"backend"},
		"X-Backend-Hop":   nil,
		"Connection":      nil,
	})
}

const connectionHeaderRateLimitYAML = `
gateway:
  routes:
    - id: r1
      uri: %BACKEND%
      filters:
        - name: RateLimit
          args:
            type: in-memory
            key: ip
            rate: 1
            burst: 1
`

// Behind a proxy that sets X-Forwarded-For and lets the Connection header of the client
// through, a client must not be able to hide its address from the gateway.
func TestEndToEnd_ConnectionHeaderDoesNotHideTheClientAddress(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(backend.Close)
	gatewayServer := startEndToEndGateway(t, withBackend(connectionHeaderRateLimitYAML, backend.URL))

	for _, sent := range []struct {
		address  string
		expected int
	}{
		{address: "198.51.100.1", expected: http.StatusOK},
		{address: "198.51.100.2", expected: http.StatusOK},
		{address: "198.51.100.1", expected: http.StatusTooManyRequests},
	} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, gatewayServer.URL, nil)
		if err != nil {
			t.Fatalf("failed to build request: %v", err)
		}
		request.Header.Set("Connection", "X-Forwarded-For")
		request.Header.Set("X-Forwarded-For", sent.address)

		if res := doEndToEndRequest(t, gatewayServer.Client(), request); res.status != sent.expected {
			t.Errorf("expected status %d for %s, actual %d", sent.expected, sent.address, res.status)
		}
	}
}
