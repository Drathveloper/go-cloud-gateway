package ratelimit_test

import (
	"net/url"
	"testing"

	"github.com/drathveloper/go-cloud-gateway/pkg/gateway"
	"github.com/drathveloper/go-cloud-gateway/pkg/ratelimit"
)

func TestNewIPKeyFuncBuilder(t *testing.T) {
	builder := ratelimit.NewIPKeyFuncBuilder()

	keyFunc, err := builder.Build(nil)

	if err != nil {
		t.Error(err)
	}
	if keyFunc == nil {
		t.Error("key func is nil")
	}

	ctx, _ := gateway.NewGatewayContext(t.Context(), &gateway.Route{}, &gateway.Request{
		RemoteAddr: "127.0.0.1",
	})
	key := keyFunc(ctx)

	if key != "127.0.0.1" {
		t.Error("key is not 127.0.0.1")
	}
}

func TestNewPathKeyFuncBuilder(t *testing.T) {
	builder := ratelimit.NewPathKeyFuncBuilder()

	keyFunc, err := builder.Build(nil)

	if err != nil {
		t.Error(err)
	}
	if keyFunc == nil {
		t.Error("key func is nil")
	}

	ctx, _ := gateway.NewGatewayContext(t.Context(), &gateway.Route{}, &gateway.Request{
		URL: &url.URL{
			Path: "/test",
		},
	})
	key := keyFunc(ctx)

	if key != "/test" {
		t.Error("key is not /test")
	}
}

func TestNewPathAndMethodKeyFuncBuilder(t *testing.T) {
	builder := ratelimit.NewPathAndMethodKeyFuncBuilder()

	keyFunc, err := builder.Build(nil)

	if err != nil {
		t.Error(err)
	}
	if keyFunc == nil {
		t.Error("key func is nil")
	}

	ctx, _ := gateway.NewGatewayContext(t.Context(), &gateway.Route{}, &gateway.Request{
		URL: &url.URL{
			Path: "/test",
		},
		Method: "GET",
	})
	key := keyFunc(ctx)

	if key != "GET/test" {
		t.Error("key is not GET/test")
	}
}

// The forms of a path that take a request to the same route share their bucket.
func TestPathKeyFuncs_SameKeyForTheSameRoute(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		expected string
	}{
		{name: "clean path should be the key", target: "/a/b", expected: "/a/b"},
		{name: "trailing separator should be ignored", target: "/a/b/", expected: "/a/b"},
		{name: "encoded separator should be a separator", target: "/a%2Fb", expected: "/a/b"},
		{name: "repeated separators should count as one", target: "/a%2F%2Fb", expected: "/a/b"},
		{name: "root should be the key", target: "/", expected: "/"},
		{name: "case should be kept", target: "/A/b", expected: "/A/b"},
		{name: "empty path should be the empty key", target: "", expected: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requestURL, err := url.Parse(tt.target)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := gateway.NewGatewayContext(t.Context(), &gateway.Route{}, &gateway.Request{
				URL:    requestURL,
				Method: "GET",
			})
			defer cancel()

			if actual := ratelimit.NewPathKeyFunc()(ctx); actual != tt.expected {
				t.Errorf("expected key %q actual %q", tt.expected, actual)
			}
			if actual := ratelimit.NewPathAndMethodKeyFunc()(ctx); actual != "GET"+tt.expected {
				t.Errorf("expected key %q actual %q", "GET"+tt.expected, actual)
			}
		})
	}
}

func TestNewHeaderKeyFuncBuilder_ShouldSucceed(t *testing.T) {
	builder := ratelimit.NewHeaderKeyFuncBuilder()

	keyFunc, err := builder.Build(map[string]any{
		"header-name": "X-Forwarded-For",
	})

	if err != nil {
		t.Error(err)
	}
	if keyFunc == nil {
		t.Error("key func is nil")
	}

	ctx, _ := gateway.NewGatewayContext(t.Context(), &gateway.Route{}, &gateway.Request{
		Headers: map[string][]string{"X-Forwarded-For": {"127.0.0.1"}},
	})
	key := keyFunc(ctx)

	if key != "127.0.0.1" {
		t.Error("key is not 127.0.0.1")
	}
}

func TestNewHeaderKeyFunc_HostIsTheHostOfTheRequest(t *testing.T) {
	keyFunc := ratelimit.NewHeaderKeyFunc("host")

	ctx, _ := gateway.NewGatewayContext(t.Context(), &gateway.Route{}, &gateway.Request{
		Host: "A.Example.org.:8080",
	})
	key := keyFunc(ctx)

	if key != "a.example.org" {
		t.Errorf("expected key a.example.org actual %s", key)
	}
}

func TestNewHeaderKeyFuncBuilder_ShouldReturnErrorWhenHeaderNameNotPresent(t *testing.T) {
	expectedErr := "failed to convert 'header-name' attribute: value is required"
	builder := ratelimit.NewHeaderKeyFuncBuilder()

	keyFunc, err := builder.Build(map[string]any{})

	if keyFunc != nil {
		t.Error("key func must be nil")
	}
	if err == nil {
		t.Error("expected error but got nil")
	}
	if err != nil && err.Error() != expectedErr {
		t.Errorf("expected %s got %s", expectedErr, err.Error())
	}
}

func TestNewQueryKeyFuncBuilder_ShouldSucceed(t *testing.T) {
	builder := ratelimit.NewQueryKeyFuncBuilder()

	keyFunc, err := builder.Build(map[string]any{
		"query-param": "test",
	})

	if err != nil {
		t.Error(err)
	}
	if keyFunc == nil {
		t.Error("key func is nil")
	}

	ctx, _ := gateway.NewGatewayContext(t.Context(), &gateway.Route{}, &gateway.Request{
		URL: &url.URL{
			RawQuery: "test=abc",
		},
	})
	key := keyFunc(ctx)

	if key != "abc" {
		t.Error("key is not abc")
	}
}

func TestNewQueryKeyFuncBuilder_ShouldReturnErrorWhenHeaderNameNotPresent(t *testing.T) {
	expectedErr := "failed to convert 'query-param' attribute: value is required"
	builder := ratelimit.NewQueryKeyFuncBuilder()

	keyFunc, err := builder.Build(map[string]any{})

	if keyFunc != nil {
		t.Error("key func must be nil")
	}
	if err == nil {
		t.Error("expected error but got nil")
	}
	if err != nil && err.Error() != expectedErr {
		t.Errorf("expected %s got %s", expectedErr, err.Error())
	}
}
