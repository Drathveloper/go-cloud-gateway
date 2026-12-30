package shared_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/drathveloper/go-cloud-gateway/internal/pkg/shared"
)

func TestRemoveConnectionHeaders(t *testing.T) {
	tests := []struct {
		header   http.Header
		expected http.Header
		name     string
	}{
		{
			name: "nominated headers are removed in any case and from any line",
			header: http.Header{
				"Connection":   {"close, x-first-hop ,, X-SECOND-HOP", "X-Third-Hop"},
				"X-First-Hop":  {"1"},
				"X-Second-Hop": {"2"},
				"X-Third-Hop":  {"3", "4"},
				"X-Request-Id": {"abc123"},
			},
			expected: http.Header{"X-Request-Id": {"abc123"}},
		},
		{
			name: "headers with the address of the client are kept",
			header: http.Header{
				"Connection":        {"x-forwarded-for, X-Real-IP, X-Forwarded-Host"},
				"X-Forwarded-For":   {"198.51.100.1"},
				"X-Real-Ip":         {"198.51.100.1"},
				"X-Forwarded-Host":  {"example.org"},
				"X-Forwarded-Proto": {"https"},
			},
			expected: http.Header{
				"X-Forwarded-For":   {"198.51.100.1"},
				"X-Real-Ip":         {"198.51.100.1"},
				"X-Forwarded-Proto": {"https"},
			},
		},
		{
			name: "hop-by-hop headers that are not nominated are kept",
			header: http.Header{
				"Connection": {"keep-alive"},
				"Upgrade":    {"websocket"},
			},
			expected: http.Header{"Upgrade": {"websocket"}},
		},
		{
			name:     "nil header map is a no-op",
			header:   nil,
			expected: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shared.RemoveConnectionHeaders(tt.header)

			if !reflect.DeepEqual(tt.expected, tt.header) {
				t.Errorf("expected header %v actual %v", tt.expected, tt.header)
			}
		})
	}
}

func TestRemoveHopByHopHeaders(t *testing.T) {
	tests := []struct {
		header   http.Header
		expected http.Header
		name     string
	}{
		{
			name: "well-known hop-by-hop headers are removed",
			header: http.Header{
				"Connection":          {"keep-alive"},
				"Proxy-Connection":    {"keep-alive"},
				"Keep-Alive":          {"timeout=5"},
				"Proxy-Authenticate":  {"Basic"},
				"Proxy-Authorization": {"Basic Zm9v"},
				"Te":                  {"trailers"},
				"Trailer":             {"X-Checksum"},
				"Transfer-Encoding":   {"chunked"},
				"Upgrade":             {"websocket"},
				"Content-Type":        {"application/json"},
			},
			expected: http.Header{
				"Content-Type": {"application/json"},
			},
		},
		{
			name: "headers nominated by the Connection header are removed",
			header: http.Header{
				"Connection":   {"close, X-Custom-Hop"},
				"X-Custom-Hop": {"value"},
				"X-Request-Id": {"abc123"},
			},
			expected: http.Header{
				"X-Request-Id": {"abc123"},
			},
		},
		{
			name: "end-to-end headers are kept",
			header: http.Header{
				"Authorization": {"Bearer token"},
				"Content-Type":  {"application/json"},
				"Accept":        {"*/*"},
			},
			expected: http.Header{
				"Authorization": {"Bearer token"},
				"Content-Type":  {"application/json"},
				"Accept":        {"*/*"},
			},
		},
		{
			name:     "empty header map is a no-op",
			header:   http.Header{},
			expected: http.Header{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shared.RemoveHopByHopHeaders(tt.header)

			if !reflect.DeepEqual(tt.expected, tt.header) {
				t.Errorf("expected header %v actual %v", tt.expected, tt.header)
			}
		})
	}
}

func TestIsHopByHopHeader(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{name: "Connection", expected: true},
		{name: "TE", expected: true},
		{name: "proxy-authorization", expected: true},
		{name: "Transfer-Encoding", expected: true},
		{name: "Content-Length", expected: false},
		{name: "Host", expected: false},
		{name: "X-Connection", expected: false},
		{name: "", expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if actual := shared.IsHopByHopHeader(tt.name); actual != tt.expected {
				t.Errorf("expected %t for %q actual %t", tt.expected, tt.name, actual)
			}
		})
	}
}
