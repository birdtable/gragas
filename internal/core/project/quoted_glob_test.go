package project

import "testing"

// A glob in double quotes in a run line is the same word in single quotes, and
// another one with no quote, which the shell expands.
func TestRunsAQuotedGlob(t *testing.T) {
	t.Parallel()
	const command = `node_modules/.bin/stylelint "**/*.css"`
	for text, want := range map[string]bool{
		command + "\n": true,
		"node_modules/.bin/stylelint '**/*.css'\n":               true,
		"node_modules/.bin/stylelint **/*.css\n":                 false,
		"node_modules/.bin/stylelint \"*.css\"\n":                false,
		"echo \"" + "node_modules/.bin/stylelint '**/*.css'\"\n": false,
	} {
		if got, why := runs(heldText{text: text, ends: true}, command); got != want {
			t.Errorf("%q: %v (%s), want %v", text, got, why, want)
		}
	}
}
