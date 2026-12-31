package root

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// writes is the annotation a command that can write carries, and what it
// says: the run that writes is the one given --apply, unless the value says
// otherwise. mayWrite reads it, so
// the list of writing commands is the commands' own (cli.commands.1).
const writes = "writes"

// stoppedAtMenu is why a run a signal ended at the open menu failed.
const stoppedAtMenu = "stopped by a signal while the menu was open: no command was run"

func (s *session) newRoot(ctx context.Context) *cobra.Command {
	root := &cobra.Command{
		Use:           "gragas",
		Short:         "The rulebook, as presets you import",
		Long:          rootLong(PlaceNeither, false),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.CompletionOptions.HiddenDefaultCmd = true
	// Args left unset: cobra's default names an unknown command and the
	// nearest one, and the error handler says what to type.
	root.RunE = func(c *cobra.Command, _ []string) error {
		if !s.canAsk() {
			return s.helpInPlaceOfTheMenu(c)
		}
		argv, outcome := s.menu(ctx)
		if c.Context().Err() != nil {
			// Stopped while the question was open, which a read of a line can
			// outlast: what was typed after the stop starts nothing.
			return exitErr(s.end(ending{word: model.Failed, what: stoppedAtMenu, next: "gragas"}))
		}
		if outcome == model.PickFailed {
			// The person was never asked, so this is no answer of theirs.
			return s.helpInPlaceOfTheMenu(c)
		}
		if argv == nil {
			return nil // backed out of the menu: an answer, and nothing to say
		}
		next := s.newRoot(ctx)
		next.SetArgs(argv)
		return next.ExecuteContext(ctx)
	}
	pf := root.PersistentFlags()
	if s.p.Flags != nil {
		s.p.Flags(root)
	}
	pf.Bool("all", false, "Help lists every command, not only those that run here")
	pf.String(strings.TrimPrefix(config.ConfigFlag, "--"), "", "The settings file ("+config.ConfigVar+")")
	root.PersistentPreRunE = s.preRun
	for _, b := range built() {
		c := b.New(kitSession{s})
		if c == nil {
			continue // cobra adds help itself
		}
		// A family's own verb takes the flag: the family alone lists nothing.
		if b.Row.SARIF && !c.HasSubCommands() {
			c.Flags().Bool("sarif", false, "Answer in one SARIF document")
		}
		root.AddCommand(c)
	}
	return root
}

// rootLong is the root's help text with the commands that run in place p
// (all of them with all set).
func rootLong(p Place, all bool) string {
	return `Gragás is a rulebook plus presets: shared configs that
projects import into their own tool configs. This
program checks the rulebook and writes the files made
from it.

` + helpCommands(commands(), p, all) + `

Environment:
  ` + config.NamesFileVar + `  a private file of names public
                     text must not hold, one regular
                     expression a line; unset skips it
  ` + stateVarHelp() + `where --apply keeps its lock
                     and run record (gragas/ in it),
                     else the user's state folder
  CI                 set: no colour, banner or question
  NO_COLOR, TERM, COLUMNS, ACCESSIBLE  as everywhere

Exit codes: 0 done, 1 refused or failed, 2 usage,
3 busy, 4 not ready.`
}

// stopHeard is the line a run says on standard error when a signal has
// cancelled it: the run ends at its next step, on failed.
const stopHeard = "stopping on a signal (%v): the run ends at its next step"

// preRun is the root's first hook. It ties the kit's stop to the commands':
// the kit cancels the context it hands the tree (c's), and the commands hold
// the one Execute made cancellable. Then it ends the run on a
// settings problem, and claims the record of a run that writes.
func (s *session) preRun(c *cobra.Command, args []string) error {
	s.running = c
	s.rec.keepNoLogin(c, args)
	if s.stop != nil {
		// The signal reaches c's context through two goroutines of the kit,
		// so a run can read on past it. The run says it heard the signal
		// once the cancel has landed, and ends only after saying so, so a
		// reader of standard error knows from the line that the run is
		// stopping, never from a wait.
		s.heard = make(chan struct{})
		s.unhook = context.AfterFunc(c.Context(), func() {
			defer close(s.heard)
			// A context that ends with the command has Canceled itself as its
			// cause; a signal's cause names the signal and wraps Canceled. The
			// kit that listens for the signal tells the two apart by its own
			// name (Process.Stopped), and the line says the
			// cause as the kit wrote it.
			if s.p.Stopped != nil && s.p.Stopped(c.Context()) {
				s.diag("", fmt.Sprintf(stopHeard, context.Cause(c.Context())))
			}
			s.stop()
		})
	}
	if s.p.Problem != nil {
		s.quiet = s.hooked
		return exitErr(s.endSettings(s.p.Problem))
	}
	if mayWrite(c) {
		if e := s.rec.claim(c.Context()); e != nil {
			return exitErr(s.end(*e))
		}
	}
	return nil
}

// mayWrite is a run that is claimed and recorded before it writes: of a
// command that carries the writes annotation, given --apply or writing
// always. One that writes files of its own is never claimed.
func mayWrite(c *cobra.Command) bool {
	how, ok := c.Annotations[writes]
	if !ok || how == kit.WritesOwnFiles {
		return false
	}
	if how == kit.WritesAlways || how == kit.WritesBoth {
		return true
	}
	if apply, err := c.Flags().GetBool("apply"); err != nil || !apply {
		return false
	}
	if c.Flags().Lookup("check") == nil {
		return true
	}
	check, err := c.Flags().GetBool("check")
	return err == nil && !check
}

// menu offers the commands that fit the working folder at a terminal and
// returns the argv picked. It collects and never applies: the command it
// returns runs with its own form. The argv is nil unless a row was picked.
func (s *session) menu(ctx context.Context) ([]string, model.PickOutcome) {
	picked, outcome := s.p.World.Terminal.Pick(menuTitle, menuChoices(commands(), s.place(ctx)), menuHint)
	if outcome != model.PickAnswered || picked == "" {
		return nil, outcome
	}
	return []string{picked}, outcome
}

// helpInPlaceOfTheMenu is the bare command where no menu can be put to a
// person: the help, and the usage ending with its line.
func (s *session) helpInPlaceOfTheMenu(c *cobra.Command) error {
	if err := c.Help(); err != nil {
		return fmt.Errorf("print help: %w", err)
	}
	s.dieSaying("gragas --help", "no command given, and nobody to ask which one", "see `gragas --help`")
	return exitErr(exit.Usage)
}

// canAsk is whether the run may show the menu: a person at a terminal, not
// under --json and not in CI.
func (s *session) canAsk() bool { return !s.json && !s.p.Config.CI && s.p.World.Terminal.CanAsk() }

// planID is the id a change is planned under: the record's, else one of its own
// where a person may yet type yes and the plan is applied, since the journal
// takes each id once, else label, which nothing applies.
func (s *session) planID(label string) string {
	if id := s.rec.id(); id != "" {
		return id
	}
	if s.canAsk() {
		return rand.Text()
	}
	return label
}

// withRun adds the run's id to what a run that is recorded says when it
// fails, so a person can quote it.
func (s *session) withRun(what string) string {
	if id := s.rec.id(); id != "" {
		return what + " (run " + id + ")"
	}
	return what
}
