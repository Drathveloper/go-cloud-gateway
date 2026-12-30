package shared

import "net/http"

// OmitMissingHeader keeps net/http from writing a header of its own in a message that does
// not have it, such as the User-Agent of a request, or the Date and the Content-Type of a
// response. It leaves such a header out when its name, which has to be the canonical one, is
// in the map without values. The map is modified in place.
func OmitMissingHeader(header http.Header, name string) {
	if _, found := header[name]; !found && header != nil {
		header[name] = nil
	}
}
