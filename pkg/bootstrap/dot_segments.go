package bootstrap

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// encodableSeparator matches a path separator, encoded or not.
var encodableSeparator = regexp.MustCompile(`/|%2[Ff]`)

// leadingSeparators matches all the separators a path starts with.
var leadingSeparators = regexp.MustCompile(`^(?:/|%2[Ff])*`)

// redirectDotSegments redirects a request whose path has a dot segment ("." or "..") to the
// path it stands for, before any route is tried.
//
// http.ServeMux does it for the dot segments that come as they are, but not for the ones
// with an encoded dot ("%2E") or next to an encoded separator ("%2F"): it does not decode
// the path to look for them. The routes match the decoded path, so "/public/%2E%2E/admin"
// would be taken by the route of "/public/**", without the filters of the one of
// "/admin/**", and a backend that resolves it would serve "/admin".
//
// It redirects, as http.ServeMux does, instead of choosing the route of the resolved path:
// whether the backend resolves it too is not known, and once the client has asked for the
// resolved path there is a single way to read it.
func redirectDotSegments(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !hasDotSegment(request.URL.Path) {
			next.ServeHTTP(writer, request)
			return
		}
		location := resolveDotSegments(request.URL.EscapedPath())
		if request.URL.RawQuery != "" {
			location += "?" + request.URL.RawQuery
		}
		//nolint:gosec // the location is a path of this server: see resolveDotSegments
		http.Redirect(writer, request, location, http.StatusTemporaryRedirect)
	})
}

// hasDotSegment reports whether the decoded path has a "." or ".." segment.
func hasDotSegment(path string) bool {
	if !strings.Contains(path, "/.") {
		return false
	}
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}

// resolveDotSegments removes the dot segments of an escaped path. The other segments, and
// the separators in front of them, stay as the client encoded them.
//
// The result starts with exactly one "/": with two, a client would take what follows for
// another host.
func resolveDotSegments(escapedPath string) string {
	separators := encodableSeparator.FindAllStringIndex(escapedPath, -1)
	kept := make([]string, 0, len(separators))
	for i, separator := range separators {
		end := len(escapedPath)
		if i+1 < len(separators) {
			end = separators[i+1][0]
		}
		// The path has been decoded by net/url already: its escapes are valid.
		segment, _ := url.PathUnescape(escapedPath[separator[1]:end])
		switch segment {
		case ".":
		case "..":
			kept = kept[:max(len(kept)-1, 0)]
		default:
			kept = append(kept, escapedPath[separator[0]:end])
		}
	}
	return leadingSeparators.ReplaceAllLiteralString(strings.Join(kept, ""), "/")
}
