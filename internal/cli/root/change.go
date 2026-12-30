package root

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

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
	if code, ok := s.noAddressTyped(c, append(slices.Clone(argv), "--confirm", pr.confirmed)); !ok {
		return code
	}
	record, line, err := s.planLinesAt(argv, end)
	pr.argv = argv
	if err == nil && pr.name != "" {
		pr.argv = slices.Concat(argv[:end], []string{"--confirm", pr.name}, argv[end:])
		_, line, err = s.planLinesAt(pr.argv, end+2)
	}
	if err != nil {
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	}
	ask := model.ChangeAsk{Root: root, Command: record, Applies: line, Line: s.line, Who: c.CommandPath(),
		Run: s.planID(dryRun), Engine: s.build.String(), NamesFile: s.p.Config.NamesFile}
	h, err := s.p.History(ask.Run)
	switch {
	case errors.Is(err, ErrNoGit):
		return s.noGit()
	case err != nil:
		return s.end(ending{word: model.Failed, what: "git could not be set up: " + err.Error(), steps: model.StepsOf(err)})
	}
	w := s.p.World
	w.History = h
	ch, ref, err := mk(w, ask)
	if ref != nil || err != nil {
		return s.notPlanned(c, ref, err)
	}
	if s.heldLine != "" {
		line = s.heldLine
	}
	pr.cmd, pr.change, pr.next = c, ch, line
	s.ci, s.moved = ch.CI, ch.Moved
	code := s.plan(ctx, pr)
	s.holdAsked(ch.Asked(), ch.CI(), ch.Moved())
	return code
}

// holdAsked puts lines, what the plan of a change asks a person to add, in the
// run's document: preset's report, else a document of its own, which holds what
// the plan says of the project's CI too, and moved, the lines an upgrade's
// releases differ in.
func (s *session) holdAsked(lines []model.WiringLine, ci model.ProjectWiring, moved coreapi.AskedLines) {
	asked := moved
	asked.Lines, asked.CILines = append([]model.WiringLine{}, lines...), ci.Lines
	asked.Files, asked.Plain, asked.Unjudged, asked.Spoiled = ci.Files, ci.Plain, ci.Unjudged, ci.Spoiled
	if asked.None() {
		return
	}
	switch data := s.data.(type) {
	case coreapi.PresetReport:
		data.Lines = lines
		s.data = data
	case nil:
		s.data = asked
	}
}

// noGit ends a run that needs the history of the repository when the settings
// name no git: programs.git, or GRAGAS_GIT over it, is where the path to it
// comes from.
func (s *session) noGit() int {
	return s.end(ending{word: model.NotReady, what: "this needs git to name who made the change, and the settings name none: set programs.git to git's absolute path, or GRAGAS_GIT (docs/settings.md)", next: "gragas help"})
}

// applyGiven is whether the command was given --apply.
func applyGiven(c *cobra.Command) bool {
	on, err := c.Flags().GetBool("apply")
	return err == nil && on
}

// freshGiven is whether the command was given --fresh.
func freshGiven(c *cobra.Command) bool {
	on, err := c.Flags().GetBool("fresh")
	return err == nil && on
}

// noAddressTyped ends the run as a usage error, ok false, when argv, the words
// of c, hold an address that may hold a login (coreapi.AddressTyped): before a
// plan is made, so none, its journal or the history holds it.
func (s *session) noAddressTyped(c *cobra.Command, argv []string) (code int, ok bool) {
	if why := coreapi.AddressTyped(argv); why != "" {
		return s.end(ending{word: model.Usage, what: why, next: helpLine(c)}), false
	}
	return 0, true
}

// ruleArgv is the words of applies, before --apply and any quoting, and the
// index where its flags end: that of the -- it writes, else len(argv). A bool flag the person set to false is replayed
// as --x=false, for a bare --x means true. The arguments come
// after the flags and a -- where any starts with a dash, so none is replayed
// as a flag; with none that does, they stay before the flags as typed.
func ruleArgv(c *cobra.Command, args []string) ([]string, int) {
	argv := strings.Fields(c.CommandPath())
	dashed := slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "-") })
	if !dashed {
		argv = append(argv, args...)
	}
	c.Flags().Visit(func(f *pflag.Flag) {
		if f.Name == "apply" || f.Name == "confirm" {
			// the yes and the name are answers, not the command: the record
			// is the same however they were given
			return
		}
		if f.Value.Type() == "bool" {
			if f.Value.String() == "false" {
				argv = append(argv, "--"+f.Name+"=false")
			} else {
				argv = append(argv, "--"+f.Name)
			}
			return
		}
		for _, v := range flagValues(f) {
			argv = append(argv, "--"+f.Name, v)
		}
	})
	end := len(argv)
	if dashed {
		argv = append(argv, "--")
		argv = append(argv, args...)
	}
	return argv, end
}

// flagValues are the values a flag was given, one for a plain flag and each
// for a repeatable one.
func flagValues(f *pflag.Flag) []string {
	if sv, ok := f.Value.(pflag.SliceValue); ok {
		return sv.GetSlice()
	}
	return []string{f.Value.String()}
}

// notPlanned ends a change that was refused or could not be planned.
func (s *session) notPlanned(c *cobra.Command, ref *model.Refusal, err error) int {
	next, byPlugin := coreapi.PluginNext(err)
	switch {
	case byPlugin:
		// a value no installed plugin ranks, or a plugin not approved
		return s.end(ending{word: model.NotReady, what: err.Error(), next: next, prose: coreapi.PluginProse(err)})
	case ref != nil:
		return s.end(ending{word: ref.Word(), what: ref.Observed(), steps: ref.Steps(), prose: ref.Advice()})
	case errors.Is(err, coreapi.ErrNotReady):
		// validate names what is not ready: a file the engine cannot read; a
		// parent not read at its pin names its own next line, the same
		// command with --apply, which fetches it
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: coreapi.NextOf(err, "gragas validate")})
	case errors.Is(err, coreapi.ErrDocsOutside):
		return s.end(ending{word: model.Usage, what: coreapi.ErrDocsOutside.Error(), next: helpLine(c)})
	case errors.Is(err, coreapi.ErrTagUnchanged):
		return s.end(ending{word: model.Done, what: err.Error()})
	case errors.Is(err, coreapi.ErrNothingToUpgrade):
		return s.end(ending{word: model.Done, what: err.Error()})
	}
	return s.end(ending{word: model.Failed, what: "the plan could not be made: " + err.Error(), steps: model.StepsOf(err)})
}
