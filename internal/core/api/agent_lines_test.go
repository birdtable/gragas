package coreapi

import (
	"strings"
	"testing"
)

// TestALineToTypeQuotesTheLocksWords: a plugin's name and version reach a line
// only through the line maker, and with no line the words name neither.
// Risk: a pull request's lock puts a second command into a line a person types.
func TestALineToTypeQuotesTheLocksWords(t *testing.T) {
	t.Parallel()
	quoted := func(argv []string) (string, error) { return "'" + strings.Join(argv, "' '") + "'", nil }
	const name = "helper; echo made-up #"
	for what, c := range map[string]struct{ got, want string }{
		"the approve hint":          {approveHint(quoted, name, "1.0.0"), "'gragas' 'plugin' 'approve' '" + name + "@1.0.0'"},
		"the approve hint in words": {approveHint(nil, name, "1.0.0"), "gragas plugin list"},
		"an edited file": {editedLines([]string{"a.md"}, quoted, asIs, name)[1],
			"for gragas's own text of a file edited, delete it and run `'gragas' 'init' '--kind' 'project' '--agents' '" + name + "'` again"},
		"an edited file in words": {editedLines([]string{"a.md"}, nil, asIs, name)[1],
			"for gragas's own text of a file edited, delete it and opt the harness in again"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", what, c.got, c.want)
		}
	}
}
