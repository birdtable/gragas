package root

import (
	"github.com/birdtable/go-console/shell"
	"github.com/spf13/cobra"
)

// applies is the line that applies the command c with args: its words as
// ruleArgv gives them, then --apply, quoted for d. The change forms build the
// same line through planLinesAt; the tests that hold its quoting call it here.
func applies(d shell.Dialect, c *cobra.Command, args []string) (string, error) {
	argv, end := ruleArgv(c, args)
	return pasteLine(d, withApply(argv, end))
}
