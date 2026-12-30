package shared

import (
	"net/http"
	"net/textproto"
	"slices"
	"strings"
)

// hopHeaders are the well-known hop-by-hop headers (RFC 2616 section 13.5.1).
// They are meaningful only for a single transport connection and must not be
// forwarded by a proxy: forwarding e.g. "Connection: close" tears down the
// keep-alive of the next hop on every request.
//
//nolint:gochecknoglobals
var hopHeaders = []string{
	"Connection",
	"Proxy-Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Te",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

// IsHopByHopHeader reports whether the name, in any case, is one of the well-known
// hop-by-hop headers, which RemoveHopByHopHeaders always removes.
func IsHopByHopHeader(name string) bool {
	return slices.Contains(hopHeaders, http.CanonicalHeaderKey(name))
}

// RemoveConnectionHeaders removes the headers nominated by the Connection header
// (RFC 9110 section 7.6.1), and the Connection header itself. The map is modified in place.
//
// The nominations are the ones of the peer that sent the message, so this must run before
// the gateway sets any header of its own: otherwise the peer decides which of them get
// through.
//
// The headers GetRemoteAddr reads are kept even when they are nominated. They are set by
// the proxies in front of the gateway for every recipient, and a client whose Connection
// header gets through those proxies could hide its address with it.
func RemoveConnectionHeaders(header http.Header) {
	for _, value := range header["Connection"] {
		for name := range strings.SplitSeq(value, ",") {
			switch name = http.CanonicalHeaderKey(textproto.TrimString(name)); name {
			case xForwardedForHeader, xRealIPHeader:
			default:
				delete(header, name)
			}
		}
	}
	delete(header, "Connection")
}

// RemoveHopByHopHeaders removes the hop-by-hop headers from the given header map:
// first the ones of RemoveConnectionHeaders, then the well-known set. The map is modified
// in place.
func RemoveHopByHopHeaders(header http.Header) {
	RemoveConnectionHeaders(header)
	for _, name := range hopHeaders {
		header.Del(name)
	}
}
