package format

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestARulebookFilesRefusalHidesAWordThatMayHoldASecret: the refusal of a
// rulebook file that cannot be read, or that writes a key twice, hides a key or
// a tag that may hold a secret. Risk: the report prints a password a file holds.
func TestARulebookFilesRefusalHidesAWordThatMayHoldASecret(t *testing.T) {
	t.Parallel()
	const login = `"https://bob:zq@example.com/x"`
	for name, c := range map[string]struct{ data, says string }{
		"a tag":                   {"format: 3\ntool: !https://bob:zq@example.com/x a\n", "line 2: tag (not shown: it may hold a login) is not supported"},
		"a key that is a list":    {"format: 3\n? [" + login + "]\n: 1\n", "a mapping key must be a string, got a list, not shown"},
		"a key that is a mapping": {"format: 3\n? {" + login + ": 1}\n: 1\n", "got a mapping, not shown"},
		"an alias of no anchor":   {"format: 3\ntool: *bob:zq@example.com/x\n", "unknown anchor"},
		"an ordinary tag":         {"format: 3\ntool: !login a\n", "line 2: tag !login is not supported"},
	} {
		_, bad, err := parse(nil, "identity.yaml", []byte(c.data), "identity", nil)
		if err != nil || len(bad) != 1 || !strings.Contains(bad[0].Msg, c.says) || strings.Contains(bad[0].Msg, "zq") {
			t.Errorf("%s: %v, %v", name, bad, err)
		}
	}
}

// TestAKeyWrittenTwiceIsHiddenWhereItMayHoldASecret: a key written twice is
// named, but for one that may hold a secret.
func TestAKeyWrittenTwiceIsHiddenWhereItMayHoldASecret(t *testing.T) {
	t.Parallel()
	for key, says := range map[string]string{
		`"https://bob:zq@example.com/x"`: "(not shown: it may hold a login) is written twice (first on line 2); keep one",
		"login":                          "login is written twice (first on line 2); keep one",
	} {
		v, err := ordered.ParseYAML([]byte("a:\n  " + key + ": 1\n  " + key + ": 2\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := repeatFindings("identity.yaml", v); len(got) != 1 || got[0].Msg != says {
			t.Errorf("%s: %v; want %q", key, got, says)
		}
	}
}
