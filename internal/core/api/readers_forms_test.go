package coreapi_test

import (
	"fmt"
	"strings"
	"testing"
)

// TestARowsDirectivesAreHeldToTheirShape: counted.directives is one to 16
// forms of kind, words, after, files and their narrowings, and a count-only
// row holds them alone; anything else refuses the file whole.
// Risk: a misspelt form is read as one that matches nothing, or everything.
//
// boundary: maxForms
// boundary: maxFiles
func TestARowsDirectivesAreHeldToTheirShape(t *testing.T) {
	t.Parallel()
	form := func(kind, words, after, files string) string {
		return fmt.Sprintf("{kind: %s, words: %s, after: %s, files: %s}", kind, words, after, files)
	}
	good := form("k", "[w]", "[any]", "[a]")
	list := func(n int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(good+", ", n), ", ") + "]"
	}
	names := func(n int) string {
		return "[" + strings.TrimSuffix(strings.Repeat("a, ", n), ", ") + "]"
	}
	row := func(forms string) string {
		return "readers:\n  - tool: a\n    kind: count-only\n    counted:\n      directives: " + forms + "\n"
	}
	for name, doc := range map[string]string{
		"one form":            row("[" + good + "]"),
		"boundary: maxForms":  row(list(16)),
		"boundary: maxFiles":  row("[" + form("k", "[w]", "[any]", names(32)) + "]"),
		"boundary: maxValues": row("[" + form("k", names(16), "[any]", "[a]") + "]"),
	} {
		if r := readersFrom(t, doc); r.Refused != "" {
			t.Errorf("%s is refused: %s", name, r.Refused)
		}
	}
	for name, doc := range map[string]string{
		"no forms":            row("[]"),
		"17 forms":            row(list(17)),
		"33 files":            row("[" + form("k", "[w]", "[any]", names(33)) + "]"),
		"17 words":            row("[" + form("k", names(17), "[any]", "[a]") + "]"),
		"a blank word":        row("[" + form("k", "[\" \"]", "[any]", "[a]") + "]"),
		"no words":            row("[" + form("k", "[]", "[any]", "[a]") + "]"),
		"an unknown after":    row("[" + form("k", "[w]", "[\";\"]", "[a]") + "]"),
		"a bad pattern":       row("[" + form("k", "[w]", "[any]", "[\"[\"]") + "]"),
		"no kind":             row("[{words: [w], after: [any], files: [a]}]"),
		"another key":         row("[{kind: k, words: [w], after: [any], files: [a], why: y}]"),
		"any_case as a word":  row("[{kind: k, words: [w], after: [any], files: [a], any_case: maybe}]"),
		"an unknown between":  row("[{kind: k, words: [w], after: [any], files: [a], between: dots}]"),
		"whole_word a word":   row("[{kind: k, words: [w], after: [any], files: [a], whole_word: maybe}]"),
		"closed as a word":    row("[{kind: k, words: [w], after: [any], files: [a], closed: maybe}]"),
		"leading as a word":   row("[{kind: k, words: [w], after: [any], files: [a], leading: maybe}]"),
		"a count-only file":   "readers:\n  - tool: a\n    kind: count-only\n    files: [a]\n    counted:\n      directives: [" + good + "]\n",
		"count-only, nothing": "readers:\n  - tool: a\n    kind: count-only\n",
	} {
		if r := readersFrom(t, doc); r.Refused == "" {
			t.Errorf("%s is read: %+v", name, r.Rows)
		}
	}
}
