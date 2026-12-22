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
// sign (where a token is written, or a secret is spelled out of sight), or an
// @. Each counts wherever it stands, before a colon, after one or with none,
// and however the slashes are written. The one @ a release's address has is
// after the user of an ssh:// URL, with no password beside it and no second
// @; an @ at the very start names no user. A path that starts at a slash and
// has no colon, and a path at a drive (drivePath), are no URL and may hold
// any of them. Its answer names the part, never the text. Whether a source is
// taken is its reader's to say.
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
	case !strings.Contains(rest, "@"):
		return ""
	}
	if url, whole := strings.CutPrefix(rest, "//"); whole {
		authority, _, _ := strings.Cut(url, "/")
		user, _, has := strings.Cut(authority, "@")
		switch {
		case !has:
		case strings.Contains(user, ":"):
			return "holds a password in its URL's user part"
		case scheme == "https":
			return "names a user in an https:// URL, which only an ssh:// URL may"
		case scheme == "ssh" && strings.Count(url, "@") == 1:
			return ""
		}
	}
	return "holds an @, which a release's address has only after the user of an ssh:// URL"
}

// slashes are the two characters a system parts a path's names with.
const slashes = "/\\"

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
