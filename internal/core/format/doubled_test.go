package format

import (
	"strings"
	"testing"
)

// twoBranches is decisions.yaml after two branches each wrote decide-go-errors-4
// with rule new, kept both by a merge: the first at line 3, the later at 8.
const twoBranches = `format: 3
decisions:
  - slug: decide-go-errors-4
    title: Errors are wrapped
    text: Wrapping keeps the cause.
    who: gragas rule new
    date: "2026-11-29"
  - slug: decide-go-errors-4
    title: Errors are named
    text: A name says the kind.
    who: gragas rule new
    date: "2026-11-29"
`

// TestASlugWrittenTwiceIsAFinding: the load names the later entry and the first's line, with renumber as the fix for a
// slug rule new made. Risk: the doubled slug loads as one decision with no
// finding.
func TestASlugWrittenTwiceIsAFinding(t *testing.T) {
	t.Parallel()
	files := fullBook(t)
	files[DecisionsFile] = strings.Replace(fileOf(t, DecisionsFile), "decisions:\n", strings.TrimPrefix(twoBranches, "format: 3\n"), 1)
	w, root := world(t, files)
	l, err := load(t, w, root)
	if err != nil {
		t.Fatal(err)
	}
	got := texts(l)
	for _, want := range []string{"decisions.yaml:8: the decision decide-go-errors-4 is written twice (first on line 3)", "an id no other rule has"} {
		if !strings.Contains(got, want) {
			t.Errorf("findings do not say %q:\n%s", want, got)
		}
	}
	if s, ok := l.Doubled["decision:decide-go-errors-4"]; !ok || s.Line != 8 {
		t.Fatalf("Doubled = %v, want the later entry at line 8", l.Doubled)
	}
}

// TestAHandChosenSlugWrittenTwiceIsLeftToThePerson: a slug rule new did not
// make is the person's to settle; the fix does not send them to renumber.
func TestAHandChosenSlugWrittenTwiceIsLeftToThePerson(t *testing.T) {
	t.Parallel()
	files := fullBook(t)
	files[DecisionsFile] = strings.Replace(fileOf(t, DecisionsFile), "decisions:\n", strings.ReplaceAll(strings.TrimPrefix(twoBranches, "format: 3\n"), "decide-go-errors-4", "errors-policy"), 1)
	w, root := world(t, files)
	l, err := load(t, w, root)
	if err != nil {
		t.Fatal(err)
	}
	got := texts(l)
	if !strings.Contains(got, "the decision errors-policy is written twice") || strings.Contains(got, "renumber") {
		t.Errorf("findings:\n%s", got)
	}
}

// fileOf is the text of one file of the full book.
func fileOf(t *testing.T, name string) string {
	t.Helper()
	return fullBook(t)[name]
}
