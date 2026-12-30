package shared_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/drathveloper/go-cloud-gateway/internal/pkg/shared"
)

func TestOmitMissingHeader(t *testing.T) {
	tests := []struct {
		header   http.Header
		expected http.Header
		name     string
	}{
		{
			name:     "a missing header is left without values",
			header:   http.Header{"X-Tag": {"any"}},
			expected: http.Header{"X-Tag": {"any"}, "User-Agent": nil},
		},
		{
			name:     "a header with values is kept",
			header:   http.Header{"User-Agent": {"any"}},
			expected: http.Header{"User-Agent": {"any"}},
		},
		{
			name:     "a header with an empty value is kept",
			header:   http.Header{"User-Agent": {""}},
			expected: http.Header{"User-Agent": {""}},
		},
		{
			name:     "a nil map is left alone",
			header:   nil,
			expected: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shared.OmitMissingHeader(tt.header, "User-Agent")

			if !reflect.DeepEqual(tt.header, tt.expected) {
				t.Errorf("expected %#v actual %#v", tt.expected, tt.header)
			}
		})
	}
}
