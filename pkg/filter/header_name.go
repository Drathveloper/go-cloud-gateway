package filter

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/drathveloper/go-cloud-gateway/internal/pkg/shared"
)

// ErrHostRequestHeader is returned when a filter is configured to set or to remove the Host
// header of the request. The backend always gets the host of the route uri, so the filter
// would do nothing.
var ErrHostRequestHeader = errors.New(
	"the Host header cannot be set or removed: the backend gets the host of the route uri")

// ErrManagedHeader is returned when a filter is configured to set or to remove a header
// whose value is not up to the filters: the gateway drops it or writes its own after they
// have run, so the filter would do nothing.
var ErrManagedHeader = errors.New("header managed by the gateway")

// ErrInvalidHeaderName is returned when the name a filter is configured with is not a header
// field name. No message can carry such a header: a request with it cannot be sent to the
// backend, and a response is sent to the client without it.
var ErrInvalidHeaderName = errors.New("invalid header name")

const (
	hostHeader             = "Host"
	contentLengthHeader    = "Content-Length"
	transferEncodingHeader = "Transfer-Encoding"
	userAgentHeader        = "User-Agent"
	dateHeader             = "Date"
	contentTypeHeader      = "Content-Type"
)

// convertToHeaderName converts the given argument to the name of a header that passes the
// check, which gets the canonical form of the name.
func convertToHeaderName(arg any, check func(name string) error) (string, error) {
	name, err := shared.ConvertToString(arg)
	if err != nil {
		return "", err //nolint:wrapcheck
	}
	if !shared.IsHeaderFieldName(name) {
		return "", fmt.Errorf("%w %q", ErrInvalidHeaderName, name)
	}
	if err = check(http.CanonicalHeaderKey(name)); err != nil {
		return "", err
	}
	return name, nil
}

// checkSettableRequestHeader checks that a filter can set the header in the request.
func checkSettableRequestHeader(name string) error {
	if name == hostHeader {
		return ErrHostRequestHeader
	}
	return checkSettableHeader(name)
}

// checkRemovableRequestHeader checks that a filter can remove the header from the request.
func checkRemovableRequestHeader(name string) error {
	if name == hostHeader {
		return ErrHostRequestHeader
	}
	return checkRemovableHeader(name)
}

// checkSettableHeader checks that a filter can set the header, in a response or in a request.
func checkSettableHeader(name string) error {
	if err := checkRemovableHeader(name); err != nil {
		return err
	}
	if shared.IsHopByHopHeader(name) {
		return fmt.Errorf("%w: %s is only meant for one connection and is never forwarded", ErrManagedHeader, name)
	}
	return nil
}

// checkRemovableHeader checks that a filter can remove the header, from a response or from a
// request.
//
// The hop-by-hop headers can be removed, although the gateway already does it: the
// configuration gets what it asks for. Transfer-Encoding is the exception, because the
// gateway writes its own.
func checkRemovableHeader(name string) error {
	if name == contentLengthHeader || name == transferEncodingHeader {
		return fmt.Errorf("%w: %s is written from the length of the body", ErrManagedHeader, name)
	}
	return nil
}

// removeHeader removes the header without letting net/http write its own instead.
//
// The automatic headers are the ones net/http adds to a message that does not have them. It
// leaves them out when their name is in the map without values.
func removeHeader(headers http.Header, name string, automatic ...string) {
	name = http.CanonicalHeaderKey(name)
	if slices.Contains(automatic, name) {
		headers[name] = nil
		return
	}
	delete(headers, name)
}
