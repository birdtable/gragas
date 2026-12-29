package format

import (
	"strings"
	"testing"
)

// TestAKeyWrittenTwiceIsHiddenWhereItMayHoldASecret: a file that writes a key
// twice is not read, and its finding names the key, but for one that may hold
// a secret. Risk: the report prints a password a file holds.
func TestAKeyWrittenTwiceIsHiddenWhereItMayHoldASecret(t *testing.T) {
	t.Parallel()
	for key, says := range map[string]string{
		"https://bob:zq@example.com/x": "(not shown: it may hold a login) is written again, first at line 2",
		"login":                        "the key login is written again, first at line 2",
	} {
		doc, bad, err := parse(nil, "rulemap/a.json", []byte("{\n  \""+key+"\": 1,\n  \""+key+"\": 2\n}\n"), rulemapSchema, nil)
		if err != nil || doc != nil || len(bad) != 1 || bad[0].Line != 3 || !strings.Contains(bad[0].Msg, says) || strings.Contains(bad[0].Msg, "zq") {
			t.Errorf("%s: %v, %+v, %v; want one finding on line 3 saying %q", key, doc, bad, err, says)
		}
	}
}
