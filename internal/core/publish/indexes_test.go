package publish

import (
	"strings"
	"testing"
)

// A profile names the form of its navigation by one of two words, or none; any
// other is a finding at its line.
func TestAProfilesNavigationIsOneOfTwoWords(t *testing.T) {
	t.Parallel()
	for _, word := range []string{`""`, `"sidebar"`, "1"} {
		_, bad := ReadDocsProfile("p.json", "p", []byte("{\n\"nav\": "+word+"\n}"), func(string) bool { return true })
		found := false
		for _, f := range bad {
			found = found || f.Line == 2 && strings.HasPrefix(f.Msg, "nav is ")
		}
		if !found {
			t.Errorf("nav %s: findings %v", word, bad)
		}
	}
}
