package journeys

import (
	"cmp"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/go-files/appdirs"
)

// stateRowWords is how the help's Environment row for the state folder goes
// on after the variable, at every width: the mask finds the row by the
// variable at the help's column and these words, so a row reworded later is
// still found. TestTheStateRowMaskFindsTheHelpsRow holds it on every system.
const stateRowWords = "where "

// stateRowMasked is s with the help's Environment row for the state folder
// printed as the goldens hold it: the help names the variable the system the
// binary is built for reads (go-files' appdirs, as gragas reads it), and the goldens hold the one
// testdata/help-state-var.txt names, at the help's column. Where the two are
// the same word, s is returned as it is.
func stateRowMasked(tb testing.TB, s string) string {
	tb.Helper()
	base := goldenStateVar(tb)
	own := "the home"
	if src, err := appdirs.Sources(appdirs.XDG); err == nil {
		own = cmp.Or(src.State, appdirs.HomeVar)
	}
	if base == "" || own == base {
		return s
	}
	return strings.ReplaceAll(s, helpColumn(own)+stateRowWords, helpColumn(base)+stateRowWords)
}

// goldenStateVar is the state variable the goldens hold, the first line of
// testdata/help-state-var.txt that is not a comment.
func goldenStateVar(tb testing.TB) string {
	tb.Helper()
	b, err := os.ReadFile("testdata/help-state-var.txt")
	if err != nil {
		tb.Fatalf("the mask of the help's state-variable row has no testdata: %v", err) // never off unseen
	}
	var base string
	for line := range strings.SplitSeq(string(b), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return ""
}

// TestTheStateRowMaskFindsTheHelpsRow: the help, as run hands it back
// masked, holds the goldens' state row, on every system. Where the system's
// variable is the goldens' own the mask does nothing and this holds the help;
// where it is not, it holds that the mask found the row. Risk: the help's row
// reworded so the mask no longer finds it, which only a system with another
// variable, as Windows, would show, in every golden that holds the help.
func TestTheStateRowMaskFindsTheHelpsRow(t *testing.T) {
	t.Parallel()
	base := goldenStateVar(t)
	if base == "" {
		t.Fatal("testdata/help-state-var.txt names no variable")
	}
	r := run(t, fixture(t), map[string]string{"COLUMNS": "80"}, "--help")
	if want := "\n    " + helpColumn(base) + stateRowWords; !strings.Contains("\n"+r.stdout, want) {
		t.Errorf("the masked help holds no row %q: the mask's words are not the help's\n%s", strings.TrimPrefix(want, "\n"), r.stdout)
	}
}

// helpColumn is a variable name padded to the help's column of words.
func helpColumn(v string) string {
	const col = 19
	return v + strings.Repeat(" ", max(1, col-len(v)))
}
