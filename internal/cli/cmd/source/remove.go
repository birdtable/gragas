package source

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// removeCmd is gragas source remove.
func removeCmd(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "remove <slug>",
		Short: "Take out a source no rule cites",
		Long: `Take a source out of sources.yaml, with one history entry that
keeps where it was found. A source that any rule cites, retired
rules included, is refused, and the refusal names each rule: drop
the citation with gragas rule edit <id> --uncite <slug> first. A
slug the book does not hold is refused.

  gragas source remove <slug>
  gragas source remove <slug> --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return s.Exit(s.SourceRemove(cmd.Context(), cmd, model.RemoveSource{Slug: args[0]}))
	}
	c.Flags().Bool("apply", false, "Write the files")
	return c
}
