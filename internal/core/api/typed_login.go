package coreapi

import (
	"slices"
	"strings"
)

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
	if held := addressHeld(flag, value); held != "" {
		return held
	}
	name := strings.TrimPrefix(flag, "--")
	if BareLogin(value) || BareLogin(flag) || (name == "path" || slices.Contains(linkFlags(), name)) && holdsLogin(value) {
		return "what reads as a login, so it is not shown; take the login out, or put a space after the colon, and run it again"
	}
	return ""
}
