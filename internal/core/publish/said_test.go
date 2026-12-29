package publish

import (
	"strings"
	"testing"
)

// TestAProfilesRefusalHidesAWordThatMayHoldASecret: the refusal of a profile
// that cannot be read hides a key or a tag that may hold a secret, and says an
// ordinary one. Risk: the report prints a password a profile holds.
func TestAProfilesRefusalHidesAWordThatMayHoldASecret(t *testing.T) {
	t.Parallel()
	const login = `"https://bob:zq@example.com/x"`
	for name, c := range map[string]struct{ data, says string }{
		"a key written twice":       {"{" + login + ": 1,\n" + login + ": 2}", "the key (not shown: it may hold a login) is written again, first at line 1"},
		"a YAML tag":                {"nav: !https://bob:zq@example.com/x a\n", "not JSON"},
		"a YAML alias":              {"{\"nav\": *bob:zq@example.com/x}", "not JSON"},
		"bad JSON below a long key": {`{"https://name:zqzqzqzqzqzqzqzqzqzqzqzqzqzqzqzqzqzqzqzq@host/` + strings.Repeat("long/", 30) + `": x}`, "not JSON"},
		"an ordinary key twice":     {"{\"login\": 1,\n\"login\": 2}", "the key login is written again, first at line 1"},
	} {
		_, bad := ReadDocsProfile("p.yaml", "p", []byte(c.data), func(string) bool { return true })
		if len(bad) != 1 || !strings.Contains(bad[0].Msg, c.says) || strings.Contains(bad[0].Msg, "zq") {
			t.Errorf("%s: %v", name, bad)
		}
	}
}
