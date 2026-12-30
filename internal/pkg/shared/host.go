package shared

import "strings"

// CanonicalHost returns the name of a host as sent in the Host header, the same for every
// form the client can write it in: in lower case, without the port and without the dot a
// fully qualified name ends with. An IPv6 literal keeps its brackets.
func CanonicalHost(host string) string {
	return strings.ToLower(strings.TrimSuffix(hostWithoutPort(host), "."))
}
