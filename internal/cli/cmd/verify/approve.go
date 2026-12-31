package verify

import (
	"errors"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

const approveLine = "gragas verify approve"

// approve is gragas verify approve: the screen of each command the project's
// claims name, and with --digest and --apply a person's yes to one.
func approve(s kit.Session) *cobra.Command {
	var digest string
	c := &cobra.Command{
		Use:   "approve",
		Short: "Show the commands the claims name, and record a yes to one",
		Long: `Shows each command a claim of the pin tries its rule's examples with: the
program as it was found, each argument apart and escaped, the files, and a
digest of all of it with the rule and its examples. It starts nothing.

With --digest and --apply it records, on this machine only, the yes to the
command of that digest, everything read anew: a change of the claim, of a
file, of the rule, of an example or of the program's place gives another
digest, and no yes. There is no default. The record is not that of plugins:
a yes to a command approves no plugin. Where the names list hides any part
of what would be shown, no digest is given.

  gragas verify approve
  gragas verify approve --digest command-sha256:<digest> --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{kit.Writes: "with --apply"},
		RunE: func(c *cobra.Command, _ []string) error {
			return s.Exit(runApprove(c, s, model.Digest(digest)))
		},
	}
	c.Flags().StringVar(&digest, "digest", "", "The digest of the command shown, which --apply records")
	c.Flags().BoolVar(s.ApplyFlag(), "apply", false, "Write the files")
	return c
}

func runApprove(c *cobra.Command, s kit.Session, digest model.Digest) int {
	ctx := c.Context()
	book, err := s.HoldsRulebook(ctx)
	if err != nil {
		return notReady(s, err)
	}
	if book {
		return s.End(kit.Ending{Word: model.Refused, What: "a claim is a line of a project's pin, and this folder holds a rulebook", Next: "gragas prove"})
	}
	if s.Applying() {
		got, err := s.ApproveClaimCommand(ctx, digest)
		switch {
		case errors.Is(err, coreapi.ErrNoCommandDigest), errors.Is(err, coreapi.ErrCommandDigest):
			return s.End(kit.Ending{Word: model.Refused, What: "nothing was recorded: " + err.Error(), Next: approveLine})
		case err != nil:
			return notReady(s, err)
		}
		if s.JSON() {
			s.Document(coreapi.ClaimCommandsDocument([]model.ClaimCommand{got}))
		}
		return s.End(kit.Ending{Word: model.Done, What: "the command of " + strconv.QuoteToASCII(string(got.Rule)) + " is approved on this machine, as " + string(got.Digest)})
	}
	commands, err := s.ShowClaimCommands(ctx)
	if err != nil {
		return notReady(s, err)
	}
	return showCommands(s, commands, digest)
}

// showCommands ends the run on the screen of commands, held to digest where
// one is given.
func showCommands(s kit.Session, commands []model.ClaimCommand, digest model.Digest) int {
	var next string
	found := digest == ""
	var lead []model.Block
	for _, c := range commands {
		if digest != "" && c.Digest == digest {
			found = true
		}
		if next == "" && c.Digest != "" && !c.Approved && (digest == "" || c.Digest == digest) {
			next = approveLine + " --digest " + string(c.Digest) + " --apply"
		}
		lead = append(lead, commandScreen(c)...)
	}
	if !found {
		return s.End(kit.Ending{Word: model.Refused, What: coreapi.ErrCommandDigest.Error(), Next: approveLine})
	}
	what := "nothing was recorded yet: read each command whole, and approve the digest of one you would run"
	switch {
	case len(commands) == 0:
		what = "no claim of the pin names a command"
	case next == "":
		what = "nothing to record"
	}
	end := kit.Ending{Word: model.Done, What: what, Next: next}
	if s.JSON() {
		s.Document(coreapi.ClaimCommandsDocument(commands))
		return s.End(end)
	}
	if next != "" {
		lead = append(lead, model.DryRunFooter{Flag: "--apply"})
	}
	end.Lead = lead
	return s.End(end)
}

// commandScreen is one command as it is read before a yes: every text escaped
// and whole, each argument apart.
func commandScreen(c model.ClaimCommand) []model.Block {
	q := strconv.QuoteToASCII
	list := func(all []string) string {
		out := make([]string, 0, len(all))
		for _, s := range all {
			out = append(out, q(s))
		}
		return "[" + strings.Join(out, ", ") + "]"
	}
	rows := []string{
		"rule       " + q(c.Statement),
		"claimed by " + q(c.Tool) + " " + q(c.ToolRule),
		"project    " + q(c.Project),
		"program    " + q(c.Program),
		"command    " + list(c.Try),
		"in         " + list(c.In),
		"files      " + list(c.Files),
		"examples   " + strconv.Itoa(c.Examples),
	}
	switch {
	case c.Digest == "":
		rows = append(rows, "no digest  "+q(c.Why))
	case c.Approved:
		rows = append(rows, "digest     "+string(c.Digest)+" (approved on this machine)")
	default:
		rows = append(rows, "digest     "+string(c.Digest))
	}
	return []model.Block{model.Heading{Text: q(string(c.Rule))}, model.List{Items: rows}}
}
