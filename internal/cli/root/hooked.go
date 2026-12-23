package root

// A query run by a hook: whatever happens it ends 0, since a harness reads
// another code as a refusal of the edit, and git as one of the commit.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// inHook says args run query with --hook, read from the words alone, so a line
// that does not parse is told all the same.
func inHook(tree *cobra.Command, args []string) bool {
	c, _, err := tree.Find(args)
	if err != nil || c == nil || c.Name() != "query" {
		return false
	}
	hooked := false
	for _, a := range beforeDashes(args) {
		if a == "--hook" {
			hooked = true
		} else if value, ok := strings.CutPrefix(a, "--hook="); ok {
			// read as the flag reads it, the last one holding; a value it cannot
			// read is a wrong line of a hook all the same
			on, err := strconv.ParseBool(value)
			hooked = on || err != nil
		}
	}
	return hooked
}

// readsEvent says args name a key of a hook's event or of its answer: standard
// output then holds the answer or nothing, and so no banner.
func readsEvent(args []string) bool {
	return slices.ContainsFunc(beforeDashes(args), func(a string) bool {
		return strings.HasPrefix(a, "--file-at") || strings.HasPrefix(a, "--answer-at")
	})
}
