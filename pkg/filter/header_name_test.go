package filter_test

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/drathveloper/go-cloud-gateway/pkg/filter"
	"github.com/drathveloper/go-cloud-gateway/pkg/gateway"
)

const (
	addRequest     = filter.AddRequestHeaderFilterName
	setRequest     = filter.SetRequestHeaderFilterName
	removeRequest  = filter.RemoveRequestHeaderFilterName
	addResponse    = filter.AddResponseHeaderFilterName
	setResponse    = filter.SetResponseHeaderFilterName
	removeResponse = filter.RemoveResponseHeaderFilterName
)

// The header filters must reject the names they can do nothing with, and only those.
func TestHeaderFilterBuilders_HeaderName(t *testing.T) {
	all := []string{addRequest, setRequest, removeRequest, addResponse, setResponse, removeResponse}
	setters := []string{addRequest, setRequest, addResponse, setResponse}
	tests := []struct {
		expectedErr error
		name        string
		headers     []string
		rejectedBy  []string
	}{
		{
			name:        "host is only managed in the request",
			headers:     []string{"Host", "host", "hOST"},
			rejectedBy:  []string{addRequest, setRequest, removeRequest},
			expectedErr: filter.ErrHostRequestHeader,
		},
		{
			name:        "headers written from the length of the body cannot be set or removed",
			headers:     []string{"Content-Length", "content-length", "Transfer-Encoding", "transfer-ENCODING"},
			rejectedBy:  all,
			expectedErr: filter.ErrManagedHeader,
		},
		{
			name: "the other hop-by-hop headers can only be removed",
			headers: []string{
				"Connection", "connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
				"Proxy-Authorization", "Te", "TE", "Trailer", "Upgrade",
			},
			rejectedBy:  setters,
			expectedErr: filter.ErrManagedHeader,
		},
		{
			name:        "names that are not a header name",
			headers:     []string{"", " ", "X Tag", "X-Tag:", " X-Tag", "X-Tag\n", ":authority", "Trailer:X-Tag", "X-Ñ"},
			rejectedBy:  all,
			expectedErr: filter.ErrInvalidHeaderName,
		},
		{
			name: "any other header",
			headers: []string{
				"X-Tag", "x_tag", "Authorization", "User-Agent", "Accept-Encoding", "Expect", "Date",
				"Content-Type", "Content-Encoding", "Server", "X-Forwarded-Host", "X-Content-Length",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rejected := make(map[string]bool, len(tt.rejectedBy))
			for _, filterName := range tt.rejectedBy {
				rejected[filterName] = true
			}
			for _, filterName := range all {
				for _, header := range tt.headers {
					actual, err := filter.NewFactory(filter.BuilderRegistry).
						Build(filterName, map[string]any{"name": header, "value": "any"})

					if rejected[filterName] {
						if !errors.Is(err, tt.expectedErr) {
							t.Errorf("%s of %q: expected err %v actual %v", filterName, header, tt.expectedErr, err)
						}
						continue
					}
					if err != nil || actual == nil {
						t.Errorf("%s of %q: expected a filter, actual %v and err %v", filterName, header, actual, err)
					}
				}
			}
		})
	}
}

// A name without values is how net/http is told not to write a header of its own. The other
// removed headers must not leave their name behind.
func TestRemoveHeaderFilters_AutomaticHeaders(t *testing.T) {
	const later = "later"
	newContext := func(t *testing.T) *gateway.Context {
		t.Helper()
		newHeaders := func() http.Header {
			return http.Header{"User-Agent": {"any"}, "Date": {"any"}, "Content-Type": {"any"}, "X-Tag": {"any"}}
		}
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		if err != nil {
			t.Fatalf("failed to build request: %v", err)
		}
		request.Header = newHeaders()
		ctx, cancel := gateway.NewGatewayContext(t.Context(), &gateway.Route{}, gateway.NewGatewayRequest(request))
		t.Cleanup(cancel)
		ctx.Response = &gateway.Response{Headers: newHeaders()}
		return ctx
	}
	t.Run("request", func(t *testing.T) {
		ctx := newContext(t)
		for _, name := range []string{"user-agent", "date", "content-type", "x-tag"} {
			_ = filter.NewRemoveRequestHeaderFilter(name).PreProcess(ctx)
		}

		expected := http.Header{"User-Agent": nil}
		if !reflect.DeepEqual(ctx.Request.Headers, expected) {
			t.Errorf("expected %#v actual %#v", expected, ctx.Request.Headers)
		}

		_ = filter.NewAddRequestHeaderFilter("User-Agent", later).PreProcess(ctx)

		expected = http.Header{"User-Agent": {later}}
		if !reflect.DeepEqual(ctx.Request.Headers, expected) {
			t.Errorf("expected a later filter to set %#v actual %#v", expected, ctx.Request.Headers)
		}
	})
	t.Run("response", func(t *testing.T) {
		ctx := newContext(t)
		for _, name := range []string{"user-agent", "date", "content-type", "x-tag"} {
			_ = filter.NewRemoveResponseHeaderFilter(name).PostProcess(ctx)
		}

		expected := http.Header{"Date": nil, "Content-Type": nil}
		if !reflect.DeepEqual(ctx.Response.Headers, expected) {
			t.Errorf("expected %#v actual %#v", expected, ctx.Response.Headers)
		}

		_ = filter.NewAddResponseHeaderFilter("Content-Type", later).PostProcess(ctx)

		expected = http.Header{"Date": nil, "Content-Type": {later}}
		if !reflect.DeepEqual(ctx.Response.Headers, expected) {
			t.Errorf("expected a later filter to set %#v actual %#v", expected, ctx.Response.Headers)
		}
	})
}
