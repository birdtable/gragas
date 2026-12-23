package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// hideLogins is an error's text with each word model.SecretFault refuses
// hidden by itself, so the words around it are still said. A word that is a
// name at a version (nameAtVersion) is let through. The whole text is
// hidden when any other reading of it tells a login, or when a word before a
// hidden one opens a password that a space may have cut. It is for errors
// alone: a command, a row and a reason are hidden whole. It also answers
// whether it hid anything.
func hideLogins(text string) (string, bool) {
	// the whole text: a hidden word can take with it what told the login
	if tellsLogin(strings.ReplaceAll(text, loginNotShown, "x")) {
		return loginNotShown, true
	}
	var said strings.Builder
	cut, hid := false, false
	for rest := text; rest != ""; {
		word, gap := rest, ""
		rest = ""
		if i := strings.IndexAny(word, wordGaps); i >= 0 {
			word, gap, rest = word[:i], word[i:i+1], word[i+1:]
		}
		// a space may have cut a password before a word that looks like one
		if word != "" && model.SecretFault(word) != "" && (cut || !nameAtVersion(word)) {
			if cut {
				return loginNotShown, true
			}
			hid = true
			said.WriteString(loginNotShown + gap)
		} else {
			said.WriteString(word + gap)
		}
		cut = cut || opensPassword(word)
	}
	return said.String(), hid
}

// nameAtVersion is whether word, but for one opening bracket before it and the
// marks of a sentence after it, is a name at a version: a slug, or one under a
// scope of a slug, then an "@" and a version (versionSpelled). It holds no
// colon, percent sign, capital or second "@" but the scope's, and no host is
// three numbers, so a user at a host is not one.
func nameAtVersion(word string) bool {
	word = strings.TrimRight(strings.TrimPrefix(word, "("), ",.;:)")
	if scoped, has := strings.CutPrefix(word, "@"); has {
		scope, rest, slashed := strings.Cut(scoped, "/")
		if !slashed || !slug(scope) {
			return false
		}
		word = rest
	}
	name, version, at := strings.Cut(word, "@")
	return at && slug(name) && versionSpelled(version)
}

// slug is whether text is lower-case letters and digits, parted by single
// dashes.
func slug(text string) bool {
	return !slices.ContainsFunc(strings.Split(text, "-"), func(part string) bool { return !spelledIn(part, smallLetters+digits) })
}

// versionSpelled is whether text is three numbers, then at most a "-" and
// letters and digits, and after those at most a "." and a number, as in
// 1.2.3-rc.1. More dots after the dash would let a host's name through.
func versionSpelled(text string) bool {
	release, pre, dashed := strings.Cut(text, "-")
	if dashed {
		tag, number, dotted := strings.Cut(pre, ".")
		if !spelledIn(tag, smallLetters+digits) || dotted && !spelledIn(number, digits) {
			return false
		}
	}
	numbers := strings.Split(release, ".")
	return len(numbers) == 3 && !slices.ContainsFunc(numbers, func(n string) bool { return !spelledIn(n, digits) })
}

// The characters a name at a version is spelled in.
const (
	smallLetters = "abcdefghijklmnopqrstuvwxyz"
	digits       = "0123456789"
)

// spelledIn is whether text is not empty and holds chars alone.
func spelledIn(text, chars string) bool { return text != "" && strings.Trim(text, chars) == "" }

// opensPassword is whether a word holds a "://" and, between it and the next
// slash, a colon: a password with an @ and a space in it goes on from there.
func opensPassword(word string) bool {
	_, rest, _ := strings.Cut(word, "://")
	host, _, _ := strings.Cut(rest, "/")
	return strings.Contains(host, ":")
}
