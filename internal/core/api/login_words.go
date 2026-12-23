package coreapi

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// hideLogins is an error's text with each word model.SecretFault refuses
// hidden by itself, so the words around it are still said. The whole text is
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
		if word != "" && model.SecretFault(word) != "" {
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

// opensPassword is whether a word holds a "://" and, between it and the next
// slash, a colon: a password with an @ and a space in it goes on from there.
func opensPassword(word string) bool {
	_, rest, _ := strings.Cut(word, "://")
	host, _, _ := strings.Cut(rest, "/")
	return strings.Contains(host, ":")
}
