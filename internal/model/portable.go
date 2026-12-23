package model

import (
	"strconv"
	"strings"
	"unicode"
)

// PortableSource is whether source is an address of a release that means the
// same on every machine and holds nothing secret: an https:// or ssh:// URL
// with a host, no password, no user but an ssh one, and no query, fragment,
// percent sign, :: or control character. A path on a machine is none.
func PortableSource(source string) bool {
	if SecretFault(source) != "" || strings.Contains(source, "::") || strings.IndexFunc(source, unicode.IsControl) >= 0 {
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

// SourceMend is what to write instead of a source that is not shown.
const SourceMend = "write an ssh:// source, with the login by the settings' programs.ssh, or a clone's absolute path"

// SecretFault is which part of source holds what only a secret would, ""
// when none does and source may be shown: a query, a fragment or a percent
// sign (where a token is written, or a secret is spelled out of sight), an @,
// or a colon in the host's part after two slashes, with no scheme before them
// (hostColon) or with no port number after it (portless).
// Each of the first four counts wherever it stands, before a colon, after one
// or with none, and however the slashes are written. The one @ a release's
// address has is after the user of an ssh:// URL, with no password beside it
// and no second @; an @ at the very start names no user. A path that starts at
// a slash and has no colon, and a path at a drive (drivePath), are no URL and
// may hold any of them. Its answer names the part, never the text. Whether a
// source is taken is its reader's to say.
func SecretFault(source string) string {
	const spelt = "holds a query, a fragment or a percent sign in its URL, which a release URL never does"
	scheme, rest, colon := strings.Cut(source, ":")
	rooted := !colon && strings.HasPrefix(source, "/") && strings.IndexAny(source[1:], slashes) != 0
	switch {
	case rooted || drivePath(source):
		return ""
	case strings.ContainsAny(source, "?#%"):
		return spelt
	case strings.LastIndex(scheme, "@") > 0:
		return "holds an @ with no ssh:// before it: a user at a git host is written as ssh://git@host/org/r"
	case hostColon(source):
		return "holds a colon after two slashes with no scheme before them, where a login is written"
	case !strings.Contains(rest, "@"):
		return portless(hostOf(scheme, rest))
	}
	if address, whole := strings.CutPrefix(rest, "//"); whole {
		authority, _, _ := strings.Cut(address, "/")
		user, _, has := strings.Cut(authority, "@")
		switch {
		case !has:
		case strings.Contains(user, ":"):
			return "holds a password in its URL's user part"
		case scheme == "https":
			return "names a user in an https:// URL, which only an ssh:// URL may"
		case scheme == "ssh" && strings.Count(address, "@") == 1:
			_, host, _ := strings.Cut(address, "@")
			return portless(host)
		}
	}
	return "holds an @, which a release's address has only after the user of an ssh:// URL"
}

// slashes are the two characters a system parts a path's names with.
const slashes = "/\\"

// hostColon is whether source starts at two or more slashes of either kind and
// has a colon before the next one: an address with no scheme, whose host's part
// is a login's name and password, or a host and its port. It is judged by the
// text alone. A share, as //server/share, has no colon there, and a path that
// starts at one slash has no host's part.
func hostColon(source string) bool {
	rest := strings.TrimLeft(source, slashes)
	if len(source)-len(rest) < 2 {
		return false
	}
	if end := strings.IndexAny(rest, slashes); end >= 0 {
		rest = rest[:end]
	}
	return strings.Contains(rest, ":")
}

// hostOf is rest, what stands after scheme and its colon, from its host on: what
// follows two or more slashes of either kind. It is "" with fewer, and for a file
// URL with three, whose path starts at the third; with four it names a share.
func hostOf(scheme, rest string) string {
	host := strings.TrimLeft(rest, slashes)
	if n := len(rest) - len(host); n < 2 || n == 3 && strings.EqualFold(scheme, "file") {
		return ""
	}
	return host
}

// portless is the fault of text, which starts at an address's host, when a colon
// before the next slash has no port number after it, from 0 to 65535: a login's
// name and password stand there. The colons of an IPv6 address in square brackets
// are its own; round anything else, or never closed, brackets leave every colon to
// count.
func portless(text string) string {
	const fault = "holds a colon in its host's part with no port number after it, where a login is written"
	if end := strings.IndexAny(text, slashes); end >= 0 {
		text = text[:end]
	}
	if in, bracket := strings.CutPrefix(text, "["); bracket {
		ip, after, closed := strings.Cut(in, "]")
		if closed && ipv6(ip) {
			text = after
		} else if strings.Contains(text, ":") {
			return fault
		}
	}
	if _, port, colon := strings.Cut(text, ":"); colon {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return fault
		}
	}
	return ""
}

// ipv6 is whether text is an IPv6 address with no zone: eight groups of up to four
// hex digits, or fewer round one "::", the last two of them as an IPv4 address or
// not. It holds text to what net/netip reads, which this package doesn't import.
func ipv6(text string) bool {
	left, right, short := strings.Cut(text, "::")
	groups := 0
	for i, side := range []string{left, right} {
		if side == "" {
			continue
		}
		parts := strings.Split(side, ":")
		if last := len(parts) - 1; (i == 1 || !short) && ipv4(parts[last]) {
			parts = parts[:last]
			groups += 2
		}
		for _, part := range parts {
			if _, err := strconv.ParseUint(part, 16, 16); err != nil || len(part) > 4 {
				return false
			}
		}
		groups += len(parts)
	}
	return groups == 8 && !short || short && groups < 8
}

// ipv4 is whether text is an IPv4 address: four numbers from 0 to 255, none with a
// zero before it.
func ipv4(text string) bool {
	parts := strings.Split(text, ".")
	for _, part := range parts {
		if _, err := strconv.ParseUint(part, 10, 8); err != nil || len(part) > 1 && part[0] == '0' {
			return false
		}
	}
	return len(parts) == 4
}

// drivePath is whether source is written as a path at a drive: one letter, a
// colon, one slash or backslash, and no colon after it. An @ or a percent sign
// is a character of a file's name there. Two slashes make it a URL whose
// scheme is one letter, and a second colon is in no such path.
func drivePath(source string) bool {
	if len(source) < 3 || source[1] != ':' || !strings.ContainsRune(slashes, rune(source[2])) {
		return false
	}
	letter := source[0] | 0x20 // the lower case of an ASCII letter
	rest := source[3:]
	return letter >= 'a' && letter <= 'z' && !strings.Contains(rest, ":") && strings.IndexAny(rest, slashes) != 0
}
