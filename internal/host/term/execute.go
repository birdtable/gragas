package term

import (
	"context"
	"fmt"
	"io"

	"github.com/birdtable/go-console/ui"
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// Execute runs the command tree once and draws it as the kit does: help, a
// command line it did not understand, and the flags, in this terminal's look.
// The kit draws help from the cobra command itself, so the adapter is handed
// the tree and not a struct. onError is told of an error the tree
// returned, before Execute returns it, and writes it as the program's own
// words.
//
// The tree's output flags are the kit's (AddFlags), and a tree without them is
// given them here. The banner, the version flag and the closing word are the
// program's: the session is held, so the kit prints no ending of its own, and
// it is told that the document is printed, so --json gives the program's one
// and no second. The command tree prints the closing word (Look.Closing) on
// stdout, and on stderr under --json (cli.output.7).
func (t *Terminal) Execute(ctx context.Context, tree *cobra.Command, onError func(io.Writer, error)) error {
	l := t.Look()
	out, errOut := tree.OutOrStdout(), tree.ErrOrStderr() // the kit wraps the tree's own in Execute
	run, err := t.run()
	if err == nil {
		// The session is made before the tree's writers are set, for its flags.
		for _, set := range []ui.SessionOption{ui.On(t.on(l, out, errOut)), ui.Out(out), ui.Err(errOut)} {
			set(run)
		}
		run.MarkPrinted()
		err = ui.Execute(ctx, tree, run, gragas(), ui.WithoutVersionFlag())
	}
	if err != nil {
		onError(errOut, err)
	}
	if err != nil {
		return fmt.Errorf("ui execute: %w", err)
	}
	return nil
}

// outputFlags are the names of the kit's flags that gragas has: how a run
// answers and how it is drawn. --yes is not one of them, so the kit gives none.
func outputFlags() ui.Flags {
	return ui.Flags{Plain: "plain", Accessible: "accessible", JSON: "json", NoColor: "no-color"}
}

// AddFlags gives tree the output flags (outputFlags), each setting the one
// session Execute runs under, so a tree built before the run, or after it for
// a command picked in the menu, takes them too. A session that cannot be made
// adds none, and Execute says why.
func (t *Terminal) AddFlags(tree *cobra.Command) {
	run, err := t.run()
	if err != nil {
		return
	}
	run.AddFlags(tree)
	f := outputFlags()
	for _, name := range []string{f.Plain, f.Accessible, f.JSON, f.NoColor} {
		// The kit takes the session's state for the default, and a line already
		// read with --json would have the next tree's help say "(default true)".
		if of := tree.PersistentFlags().Lookup(name); of != nil {
			of.DefValue = "false"
		}
	}
}

// AddFlags gives tree the output flags for a line that is only read, before
// there is a terminal to run it in: they set nothing of any run.
func AddFlags(tree *cobra.Command) { New(Options{}).AddFlags(tree) }

// Stopped is whether os.Interrupt or SIGTERM, the signals Execute's kit
// listens for, ended ctx, the context of a command Execute runs or one made
// from it, as the kit tells it by its own name (ui.Stopped):
// false while the run goes on, and when ctx ended another way.
func Stopped(ctx context.Context) bool {
	_, ok := ui.Stopped(ctx)
	return ok
}

// on is what the kit finds in, out and errOut to be under this terminal's
// environment, in this terminal's look. The environment's locale is never
// read (EnvRules names no locale variable): the terminal draws UTF-8, as the
// look always has, so the goldens do not move with a LANG the tests drop
// (gragas names no locale variable).
func (t *Terminal) on(l Look, out, errOut io.Writer) ui.Terminal {
	on := ui.Detect(t.opt.In, out, errOut, t.opt.Env, ui.EnvRules{})
	on.Colour, on.ErrColour = l.Rich, l.Rich
	on.Width, on.Accessible, on.Dark, on.Unicode = l.Width, l.Accessible, true, true
	return on
}

// kitSession is a session of the kit that runs a command or asks a question
// over on: gragas's endings and messages, no flag of the kit's unless opts
// name some, the line capped at maxLine, and the fixed palette, with opts
// beside them. Its error is NewTable's, which main has already checked before
// anything runs.
func kitSession(on ui.Terminal, opts ...ui.SessionOption) (*ui.Session, error) {
	table, err := exit.NewTable()
	if err != nil {
		return nil, fmt.Errorf("exit new table: %w", err)
	}
	return ui.New(append([]ui.SessionOption{ui.On(on), ui.MaxWidth(maxLine), ui.WithTheme(ui.Contrast()),
		ui.Endings(table, endKinds()), ui.WithMessages(messages()), ui.FlagNames(ui.Flags{})}, opts...)...), nil
}

// endKinds names, in gragas's table, the kinds the kit ends a run on: each is
// a closing word of the closed set, as the table names its kinds by word. The
// roles are the colour of each word, in a question's end and in Look.Closing:
// done is good; findings, refused and failed are bad; the four that wait on
// somebody or something are amber. The symbols are what the kit draws beside
// a word in the accessible form.
func endKinds() ui.EndKinds {
	return ui.EndKinds{
		Failed: string(model.Failed), Usage: string(model.Usage), Declined: string(model.Declined),
		Busy: string(model.Busy), NotReady: string(model.NotReady), Refused: string(model.Refused),
		Symbols: closingSymbols(),
		Roles: map[string]ui.EndRole{
			string(model.Done):     ui.EndGood,
			string(model.Findings): ui.EndBad,
			string(model.Refused):  ui.EndBad,
			string(model.Failed):   ui.EndBad,
			string(model.Usage):    ui.EndAttn,
			string(model.Busy):     ui.EndAttn,
			string(model.NotReady): ui.EndAttn,
			string(model.Declined): ui.EndAttn,
		},
	}
}
