package coreapi

import (
	"slices"
	"strings"
)

// addressLogin is what an address holds that has a login in it.
const addressLogin = "holds a user or a password before its host"

// BareLogin says whether a word of text reads as a login written with no
// scheme. holdsLogin reads what stands after a scheme, so the two are asked
// where a value is written or recorded.
func BareLogin(text string) bool { return slices.ContainsFunc(strings.Fields(text), loginWord) }

// loginWord says whether word holds an @ with a colon before it and a host
// after it. A colon before a slash is a scheme's or a drive's, not a login's,
// a mail link's scheme is no user, and a digest after an @ is no host.
func loginWord(word string) bool {
	const scheme = "mailto:"
	if rest := strings.TrimLeft(word, "<(\"'`"); len(rest) >= len(scheme) && strings.EqualFold(rest[:len(scheme)], scheme) {
		word = rest[len(scheme):]
	}
	word = strings.TrimRight(word, ".,;!>}")
	colon := false
	for i := range len(word) {
		switch word[i] {
		case ':':
			colon = colon || i+1 == len(word) || !strings.ContainsRune(`/\`, rune(word[i+1]))
		case '@':
			if after := word[i+1:]; colon && namesHost(after) && !isDigest(after) {
				return true
			}
		}
	}
	return false
}

// isDigest says whether text is sha256: and hex alone.
func isDigest(text string) bool {
	hex, found := strings.CutPrefix(text, "sha256:")
	return found && strings.Trim(strings.TrimRight(hex, ")]\"'`"), "0123456789abcdefABCDEF") == ""
}

// addressHeld is what the value of flag, "" for a plain argument, holds as an
// address that no answer shows, "" when it holds nothing of the kind.
func addressHeld(flag, value string) string {
	if why := addressFault(flag, value); why != "" {
		return "an address that " + why + ", so it is not shown"
	}
	return ""
}

// loginHeld is what the value of flag, "" for a plain argument, holds that no
// command takes, "" when it holds nothing of the kind.
func loginHeld(flag, value string) string {
	if loginTyped(value) || addressFault(flag, value) == addressLogin {
		return "an address that " + addressLogin + ", so it is not shown: write the address without a user or a password"
	}
	if held := addressHeld(flag, value); held != "" {
		return held
	}
	name := strings.TrimPrefix(flag, "--")
	if BareLogin(value) || BareLogin(flag) || (name == "path" || slices.Contains(linkFlags(), name)) && holdsLogin(value) {
		return "what reads as a login, so it is not shown; take the login out, or put a space after the colon, and run it again"
	}
	return ""
}

// loginTyped says whether an address with a login stands anywhere in value, a
// word a person typed, past the address value begins with: that one is judged by
// the rule for its flag (addressFault). It is narrower than holdsLogin, which
// judges words that are shown: value is refused for it, and ordinary words hold
// a colon or an @ of their own.
//
// After http or https a user alone is a login, as a token is written so. After
// any other scheme, or two slashes at the start of a word, it is a user and a
// password: the user of ssh://git@host is no secret.
func loginTyped(value string) bool {
	if at := urlAt(value); at >= 0 {
		value = pastSlashes(value[at:])
	}
	for at := 0; at < len(value); at++ {
		web, rest := addressAt(value, at)
		if rest == "" {
			continue
		}
		host := rest
		if end := strings.IndexAny(host, "/\\?# \t\r\n\v\f"); end >= 0 {
			host = host[:end]
		}
		user := strings.LastIndex(host, "@")
		if user >= 0 && (web || strings.Contains(host[:user], ":")) {
			return true
		}
	}
	return false
}

// addressAt is what follows the slashes of the address whose colon, or whose
// first slash where it has no scheme, stands at at in text, "" for none, and
// whether its scheme is one of the web's.
func addressAt(text string, at int) (web bool, rest string) {
	const slashes = `/\`
	after := text[at+1:]
	if after == "" || strings.IndexByte(slashes, after[0]) < 0 {
		return false, ""
	}
	switch {
	case text[at] == ':':
		scheme := strings.ToLower(text[max(0, at-len("https")):at])
		return strings.HasSuffix(scheme, "http") || scheme == "https", strings.TrimLeft(after, slashes)
	case strings.IndexByte(slashes, text[at]) >= 0 && (at == 0 || strings.IndexByte(" \t\"'`(<=,", text[at-1]) >= 0):
		return false, strings.TrimLeft(after, slashes)
	}
	return false, ""
}

// pastSlashes is address past its scheme and the slashes after it.
func pastSlashes(address string) string {
	const slashes = `/\`
	if first := strings.IndexAny(address, slashes); first >= 0 {
		address = address[first:]
	}
	return strings.TrimLeft(address, slashes)
}
