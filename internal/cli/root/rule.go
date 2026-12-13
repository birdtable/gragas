package root

import (
	"context"
	"errors"
	"slices"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ruleWords are the words of `gragas rule` that the rule package
// (internal/cli/cmd/rule) does not carry: each plans the change, shows it and
// writes it only with --apply (cli.commands.2), with a line for the history.
// They are joined to the rule command in commands.go.
func (s *session) ruleWords(ctx context.Context) []*cobra.Command {
	words := []*cobra.Command{s.rulePair(ctx), s.ruleReplace(ctx), s.ruleRestore(ctx), s.ruleDemote(ctx), s.ruleConfirm(ctx)}
	words = append(words, s.ruleDecided(ctx)...)
	return append(words, s.ruleExclusions(ctx)...)
}

func (s *session) rulePair(ctx context.Context) *cobra.Command {
	var target, good, bad string
	var number int
	c := &cobra.Command{
		Use:   "pair <id>",
		Short: "Add an example pair to a rule",
		Long: `Add a good and a bad example to rule <id>: the rule lists the
pair with its target, and the two files, paths from the
repository's root, are copied to pairs/<id>/<n>/good.<ext> and
bad.<ext> in the rulebook's folder, where a binding's
--pair <n> and --pair-path name them and prove runs them. The
two files share an extension, the pair's language, and each
holds at most 1 MiB. --number takes the next free one when it
is left out. A number whose folder holds other files is
refused. A second identical run ends "nothing to do".

The gate replays this command over the tree of the commit before
the one that records the pair, so the two files must be committed
there, at the paths given. A file only the working tree holds is
not there: a rulebook that lands by squash commits the sources in
an earlier change.

  gragas rule pair <id> --target config --good good.json --bad bad.json
  gragas rule pair <id> --target config --good good.json --bad bad.json --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{writes: "with --apply"},
	}
	c.RunE = func(_ *cobra.Command, args []string) error {
		req := model.AddPair{ID: args[0], Number: number, Target: model.TargetType(target), Good: good, Bad: bad}
		return exitErr(s.ruleChange(ctx, c, args, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.RulePair(ctx, w, ask, req)
		}))
	}
	f := c.Flags()
	f.StringVar(&target, "target", "", "The target type, such as config or source")
	f.StringVar(&good, "good", "", "The file of the good example, a path from the repository's root")
	f.StringVar(&bad, "bad", "", "The file of the bad example, with the good one's extension")
	f.IntVar(&number, "number", 0, "The pair's number; the next free one when left out")
	f.BoolVar(&s.applied, "apply", false, "Write the files")
	return c
}

// ruleChange makes the change of a rule command and runs it through the form.
func (s *session) ruleChange(ctx context.Context, c *cobra.Command, args []string, mk func(port.Ports, model.ChangeAsk) (*coreapi.Change, *model.Refusal, error)) int {
	return s.changeWith(ctx, c, args, mk, s.canAsk())
}

// changeWith is ruleChange, and asks at a terminal only when asking is true: a
// command whose plan is not the plan it applies (plugin record, whose apply
// runs a tool) never asks, and is applied by --apply alone.
func (s *session) changeWith(ctx context.Context, c *cobra.Command, args []string, mk func(port.Ports, model.ChangeAsk) (*coreapi.Change, *model.Refusal, error), asking bool) int {
	return s.changeRun(ctx, c, args, mk, planRun{ask: asking})
}

// changeRun is changeWith with the form's run pr: whether it asks, and for a
// step that cannot be taken back, the name it asks for. The command, the
// change and the apply line are filled in here; a step with a name is applied
// by a line that gives it, --confirm and the name.
func (s *session) changeRun(ctx context.Context, c *cobra.Command, args []string, mk func(port.Ports, model.ChangeAsk) (*coreapi.Change, *model.Refusal, error), pr planRun) int {
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	argv, end := ruleArgv(c, args)
	record, line, err := s.planLinesAt(argv, end)
	if err == nil && pr.name != "" {
		_, line, err = s.planLinesAt(slices.Concat(argv[:end], []string{"--confirm", pr.name}, argv[end:]), end+2)
	}
	if err != nil {
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	}
	ask := model.ChangeAsk{Root: root, Command: record, Applies: line, Line: s.line, Who: c.CommandPath(),
		Run: s.rec.id(), Engine: s.build.String(), NamesFile: s.p.Config.NamesFile}
	if ask.Run == "" {
		// a plan that is not applied has no run record; the label stands for it
		ask.Run = "dry-run"
	}
	h, err := s.p.History(ask.Run)
	switch {
	case errors.Is(err, ErrNoGit):
		return s.noGit()
	case err != nil:
		return s.end(ending{word: model.Failed, what: "git could not be set up: " + err.Error()})
	}
	w := s.p.World
	w.History = h
	ch, ref, err := mk(w, ask)
	next, byPlugin := coreapi.PluginNext(err)
	switch {
	case byPlugin:
		// a value no installed plugin ranks, or a plugin not approved
		return s.end(ending{word: model.NotReady, what: err.Error(), next: next})
	case ref != nil:
		return s.end(ending{word: ref.Word(), what: ref.Observed(), next: ref.Hint()})
	case errors.Is(err, coreapi.ErrNotReady):
		// validate names what is not ready: a file the engine cannot read; a
		// parent not read at its pin names its own next line, the same
		// command with --apply, which fetches it
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: coreapi.NextOf(err, "gragas validate")})
	case errors.Is(err, coreapi.ErrNothingToImport):
		return s.end(ending{word: model.Done, what: "nothing to import"})
	case errors.Is(err, coreapi.ErrNothingToUpgrade):
		return s.end(ending{word: model.Done, what: err.Error()})
	case err != nil:
		return s.end(ending{word: model.Failed, what: "the plan could not be made: " + err.Error()})
	}
	pr.cmd, pr.change = c, ch
	if !pr.shown {
		// a shown plan names its own line: it has no --apply to give
		pr.next = line
	}
	return s.plan(ctx, pr)
}

// noGit ends a run that needs the history of the repository when the settings
// name no git: programs.git, or GRAGAS_GIT over it, is where the path to it
// comes from.
func (s *session) noGit() int {
	return s.end(ending{word: model.NotReady, what: "this needs git to name who made the change, and the settings name none: set programs.git to git's absolute path, or GRAGAS_GIT (docs/settings.md)", next: "gragas help rule"})
}
