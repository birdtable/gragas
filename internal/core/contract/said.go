package contract

import (
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// wordNotShown is what a finding writes for a word it does not show.
const wordNotShown = "(not shown: it may hold a login)"

// saidWord is a word of a document as a finding writes it out: the word, but
// for one model.SecretFault refuses, which is not shown. A schema check gives
// it each word as read and once more as written out, so an ordinary word with
// an @ after a quote or a slash is hidden too. That second pass stays: it is
// the one that sees a login written in two words of a list.
func saidWord(word string) string {
	if model.SecretFault(word) != "" {
		return wordNotShown
	}
	return word
}

// say is word as a finding of a read under s writes it out: the caller's say,
// or saidWord where it gives none, and on what that leaves the say of a schema
// that has one of its own.
func (s Schemas) say(word string) string {
	if s.Say != nil {
		word = s.Say(word)
	} else {
		word = saidWord(word)
	}
	if own, ok := s.Check.(interface{ Say(word string) string }); ok {
		return own.Say(word)
	}
	return word
}

// keyNotShown is what a refusal says of a field that is not the model's, where
// a key of the object is one say does not leave as it is.
const keyNotShown = "a key in it is not shown"

// holdsUnsaid reports whether say changes a key of v, at any depth. A
// generated decoder names a place, a kind, a number or a key in its refusal,
// and no string value, so where this is false the refusal may be said as a
// whole.
func holdsUnsaid(v canon.Value, say func(string) string) bool {
	switch v := v.(type) {
	case canon.Object:
		for k, x := range v {
			if say(k) != k || holdsUnsaid(x, say) {
				return true
			}
		}
	case canon.Array:
		for _, x := range v {
			if holdsUnsaid(x, say) {
				return true
			}
		}
	}
	return false
}
