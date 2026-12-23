package main

import (
	"strings"
	"testing"
)

// TestHelpDoesNotRepeatAnAddressWithALogin: help says back a word that is no
// command and no topic, and an address with a login in it is left out, with a
// scheme and without, with a names list and with none.
//
// Risk: a password on a screen or in a log.
func TestHelpDoesNotRepeatAnAddressWithALogin(t *testing.T) {
	t.Parallel()
	const (
		address = "https://bob:zq1x@host.example/r"
		bare    = "bob:zq1x@host.example"
	)
	for _, line := range []string{"", "zorbquux"} {
		for what, words := range map[string][]string{
			"alone":                   {address},
			"after a word":            {"zz", address},
			"in a quoted word":        {"see " + address},
			"with no scheme":          {bare},
			"no scheme, after a word": {"zz", bare},
		} {
			code, out, diag := helpSaid(t, line, words...)
			if said := out + diag; code != 0 || !strings.Contains(said, "Unknown help topic") ||
				!strings.Contains(said, "so it is not shown") || strings.Contains(said, "zq1x") {
				t.Errorf("list %q, %s: exit %d, want the address left out:\n%s", line, what, code, said)
			}
		}
		if code, out, diag := helpSaid(t, line, "explain", address); code != 0 || strings.Contains(out+diag, "zq1x") {
			t.Errorf("list %q, after a command: exit %d:\n%s%s", line, code, out, diag)
		}
		if _, out, diag := helpSaid(t, line, "zz", "https://host.example/r", "npm:alias@1.2.3"); !strings.Contains(out+diag, "[`zz` `https://host.example/r` `npm:alias@1.2.3`]") {
			t.Errorf("list %q: words with no login are not said as typed:\n%s%s", line, out, diag)
		}
	}
}

// TestHelpSaysNoListedNameBesideALogin: after "--" a word that begins like a
// flag is one of help's words, and neither it nor the login is said.
//
// Risk: a private name or a password on a screen or in a log.
func TestHelpSaysNoListedNameBesideALogin(t *testing.T) {
	t.Parallel()
	const address = "https://bob:zq1x@host.example/r"
	for _, line := range []string{"zorbquux", "("} {
		for _, words := range [][]string{
			{"--", "zz", "--zorbquux", address},
			{"--", "zz", "--zorbquux=" + address},
			{"zz", "--", "--zorbquux", address},
			{"zz", "--", "--zorbquux=" + address},
			{"--", "--zorbquux", address},
			{"--", "--zorbquux=" + address},
		} {
			_, out, diag := helpSaid(t, line, words...)
			if said := out + diag; strings.Contains(said, "zorbquux") || strings.Contains(said, "zq1x") {
				t.Errorf("list %q, %d words: the name or the login is said:\n%.600s", line, len(words), said)
			}
		}
	}
}
