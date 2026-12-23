package coreapi

import (
	"slices"
	"strings"
	"testing"
)

// TestAWordThatReadsAsALoginIsNotTaken: a login written with no scheme, or in
// an address inside a sentence, is refused before anything is written and is in
// no run record; a version, a digest or a mail address is taken. Planted
// failure: only an address that starts with its scheme judged. The logins are
// made up.
func TestAWordThatReadsAsALoginIsNotTaken(t *testing.T) {
	t.Parallel()
	const bs = "\x5c"
	for value, refused := range map[string]bool{
		"ann:kumquat@h.test":                           true,
		"ann:kumquat@localhost":                        true,
		"see ann:kumquat@h.test today":                 true,
		"<ann:kumquat@localhost>":                      true,
		"//ann:kumquat@h.test":                         true,
		"ann:kumquat@h.test/mod@v1.2.3":                true,
		"ann:kumquat@h.test/@scope/pkg":                true,
		"mailto:ann:kumquat@h.test":                    true,
		"cc:ops@h.test":                                true,
		"see https://ann:kumquat@h.test/x":             true,
		"mail ops@h.test":                              false,
		"mail: ops@h.test":                             false,
		"see user@host in the docs":                    false,
		"mailto:ops@h.test":                            false,
		"<mailto:ops@h.test>":                          false,
		"npm:react@18.2.0":                             false,
		"app:1.2@sha256:9f12":                          false,
		"app:1.2@sha256:ab12":                          false,
		"git@h.test:org/r":                             false,
		"https://h.test/@ann.smith/post":               false,
		"C:" + bs + "w" + bs + "@ann.smith" + bs + "x": false,
	} {
		for _, run := range [][]string{{"gragas", "waive", "x", "--reason", value}, {"gragas", "baseline", "--reason=" + value}} {
			why := AddressTyped(run)
			kept, left := KeptArgs(run, nil, nil)
			if (why != "") != refused || left != refused {
				t.Errorf("%q: refused %q, left out %v", run, why, left)
			}
			if refused && (strings.Contains(why+strings.Join(kept, " "), "kumquat") || !strings.HasPrefix(why, "--reason ")) {
				t.Errorf("%q: %q, kept %q: want the flag named and nothing of the value", run, why, kept)
			}
		}
	}
	// a plain argument is judged too, and a folder is judged as a folder
	arg := []string{"gragas", "baseline", "ann:kumquat@h.test"}
	if why := AddressTyped(arg); !strings.HasPrefix(why, "an argument ") || strings.Contains(why, "kumquat") {
		t.Errorf("an argument: %q", why)
	}
	folder := []string{"gragas", "release", "tag", "C:" + bs + "ann@h.test" + bs + "x"}
	if kept, left := KeptArgs(folder, nil, folder[3:]); left || !slices.Equal(kept, folder) {
		t.Errorf("a folder: %q, %v", kept, left)
	}
}
