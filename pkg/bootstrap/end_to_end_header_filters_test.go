package bootstrap_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/drathveloper/go-cloud-gateway/pkg/bootstrap"
	"github.com/drathveloper/go-cloud-gateway/pkg/filter"
)

// A header filter that could not do anything must be reported when the gateway starts.
func TestInitialize_RejectsHeaderFiltersWithoutEffect(t *testing.T) {
	const routes = `
  routes:
    - id: r1
      uri: http://localhost:8081
`
	headerFilter := func(filterName, header, indent string) string {
		return indent + "- name: " + filterName + "\n" +
			indent + "  args:\n" +
			indent + "    name: \"" + header + "\"\n" +
			indent + "    value: any\n"
	}
	tests := []struct {
		expectedErr error
		name        string
		cfgYAML     string
	}{
		{
			name:        "request header in a route",
			cfgYAML:     "gateway:" + routes + "      filters:\n" + headerFilter("SetRequestHeader", "Proxy-Authorization", "        "),
			expectedErr: filter.ErrManagedHeader,
		},
		{
			name:        "response header in a route",
			cfgYAML:     "gateway:" + routes + "      filters:\n" + headerFilter("RemoveResponseHeader", "content-length", "        "),
			expectedErr: filter.ErrManagedHeader,
		},
		{
			name:        "removed host in a route",
			cfgYAML:     "gateway:" + routes + "      filters:\n" + headerFilter("RemoveRequestHeader", "host", "        "),
			expectedErr: filter.ErrHostRequestHeader,
		},
		{
			name:        "invalid name in a global filter",
			cfgYAML:     "gateway:\n  global-filters:\n" + headerFilter("AddResponseHeader", "X-Tag:", "    ") + routes,
			expectedErr: filter.ErrInvalidHeaderName,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := bootstrap.Initialize(bootstrap.NewOptionsBuilder(readYAMLConfig(t, tt.cfgYAML)).Build())

			if !errors.Is(err, tt.expectedErr) {
				t.Errorf("expected err %v actual %v", tt.expectedErr, err)
			}
		})
	}
}

const removeHopByHopYAML = `
gateway:
  routes:
    - id: r1
      uri: %BACKEND%
      filters:
        - name: RemoveRequestHeader
          args:
            name: Proxy-Authorization
        - name: RemoveResponseHeader
          args:
            name: Keep-Alive
`

// Removing a header that the gateway never forwards is accepted: the configuration gets
// what it asks for.
func TestEndToEnd_RemovedHopByHopHeadersAreNotForwarded(t *testing.T) {
	seen := make(chan http.Header, 1)
	backend := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seen <- request.Header
		writer.Header().Set("Keep-Alive", "timeout=5")
		writer.Header().Set("X-Backend", "backend")
	}))
	t.Cleanup(backend.Close)
	gatewayServer := startEndToEndGateway(t, withBackend(removeHopByHopYAML, backend.URL))
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, gatewayServer.URL, nil)
	if err != nil {
		t.Fatalf("failed to build request: %v", err)
	}
	request.Header.Set("Proxy-Authorization", "Basic any")
	request.Header.Set("X-Client", "client")

	res := doEndToEndRequest(t, gatewayServer.Client(), request)

	assertHeaders(t, "backend", <-seen, map[string][]string{"X-Client": {"client"}, "Proxy-Authorization": nil})
	assertHeaders(t, "client", res.header, map[string][]string{"X-Backend": {"backend"}, "Keep-Alive": nil})
}
