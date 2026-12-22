package model

import (
	"strings"
	"unicode"
)

// PortableSource is whether source is an address of a release that means the
// same on every machine and holds nothing secret: an https:// or ssh:// URL
// with a host, no password, no user but an ssh one, and no query, fragment,
// percent sign, :: or control character. A path on a machine is none.
func PortableSource(source string) bool {
	if strings.ContainsAny(source, "?#%") || strings.Contains(source, "::") || strings.IndexFunc(source, unicode.IsControl) >= 0 {
		return false
	}
	if rest, ok := strings.CutPrefix(source, "https://"); ok {
		authority, _, _ := strings.Cut(rest, "/")
		return authority != "" && !strings.Contains(authority, "@")
	}
	rest, ok := strings.CutPrefix(source, "ssh://")
	if !ok {
		return false
	}
	authority, _, _ := strings.Cut(rest, "/")
	user, host, named := strings.Cut(authority, "@")
	if !named {
		return authority != ""
	}
	return host != "" && !strings.Contains(user, ":")
}
