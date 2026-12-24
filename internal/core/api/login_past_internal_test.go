package coreapi

import "testing"

// TestALoginPastItsHostIsReadInItsOwnWord: an @ that a host follows ends a
// login begun by an address of the same word, and of no other word.
//
// Risk: a password is shown, or a word after an address hides it for nothing.
func TestALoginPastItsHostIsReadInItsOwnWord(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"https://u:12/x@host.example":                         true,
		"https://u:12/x@pkg/y@host.example/z@pkg":             true,
		"https://a:1/p,https://b:2/q@host.example":            true,
		"https://a:1/x@pkg https://b:2/q@host.example":        true,
		"https://h.example:80/a b@host.example":               false,
		"https://h.example:80/a@pkg https://v:1/x@scope":      false,
		"https://a:1/p x@host.example,https://b:2/q":          false,
		"https://h.example:80/a https://v:1/x y@host.example": false,
	} {
		if got := holdsLogin(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
