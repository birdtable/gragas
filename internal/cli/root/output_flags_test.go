package root

import (
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

// outputFlags stands in for the output flags host/term gives a tree
// (Process.Flags), which this package may not import: the same names and
// words, bound to nothing. cmd/gragas's TestTheTreeHasTheTerminalsFlags holds
// the shipped ones.
func outputFlags(tree *cobra.Command) {
	pf := tree.PersistentFlags()
	pf.Bool("json", false, "Answer in one JSON document")
	pf.Bool("plain", false, "Print plainly: nothing moves")
	pf.Bool("no-color", false, "No colour (NO_COLOR)")
	pf.Bool("accessible", false, "Plain questions (ACCESSIBLE)")
}

// TestTheRootNamesNoOutputFlagOfItsOwn: a tree has the output flags its
// Process gives it and no others, so the terminal that draws a run is the one
// place that defines them.
// Risk: two definitions, and the kit refuses the tree or --json is read by
// one of them alone. Planted: --json defined in newRoot.
func TestTheRootNamesNoOutputFlagOfItsOwn(t *testing.T) {
	t.Parallel()
	names := []string{"json", "plain", "no-color", "accessible"}
	bare := (&session{}).newRoot(t.Context())
	for _, name := range names {
		if bare.PersistentFlags().Lookup(name) != nil {
			t.Errorf("the root defines --%s itself", name)
		}
	}
	var given []*cobra.Command
	tree := (&session{p: Process{Flags: func(c *cobra.Command) { given = append(given, c) }}}).newRoot(t.Context())
	if !slices.Equal(given, []*cobra.Command{tree}) {
		t.Errorf("the output flags were given to %d trees, want the root alone, once", len(given))
	}
}
