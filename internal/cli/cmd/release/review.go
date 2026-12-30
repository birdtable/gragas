package release

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// review is release review: the line of history.jsonl that says which owner
// read the built files of one checker, at the digest a release gives them.
func review(s kit.Session) *cobra.Command {
	var req model.ReleaseRequest
	var reviewer string
	c := &cobra.Command{
		Use:   "review <checker>",
		Short: "Record that an owner read a checker's built files",
		Long: `Record your own review of a checker's built files, as one line of
history.jsonl. An owner of the rulebook who is not the checker's
publisher reads the files, then runs this and gives their own name.
A rulebook that sets checker_second_reviewer releases no checker
without one.

gragas works the digest out from the files in the folder, as gragas
release does, and nobody types it. The review counts for those bytes
alone: after a change of one byte the files need a new review. As
release does, it holds the files to checkers/<name>/.

The reviewer's name is a statement of whoever runs this command. gragas
asks no server who that is. It can't prove who read the code, that
anybody did, or that two names are two people. Who brought this line to
the main branch is shown by its commit and its pull request: have an
owner who isn't the publisher approve that.

The plan shows the name git is set to here beside the reviewer's, on the
screen alone. Where that is the publisher's id the review is refused.

  gragas release review no-loops --checkers dist/checkers --reviewer ann
  gragas release review no-loops --checkers dist/checkers --reviewer ann --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{kit.Writes: "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if reviewer == "" {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: "--reviewer names the owner who read the files", Next: "gragas release review --help"}))
		}
		return s.Exit(s.ReleaseReview(cmd.Context(), cmd, args[0], reviewer, req))
	}
	f := c.Flags()
	f.Bool("apply", false, "Write the files")
	f.StringVar(&reviewer, "reviewer", "", "The owner who read the files, by the id the rulebook gives")
	f.StringVar(&req.Checkers, "checkers", "", "The folder of the built checkers, one folder for each row of checkers.jsonl")
	f.StringVar(&req.GoAnalyzers, "go-analyzers", "", "The folder of the Go analyzers' source, held under checkers/go-analyzers/")
	return c
}
