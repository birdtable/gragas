package coreapi_test

import (
	"regexp"
	"testing"
)

// onePin is a pin of one rulebook on one line: entry holds the members of its
// rulebook's entry, and tags the tags the project declares, both as JSON.
func onePin(entry, tags string) string {
	return `{"format":1,"rulebooks":[{` + entry + `}],"tags":[` + tags + `]}` + "\n"
}

// versionInPin is the member version of a pin's one rulebook.
var versionInPin = regexp.MustCompile(`"version":\s*"[^"]*"`)

// pinMovedTo is pin, of one rulebook, at version. A pin whose version is not
// found once fails t, so no test goes on with the pin it meant to move.
func pinMovedTo(t *testing.T, pin, version string) string {
	t.Helper()
	if n := len(versionInPin.FindAllString(pin, -1)); n != 1 {
		t.Fatalf("the pin has %d versions to move, want one:\n%s", n, pin)
	}
	return versionInPin.ReplaceAllLiteralString(pin, `"version": "`+version+`"`)
}
