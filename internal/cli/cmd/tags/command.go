// Package tags is the tags command: bare, it suggests the tags the project's
// files show; add and remove change the tags of the project's pin, a plan shown
// first and written only with --apply. It lives in
// a package of its own below internal/cli/cmd; the root joins it from the
// generated join_gen.go.
package tags

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the command table, among the writes of a
// project.
const Order = 234

// Row is the one declaration of tags (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "tags", Then: []string{"add", "remove"}, Order: Order, Spec: true, Context: kit.InProject, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Suggest, add or remove a tag of the project's pin",
		Examples: [2]kit.Example{
			{Line: "gragas tags add <tag>", Does: "show the rules that would begin to apply"},
			{Line: "gragas tags remove <tag> --apply", Does: "take it out of the pin"},
		},
		Writes:   []string{".gragas/pin.json", ".gragas/presets/<tool>/ files and lock.json where a part tag changes"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "tags",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{Use: "tags", Short: Row().Summary, Args: cobra.NoArgs, Long: long}
	c.RunE = func(cmd *cobra.Command, _ []string) error { return s.Exit(suggest(cmd, s)) }
	c.AddCommand(
		change(s, false, "add <tag>", "Add a tag to the project's pin", `Put one tag of the rulebook, written dimension:name as the pin
writes it, into tags in .gragas/pin.json. Every other byte of the pin
stays. A tag the rulebook does not declare is refused, with the
declared ones that come nearest. A tag the pin holds already is said,
and nothing is written. The dry run shows the rules that would begin
and cease to apply, and ends on the apply line.

Where a part tag changes in a project of a release, the plan also
writes the files that release places, as gragas preset does. A tag is
for the whole project: the pin holds none for one package.

  gragas tags add <tag>
  gragas tags add <tag> --apply`),
		change(s, true, "remove <tag>", "Remove a tag from the project's pin", `Take one tag out of tags in .gragas/pin.json. Every other byte of the
pin stays. A tag the pin does not hold is said, and nothing is
written. The dry run shows the rules that would cease and begin to
apply. Where the tracked files or a dependency still show the tag, it
says where, since gragas check will name it again.

Where a part tag changes in a project of a release, the plan also
writes the files that release places, as gragas preset does.

  gragas tags remove <tag>
  gragas tags remove <tag> --apply`))
	return c
}

const long = `Suggest the tags the project's files show and the pin does not hold.
Each is said with the folder, the file or dependency it is seen by and
how many rules would begin to apply, with the line that adds it. A tag
is for the whole project. A tag of the pin that nothing shows any more
is named too. A project with a pin of its own below this one is left
out and named. Nothing is written.

  gragas tags
  gragas tags --json`

// suggest says the lines of bare tags above the closing word.
func suggest(cmd *cobra.Command, s kit.Session) int {
	found, err := s.TagSuggestions(cmd.Context())
	switch {
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: "gragas status"})
	case err != nil:
		return s.End(kit.Ending{Word: model.Failed, What: "no tag could be suggested: " + err.Error(), Steps: model.StepsOf(err)})
	}
	if s.JSON() {
		doc, err := coreapi.TagsDocument(found)
		if err != nil {
			return s.End(kit.Ending{Word: model.Failed, What: "no tag could be suggested: " + err.Error(), Steps: model.StepsOf(err)})
		}
		s.Encoded(doc)
		return s.End(kit.Ending{Word: model.Done, What: "nothing was written"})
	}
	lines := said(found)
	lead := make([]model.Block, len(lines))
	for i, l := range lines {
		lead[i] = model.Note{Text: l}
	}
	return s.End(kit.Ending{Word: model.Done, What: "nothing was written", Lead: lead})
}

func change(s kit.Session, remove bool, use, short, long string) *cobra.Command {
	c := &cobra.Command{
		Use:         use,
		Short:       short,
		Long:        long,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{kit.Writes: "with --apply", kit.Answers: "plan"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return s.Exit(s.Tags(cmd.Context(), cmd, args[0], remove))
	}
	c.Flags().Bool("apply", false, "Write the files")
	return c
}
