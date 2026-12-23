package coreapi

import (
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// saysLogin is whether word, a path or one word of a refusal, holds a login,
// with a scheme before it or with none.
func saysLogin(word string) bool { return holdsLogin(word) || bareLogin(word) || loginWord(word) }

// bareLogin is whether word holds a user, a colon, a password and an @ before a
// host, with no scheme to know an address by. The user starts after the last
// slash of either kind before the @, so a path at a Windows drive is none. What
// follows the @ is no host where it is a version, as in npm:alias@1.2.3, or an
// image's digest. The marks a sentence puts at a word's end are not read. The word
// is read once, however many marks it holds.
func bareLogin(word string) bool {
	word = strings.TrimRight(word, ",.;:!)>]}'\"`")
	user, colon := 0, -1 // where the user starts, and the first colon after it
	for i := range len(word) {
		switch word[i] {
		case '/', '\\':
			user, colon = i+1, -1
		case ':':
			if colon < 0 {
				colon = i
			}
		case '@':
			if colon > user && i > colon+1 && !versionOrDigest(word[i+1:]) {
				return true
			}
		}
	}
	return false
}

// versionOrDigest is whether text, what follows an @, starts with a version of
// three numbers or with a digest, up to a slash. An address of four numbers is
// a host.
func versionOrDigest(text string) bool {
	if strings.HasPrefix(text, digest.Prefix) {
		return true
	}
	if end := strings.IndexAny(text, `/\`); end >= 0 {
		text = text[:end]
	}
	return pluginbundle.VersionShaped(text)
}
