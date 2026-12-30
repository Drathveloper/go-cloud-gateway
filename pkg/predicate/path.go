package predicate

import (
	"fmt"
	"net/http"

	"github.com/drathveloper/go-cloud-gateway/internal/pkg/shared"
	"github.com/drathveloper/go-cloud-gateway/pkg/gateway"
)

// PathPredicateName is the name of the path predicate.
const PathPredicateName = "Path"

// Path is a predicate that checks if the request path matches a given pattern.
type Path struct {
	patterns []shared.PathPattern
}

// NewPathPredicate creates a new path predicate.
//
// The patterns are compiled here, once, instead of on every request.
func NewPathPredicate(patterns ...string) *Path {
	compiled := make([]shared.PathPattern, 0, len(patterns))
	for _, pattern := range patterns {
		compiled = append(compiled, shared.CompilePathPattern(pattern))
	}
	return &Path{
		patterns: compiled,
	}
}

// NewPathPredicateBuilder creates a new path predicate builder.
func NewPathPredicateBuilder() gateway.PredicateBuilderFunc {
	return func(args map[string]any) (gateway.Predicate, error) {
		patterns, err := shared.ConvertToStringSlice(args["patterns"])
		if err != nil {
			return nil, fmt.Errorf("failed to convert 'patterns' attribute: %w", err)
		}
		return NewPathPredicate(patterns...), nil
	}
}

// Test checks if the request path matches the given patterns.
//
// If the request path does not match any pattern, the predicate will return false.
// If the request path matches at least one pattern, the predicate will return true.
//
// It is the decoded path that is matched: a request goes to the same route however the
// client encodes its path. That includes the separator: were "%2F" not one, "/admin%2Fusers"
// would get around the route of "/admin/**" and its filters.
func (p *Path) Test(r *http.Request) bool {
	for i := range p.patterns {
		if p.patterns[i].Match(r.URL.Path) {
			return true
		}
	}
	return false
}

// Name returns the name of the predicate.
func (p *Path) Name() string {
	return PathPredicateName
}
