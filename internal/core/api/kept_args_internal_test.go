package coreapi

import (
	"slices"
	"testing"
)

// TestARecordKeepsNoWordWithALogin: a word or a value that holds a login goes
// in no record, whole: a password before a host of one label, one with an = in
// it, which is no flag's value, and one in an address inside a sentence. A flag
// keeps its name, and a source at ssh with a user alone is kept as typed.
//
// Risk: a password typed in an argument stays in the state folder.
func TestARecordKeepsNoWordWithALogin(t *testing.T) {
	t.Parallel()
	const (
		word   = "ann:kumquat@db"
		spaced = "see https://ann:$pw x@h.test"
		two    = spaced + " and https://bob:zz@h.test"
	)
	for name, c := range map[string]struct{ typed, want []string }{
		"a host of one label":        {[]string{word}, []string{notShown}},
		"in a sentence":              {[]string{"--reason", "Old code, see " + word + " for it."}, []string{"--reason", notShown}},
		"the value of a flag":        {[]string{"--reason=see " + word}, []string{"--reason=" + notShown}},
		"an = in the password":       {[]string{"--ann:kum=quat@db"}, []string{notShown}},
		"a port before an @":         {[]string{"https://h.test:8080/@ann.smith"}, []string{notShown}},
		"what a link's flag refuses": {[]string{"http://localhost:$PORT/x"}, []string{notShown}},
		"in an address, typed":       {[]string{spaced}, []string{notShown}},
		"in an address, a value":     {[]string{"--reason", spaced}, []string{"--reason", notShown}},
		"in an address, one word":    {[]string{"--reason=" + spaced}, []string{"--reason=" + notShown}},
		"two addresses, typed":       {[]string{two}, []string{notShown}},
		"two addresses, a value":     {[]string{"--reason", two}, []string{"--reason", notShown}},
		"two addresses, one word":    {[]string{"--reason=" + two}, []string{"--reason=" + notShown}},
		"a source":                   {[]string{"--from", "ssh://git@host.example/r"}, []string{"--from", "ssh://git@host.example/r"}},
		"a source, one word":         {[]string{"--from=ssh://git@host.example/r"}, []string{"--from=ssh://git@host.example/r"}},
		"a package at a version":     {[]string{"npm:react@18.2.0", "std@1.2.3"}, []string{"npm:react@18.2.0", "std@1.2.3"}},
	} {
		kept, left := KeptArgs(c.typed, nil, nil)
		if !slices.Equal(kept, c.want) || left == slices.Equal(c.typed, c.want) {
			t.Errorf("%s: %q is recorded %q, left out %t, want %q", name, c.typed, kept, left, c.want)
		}
	}
}
