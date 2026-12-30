package shared

import "strings"

// IsHeaderFieldName reports whether the name is a token (RFC 9110 section 5.6.2), which
// is what a header field name is. net/http does not let anything else through: the server
// answers 400 Bad Request to a request with such a header, the transport refuses to send
// it, and it is left out of a response. That includes the pseudo-headers of HTTP/2
// (":authority", ":path" and the rest), which are not headers.
func IsHeaderFieldName(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		if !isTokenChar(name[i]) {
			return false
		}
	}
	return true
}

func isTokenChar(char byte) bool {
	switch {
	case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9':
		return true
	default:
		return strings.IndexByte("!#$%&'*+-.^_`|~", char) != -1
	}
}
