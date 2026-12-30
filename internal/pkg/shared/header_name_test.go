package shared_test

import (
	"testing"

	"github.com/drathveloper/go-cloud-gateway/internal/pkg/shared"
)

func TestIsHeaderFieldName(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{name: "X-Tag", expected: true},
		{name: "x_tag9", expected: true},
		{name: "!#$%&'*+-.^_`|~", expected: true},
		{name: "", expected: false},
		{name: " ", expected: false},
		{name: "X Tag", expected: false},
		{name: "X-Tag:", expected: false},
		{name: ":authority", expected: false},
		{name: "X-Tag\r\n", expected: false},
		{name: "X-Ñ", expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if actual := shared.IsHeaderFieldName(tt.name); actual != tt.expected {
				t.Errorf("expected %t for %q actual %t", tt.expected, tt.name, actual)
			}
		})
	}
}
