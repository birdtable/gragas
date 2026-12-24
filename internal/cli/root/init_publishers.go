package root

// The form of init that says yes to the publishers of a release's checks in a
// project that is set up already: --publisher, alone.

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// publishersAlone says the run gives --publisher, and no other answer of init.
func publishersAlone(cmd *cobra.Command) bool {
	given, other := false, false
	cmd.Flags().Visit(func(f *pflag.Flag) {
		switch f.Name {
		case "publisher":
			given = true
		case "kind", "apply":
		default:
			other = other || cmd.LocalFlags().Lookup(f.Name) != nil
		}
	})
	return given && !other
}

// initPublishers plans the yes to the publishers f names in the project set up
// in root, and nothing else of it.
func (s *session) initPublishers(ctx context.Context, cmd *cobra.Command, world port.Ports, root model.Root, f initFlags) int {
	argv := commandArgv(cmd, initProject, []string{"kind"}, nil)
	record, line, err := s.planLines(argv)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	run := s.rec.id()
	if run == "" {
		run = "init-preview"
	}
	s.applied = applyGiven(cmd)
	ask := coreapi.ProjectAsk{Files: projectFiles(), NamesFile: s.p.Config.NamesFile, Releases: s.releases(true, line), Line: s.line}
	lines := coreapi.Lines{Command: record, Applies: line, Who: cmd.CommandPath()}
	change := coreapi.PublishersIn(world, root, coreapi.PublishersAsk{Given: f.publishers, Project: ask}, lines, run, s.build.Version)
	return s.plan(ctx, planRun{cmd: cmd, change: change, next: line, argv: argv, ask: s.canAsk()})
}
