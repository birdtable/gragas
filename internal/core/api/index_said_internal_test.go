package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
)

// TestAnIndexsWholeValueSaysNoLogin: an index's field that holds a list or a
// mapping is not written where its words together tell a login, and an
// ordinary one is still written. The index's reader has no caller yet, so its
// refusal is masked here as a finding's words are.
func TestAnIndexsWholeValueSaysNoLogin(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ value, says string }{
		"a pair in a list":    {`["-u", "bob:zq1x"]`, "must be a string"},
		"a pair in a mapping": {"{password: zq1x}", "must be a string"},
		"an ordinary list":    {"[alpha, beta]", "['alpha', 'beta']"},
		"an ordinary mapping": {"{alpha: beta}", "{'alpha': 'beta'}"},
	} {
		_, err := project.ParseRulebookIndex("index.yaml", []byte("format: 1\nrulebooks:\n  - name: "+c.value+"\n"))
		fe, ok := errors.AsType[*project.FileError](err)
		if !ok {
			t.Fatalf("%s: %v", name, err)
		}
		fe.Mask(memberSay(nil))
		if !strings.Contains(fe.Msg, c.says) || strings.Contains(fe.Msg, "zq1x") {
			t.Errorf("%s: %q", name, fe.Msg)
		}
	}
}

// TestAnIndexThatIsNotYAMLIsMaskedByAListOfWholeWords: a line of the names list
// that holds from a word's start to its end finds the word in the YAML parser's
// own text, and with no word of the list in it that text is said. Risk: such a
// line finds a name only where it stands alone.
func TestAnIndexThatIsNotYAMLIsMaskedByAListOfWholeWords(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("^zorbquux$\n"))
	if err != nil {
		t.Fatal(err)
	}
	for data, says := range map[string]string{
		"a: *zorbquux\n": "what is wrong is not shown, since a word of it may be private",
		"a: *quuxzorb\n": "unknown anchor 'quuxzorb' referenced",
	} {
		_, err := project.ParseRulebookIndex("index.yaml", []byte(data))
		fe, ok := errors.AsType[*project.FileError](err)
		if !ok {
			t.Fatalf("%q: %v", data, err)
		}
		fe.Mask(names.Mask)
		if !strings.Contains(fe.Msg, says) || strings.Contains(fe.Msg, "zorbquux") {
			t.Errorf("%q: %q; want %q", data, fe.Msg, says)
		}
	}
}
