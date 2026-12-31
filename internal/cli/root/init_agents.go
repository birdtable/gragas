package root

// The opt-in forms of init in a pinned project (S67): the flags of the files
// for agents, alone.

import (
	"context"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// agentsAlone says the run is an opt-in form: a flag of the files for agents,
// and no flag that answers the project form.
func agentsAlone(cmd *cobra.Command) bool {
	agents, other := false, false
	cmd.Flags().Visit(func(f *pflag.Flag) {
		switch f.Name {
		case "agents", "no-agents":
			agents = true
		case "kind", "apply", "confirm":
		default:
			other = other || cmd.LocalFlags().Lookup(f.Name) != nil
		}
	})
	return agents && !other
}

// initAgents plans what the flags say of the harnesses of a pinned project,
// and nothing else of it.
func (s *session) initAgents(ctx context.Context, cmd *cobra.Command, f initFlags) int {
	root, ok := s.folder()
	if !ok {
		return 1
	}
	argv := commandArgv(cmd, initProject, []string{"kind", "confirm"}, nil)
	record, line, err := s.planLines(argv)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	run := s.planID("init-preview")
	in, out := namesOf(f.agents), namesOf(f.noAgents)
	switch {
	case slices.Contains(in, "") || slices.Contains(out, ""):
		return s.usage("--agents and --no-agents each name a harness plugin", helpLine(cmd))
	case len(in) > 0 && len(out) > 0:
		return s.usage("a run opts in with --agents or out with --no-agents, not both", helpLine(cmd))
	}
	lines := coreapi.Lines{Command: record, Applies: line, Who: cmd.CommandPath(), NamesFile: s.p.Config.NamesFile}
	s.applied = applyGiven(cmd)
	if len(in) > 0 {
		world, ok := s.withGit("list the project's tracked files")
		if !ok {
			return exit.NotReady
		}
		world, err := s.withRemote(world, run)
		if err != nil {
			return s.usage(err.Error(), helpLine(cmd))
		}
		ask := coreapi.ProjectAsk{Files: projectFiles(), NamesFile: s.p.Config.NamesFile, Today: s.today, Releases: s.releases(true, line), Line: s.line, OpenHistory: s.initHistory}
		change := coreapi.AgentsIn(ctx, world, root, in, ask)(lines, run, s.build.Version)
		return s.plan(ctx, planRun{cmd: cmd, change: change, next: line, argv: argv, ask: s.canAsk()})
	}
	name := strings.Join(out, ",")
	change := coreapi.AgentsOut(s.p.World, root, out, lines, run, s.build.Version)
	argv = append(commandArgv(cmd, initProject, []string{"kind", "confirm", "apply"}, nil), "--apply", "--confirm", name)
	next, err := s.line(argv)
	if err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	return s.plan(ctx, planRun{cmd: cmd, change: change, next: next, argv: argv, ask: s.canAsk(), name: name, what: "harness", confirmed: f.confirm})
}

// namesOf is the names a flag gave, in order and once each.
func namesOf(given []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(given)))
}
