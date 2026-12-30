package shared_test

import (
	"testing"

	"github.com/drathveloper/go-cloud-gateway/internal/pkg/shared"
)

func TestCanonicalHost(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		expected string
	}{
		{name: "canonical host should stay the same", host: "example.org", expected: "example.org"},
		{name: "host should be in lower case", host: "Example.ORG", expected: "example.org"},
		{name: "port should be removed", host: "example.org:8080", expected: "example.org"},
		{name: "final dot should be removed", host: "example.org.", expected: "example.org"},
		{name: "final dot before the port should be removed", host: "example.org.:8080", expected: "example.org"},
		{name: "IPv4 address should lose its port", host: "127.0.0.1:8080", expected: "127.0.0.1"},
		{name: "IPv6 literal should keep its brackets", host: "[2001:DB8::1]", expected: "[2001:db8::1]"},
		{name: "IPv6 literal should lose its port", host: "[2001:db8::1]:8080", expected: "[2001:db8::1]"},
		{name: "empty host should stay empty", host: "", expected: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if actual := shared.CanonicalHost(tt.host); actual != tt.expected {
				t.Errorf("expected %q actual %q", tt.expected, actual)
			}
		})
	}
}
