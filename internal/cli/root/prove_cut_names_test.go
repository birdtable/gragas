package root

import (
	"slices"
	"strings"
	"testing"
)

// TestAGridHidesAListedNameInACellOfNoBinding: a cell whose binding the
// rulebook does not have is named by a part of the binding's text, and a listed
// name in that text is hidden, on the screen and in the document. With another
// word listed the row is the binding's rule and the first twelve characters of
// its digest.
//
// Risk: a part of a private name in a build's log.
func TestAGridHidesAListedNameInACellOfNoBinding(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		binding, list string
		hidden        string
		rule, entry   string
	}{
		"after the #":    {"go.errors.9#zorbquux-standin", "zorbquux-standin\n", "zorb", "go.errors.9", "#<name>"},
		"with a # in it": {"go.zorb#quux.1", "zorb#quux\n", "zorb", "go.<name>.1", "#"},
		"another word":   {"go.errors.9#0123456789abcdef", "elsewhere\n", "", "go.errors.9", "#0123456789ab"},
	} {
		grid := strings.Replace(oneCellGrid, cellBinding, c.binding, 1)
		if grid == oneCellGrid {
			t.Fatalf("the grid does not hold %s", cellBinding)
		}
		for _, args := range [][]string{{"prove", "--show"}, {"prove", "--show", "--json"}, {"prove", "--json"}} {
			t.Run(strings.Join(append(slices.Clone(args), name), " "), func(t *testing.T) {
				t.Parallel()
				_, said := saidIn(t, provingOver(t, map[string]string{"proof/grid.json": grid}, args...), c.list)
				want := c.rule + " " + c.entry + " 2.1.0"
				if slices.Contains(args, "--json") {
					want, said = `"rule":"`+c.rule+`","entry":"`+c.entry+`"`, strings.Join(strings.Fields(said), "")
				}
				if c.hidden != "" && strings.Contains(said, c.hidden) || !strings.Contains(said, want) {
					t.Errorf("want %s and nothing of the name:\n%s", want, said)
				}
			})
		}
	}
}
