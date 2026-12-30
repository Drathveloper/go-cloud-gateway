package bootstrap_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/drathveloper/go-cloud-gateway/pkg/bootstrap"
	"github.com/drathveloper/go-cloud-gateway/pkg/filter"
)

const hostRateLimitYAML = `
gateway:
  routes:
    - id: r1
      uri: http://localhost:8081
      filters:
        - name: RateLimit
          args:
            type: in-memory
            key: header
            header-name: host
            rate: 1
            burst: 1
`

// net/http takes the Host header out of the headers of the request. Each host must have a
// bucket of its own, and only one however the client writes it.
func TestEndToEnd_RateLimitByHost(t *testing.T) {
	gatewayServer := startRoutedGateway(t, hostRateLimitYAML)

	for _, sent := range []struct {
		host     string
		expected int
	}{
		{host: "a.example.org", expected: http.StatusOK},
		{host: "b.example.org", expected: http.StatusOK},
		{host: "a.example.org", expected: http.StatusTooManyRequests},
		{host: "A.Example.ORG", expected: http.StatusTooManyRequests},
		{host: "a.example.org:8080", expected: http.StatusTooManyRequests},
		{host: "a.example.org.", expected: http.StatusTooManyRequests},
	} {
		status, _ := sendPredicateRequest(t, gatewayServer, predicateRequest{host: sent.host})

		if status != sent.expected {
			t.Errorf("expected status %d for host %s, actual %d", sent.expected, sent.host, status)
		}
	}
}

// The transport sends the host of the route and ignores a Host header, so a filter that
// sets one would do nothing.
func TestInitialize_RejectsFiltersThatSetTheHost(t *testing.T) {
	const routes = `
  routes:
    - id: r1
      uri: http://localhost:8081
`
	setHost := func(filterName, indent string) string {
		return indent + "- name: " + filterName + "\n" +
			indent + "  args:\n" +
			indent + "    name: host\n" +
			indent + "    value: other.example.org\n"
	}
	tests := []struct {
		name    string
		cfgYAML string
	}{
		{
			name:    "SetRequestHeader in a route",
			cfgYAML: "gateway:" + routes + "      filters:\n" + setHost("SetRequestHeader", "        "),
		},
		{
			name:    "AddRequestHeader in a route",
			cfgYAML: "gateway:" + routes + "      filters:\n" + setHost("AddRequestHeader", "        "),
		},
		{
			name:    "SetRequestHeader as a global filter",
			cfgYAML: "gateway:\n  global-filters:\n" + setHost("SetRequestHeader", "    ") + routes,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := bootstrap.Initialize(bootstrap.NewOptionsBuilder(readYAMLConfig(t, tt.cfgYAML)).Build())

			if !errors.Is(err, filter.ErrHostRequestHeader) {
				t.Errorf("expected err %v actual %v", filter.ErrHostRequestHeader, err)
			}
		})
	}
}
