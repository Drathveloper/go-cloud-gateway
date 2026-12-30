package predicate_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/drathveloper/go-cloud-gateway/pkg/predicate"
)

func TestNewPathPredicateBuilder(t *testing.T) {
	tests := []struct {
		expectedErr error
		args        map[string]any
		name        string
	}{
		{
			name: "build should succeed when args are present and are valid",
			args: map[string]any{
				"patterns": []any{"/*", "/**"},
			},
			expectedErr: nil,
		},
		{
			name:        "build should fail when patterns argument is not valid",
			args:        map[string]any{},
			expectedErr: errors.New("failed to convert 'patterns' attribute: value is required"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual, err := predicate.NewPathPredicateBuilder().Build(tt.args)

			if fmt.Sprintf("%s", err) != fmt.Sprintf("%s", tt.expectedErr) {
				t.Errorf("expected err %s actual %s", tt.expectedErr, err)
			}
			if err == nil && actual == nil {
				t.Errorf("expected %v to be present", actual)
			}
		})
	}
}

func TestPath_Test(t *testing.T) {
	tests := []struct {
		Name          string
		ReqPath       string
		PredicatePath []string
		Expected      bool
	}{
		{
			Name:          "Path should match",
			ReqPath:       "/server/one",
			PredicatePath: []string{"/server/**"},
			Expected:      true,
		},
		{
			Name:          "Path should match one of predicate paths",
			ReqPath:       "/server/one/x/t",
			PredicatePath: []string{"/server/two/**", "/server/one/**"},
			Expected:      true,
		},
		{
			Name:          "Path should not match",
			ReqPath:       "/servor",
			PredicatePath: []string{"/server/**"},
			Expected:      false,
		},
		{
			Name:          "Path should match when ** has to skip an earlier occurrence of the next segment",
			ReqPath:       "/api/v1/users/extra/users/7",
			PredicatePath: []string{"/api/**/users/*"},
			Expected:      true,
		},
		{
			Name:          "Path should not match when there are no patterns",
			ReqPath:       "/server/one",
			PredicatePath: []string{},
			Expected:      false,
		},
		{
			Name:          "Path should match a literal pattern when a character of it comes encoded",
			ReqPath:       "/files/my%20file",
			PredicatePath: []string{"/files/my file"},
			Expected:      true,
		},
		{
			Name:          "Path should match a literal pattern when an unreserved character comes encoded",
			ReqPath:       "/files/%6Dy%20file",
			PredicatePath: []string{"/files/my file"},
			Expected:      true,
		},
		{
			Name:          "Path should match a recursive pattern when the separator is encoded",
			ReqPath:       "/admin%2Fusers",
			PredicatePath: []string{"/admin/**"},
			Expected:      true,
		},
		{
			Name:          "Path should match a recursive pattern when the separator is encoded in lower case",
			ReqPath:       "/admin%2fusers",
			PredicatePath: []string{"/admin/**"},
			Expected:      true,
		},
		{
			Name:          "Path should match a recursive pattern when the leading separator is repeated encoded",
			ReqPath:       "/%2Fadmin/users",
			PredicatePath: []string{"/admin/**"},
			Expected:      true,
		},
		{
			Name:          "Path should match a literal pattern when the separator is encoded",
			ReqPath:       "/admin%2Fusers",
			PredicatePath: []string{"/admin/users"},
			Expected:      true,
		},
		{
			Name:          "Path should not match a pattern with one segment less when the separator is encoded",
			ReqPath:       "/admin%2Fusers",
			PredicatePath: []string{"/*", "/admin*"},
			Expected:      false,
		},
		{
			Name:          "Path should match a literal pattern when the separator is repeated encoded",
			ReqPath:       "/admin%2F%2Fusers",
			PredicatePath: []string{"/admin/users"},
			Expected:      true,
		},
		{
			Name:          "Path should match a literal pattern when the separator is repeated",
			ReqPath:       "/admin///users//",
			PredicatePath: []string{"/admin/users"},
			Expected:      true,
		},
		{
			Name:          "Path should match when the separator of the pattern is repeated",
			ReqPath:       "/admin/users",
			PredicatePath: []string{"//admin//users/"},
			Expected:      true,
		},
		{
			Name:          "Path should match the root when the separator is repeated",
			ReqPath:       "/%2F",
			PredicatePath: []string{"/"},
			Expected:      true,
		},
		{
			Name:          "Path should match a url in a segment with a recursive pattern",
			ReqPath:       "/proxy/https%3A%2F%2Fexample.org%2Fa",
			PredicatePath: []string{"/proxy/**"},
			Expected:      true,
		},
		{
			Name:          "Path should not take an encoded percent sign followed by 2F as a separator",
			ReqPath:       "/admin%252Fusers",
			PredicatePath: []string{"/admin/**"},
			Expected:      false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			pred := predicate.NewPathPredicate(tt.PredicatePath...)
			req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, tt.ReqPath, nil)
			actual := pred.Test(req)
			if tt.Expected != actual {
				t.Errorf("expected %t actual %t", tt.Expected, actual)
			}
		})
	}
}

func TestPathPredicate_Name(t *testing.T) {
	p := predicate.NewPathPredicate("/**")

	if p.Name() != predicate.PathPredicateName {
		t.Errorf("expected %s actual %s", predicate.PathPredicateName, p.Name())
	}
}
