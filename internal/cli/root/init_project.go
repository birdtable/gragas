package root

// The project form of init (S39): the release is named by where it is, its
// version and the hash its tree must have, all by flag, location first. The
// core plans the pin, the state file and the lock that holds the yes; this file
// only reads the flags, builds the one world a fetch needs and ends the run in
// the form every plan command ends in.

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

const initProject = "gragas init --kind project"

func (s *session) initProject(ctx context.Context, cmd *cobra.Command, f initFlags) int {
	root, ok := s.folder()
	if !ok {
		return 1
	}
	run := s.rec.id()
	if run == "" {
		run = "init-preview"
	}
	world, err := s.withRemote(s.p.World, run)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	// The questions and the plan read the release the answers name, and a dry
	// run may fetch it into the releases cache, held to the hash given, as
	// --apply does: nothing is written under the project, and the copy is
	// placed in the cache, then verified before any use, a mismatch being
	// discarded.
	read := func(f initFlags, kinds []string) (coreapi.ProjectChoices, error) {
		form := coreapi.ProjectInit{Rulebook: f.rulebook, Source: f.source, Version: f.version, ContentHash: f.contentHash, Kinds: kinds}
		form.Releases = s.releases(true, "")
		if err := form.CheckRelease(); err != nil {
			return coreapi.ProjectChoices{}, fmt.Errorf("read the release: %w", err)
		}
		return coreapi.ReadProjectChoices(ctx, world, form, kinds)
	}
	// No version named and a source that lists its versions: the newest one
	// its withdrawn list does not name. A source that does not list them (git
	// until its tags can be listed) is asked for the version as before.
	chosen := false
	if !cmd.Flags().Changed("version") && f.source != "" {
		if v, notes, err := coreapi.NewestRelease(ctx, world, f.source); err == nil && v != "" {
			for _, n := range notes {
				s.warn("%s", n)
			}
			f.version, chosen = v, true
		}
	}
	versionAsked := s.askProject(ctx, cmd, root, &f, read) || chosen
	s.applied = applyGiven(cmd)
	// the version is the release's, so a default of the rulebook form is no
	// answer: only one given is read
	version := ""
	if cmd.Flags().Changed("version") || versionAsked {
		version = f.version
	}
	form := coreapi.ProjectInit{
		Rulebook: f.rulebook, Source: f.source, Version: version, ContentHash: f.contentHash,
		Parts: f.parts, Kinds: f.kinds,
	}
	// The form is judged before any line is made from the arguments: a line
	// that cannot quote a word names it, and the source may hold a secret.
	if err := form.Check(world); err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	record, line, err := s.planLines(commandArgv(cmd, initProject, []string{"kind"}, nil))
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	form.Releases = s.releases(true, line)
	if form.Wiring, err = s.projectWiring(ctx, root, form, f.tools); err != nil {
		return s.wiringEnded(cmd, err)
	}
	change, err := coreapi.InitProject(world, root, form, coreapi.Lines{Command: record, Applies: line, Who: cmd.CommandPath()}, run, s.build.Version)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	s.sayProjectWiring(form.Wiring)
	return s.plan(ctx, planRun{cmd: cmd, change: change, next: line, ask: s.canAsk()})
}
