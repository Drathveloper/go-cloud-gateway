package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRedirectDotSegments(t *testing.T) {
	tests := []struct {
		name   string
		target string
		// expectedLocation is empty when the request must reach the next handler.
		expectedLocation string
	}{
		{name: "path without dot segments should go on", target: "/admin/users"},
		{name: "names that start with a dot should go on", target: "/.well-known/..a/.../b."},
		{name: "encoded separator alone should go on", target: "/files/a%2Fb"},
		{name: "url in a segment should go on", target: "/proxy/https%3A%2F%2Fexample.org%2Fa"},
		{name: "dots of a decoded escape should go on", target: "/a/%252E%252E/b"},
		{name: "dot segment in the query should go on", target: "/a?next=/%2E%2E/b"},
		{name: "encoded parent should be resolved", target: "/public/%2E%2E/admin/users", expectedLocation: "/admin/users"},
		{name: "half encoded parent should be resolved", target: "/public/.%2e/admin", expectedLocation: "/admin"},
		{name: "parent before an encoded separator should be resolved", target: "/public/..%2Fadmin", expectedLocation: "/admin"},
		{name: "parent between encoded separators should be resolved", target: "/public%2f..%2fadmin", expectedLocation: "/admin"},
		{name: "encoded current segment should be removed", target: "/%2E/admin", expectedLocation: "/admin"},
		{name: "parent of the root should be the root", target: "/%2E%2E/%2E%2E/admin", expectedLocation: "/admin"},
		{name: "path that resolves to nothing should be the root", target: "/public/%2E%2E", expectedLocation: "/"},
		{name: "trailing separator should be kept", target: "/a/%2E/b/", expectedLocation: "/a/b/"},
		{name: "query should be kept", target: "/a/%2E%2E/b?x=1&y=%2E%2E", expectedLocation: "/b?x=1&y=%2E%2E"},
		{
			name:             "other escapes should be kept as they came",
			target:           "/x/%2E/a%2Fb/my%20file%3F",
			expectedLocation: "/x/a%2Fb/my%20file%3F",
		},
		{name: "another host should not be reached with separators", target: "/x/%2E%2E//evil.example", expectedLocation: "/evil.example"},
		{
			name:             "another host should not be reached with encoded separators",
			target:           "/x/..%2F%2Fevil.example",
			expectedLocation: "/evil.example",
		},
		{
			name:             "another host should not be reached with a backslash",
			target:           `/x/%2E%2E/\evil.example`,
			expectedLocation: "/%5Cevil.example",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reached := false
			handler := redirectDotSegments(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodPost, tt.target, nil))

			if location := recorder.Header().Get("Location"); location != tt.expectedLocation {
				t.Errorf("expected location %q actual %q", tt.expectedLocation, location)
			}
			if expected := tt.expectedLocation == ""; reached != expected {
				t.Errorf("expected next handler to be reached %t actual %t", expected, reached)
			}
			if tt.expectedLocation != "" && recorder.Code != http.StatusTemporaryRedirect {
				t.Errorf("expected status %d actual %d", http.StatusTemporaryRedirect, recorder.Code)
			}
		})
	}
}
