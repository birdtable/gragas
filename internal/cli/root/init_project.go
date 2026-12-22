package root

// The project form of init (S39): the release is named by where it is, its
// version and the hash its tree must have, all by flag, location first. The
// core plans the pin, the state file and the lock that holds the yes; this file
// only reads the flags, builds the one world a fetch needs and ends the run in
// the form every plan command ends in.

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const initProject = "gragas init --kind project"

// alreadyPinned ends an init in a folder whose pin is not init's to change. A
// pin left in YAML ends it as it ends check: with the way to set the project
// up again.
func (s *session) alreadyPinned() int {
	if here, err := s.p.World.Tree.Open(""); err == nil {
		if old := coreapi.OldPin(s.p.World, string(here)); old != nil {
			return s.end(ending{word: model.NotReady, what: coreapi.Reason(old), next: cmp.Or(coreapi.OldPinNext(old, "gragas check", s.line), "gragas status")})
		}
	}
	return s.end(ending{word: model.NotReady, what: "already pinned: this folder follows a rulebook", next: "gragas status"})
}

// overPin is f in a folder that has a pin: one init replaces answers what no
// flag gave, the rulebook, its source, the parts and the kinds. Any other pin
// ends the run, with the code answered.
func (s *session) overPin(ctx context.Context, world port.Ports, root model.Root, f initFlags) (initFlags, int, bool) {
	old, err := coreapi.SourcePin(ctx, world, root, s.releases(true, ""), f.rulebook)
	if r, ok, rerr := coreapi.RefusalOf(err); ok && rerr == nil {
		return f, s.end(ending{word: r.Word(), what: r.Observed(), next: r.Hint()}), false
	}
	switch {
	case errors.Is(err, coreapi.ErrNotReady):
		return f, s.end(ending{word: model.NotReady, what: err.Error(), next: coreapi.NextOf(err, "gragas status")}), false
	case err != nil:
		return f, s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)}), false
	case old == nil:
		return f, s.alreadyPinned(), false
	}
	f.rulebook, f.source = cmp.Or(f.rulebook, old.Rulebook), cmp.Or(f.source, old.Source)
	if len(f.parts) == 0 {
		f.parts = old.Parts()
	}
	if len(f.kinds) == 0 {
		f.kinds = old.Kinds()
	}
	return f, 0, true
}

// newestVersion sets f's version, which no flag named, to the newest one its
// source lists that its withdrawn list does not name, and reports whether it
// did. A source that holds none, or whose versions cannot be read, is asked
// for the version; for an ssh:// one that could not be listed the run says the
// listing's error and its mend first, then what an agent's key can't do yet, and
// ends there where nobody can be asked. The source is judged before
// it is asked for its versions: one that is refused ends the run, with the
// code answered.
func (s *session) newestVersion(ctx context.Context, cmd *cobra.Command, world port.Ports, f *initFlags) (chosen bool, code int, ok bool) {
	if cmd.Flags().Changed("version") || f.source == "" {
		return false, 0, true
	}
	if err := (coreapi.ProjectInit{Rulebook: f.rulebook, Source: f.source, ContentHash: f.contentHash}).CheckSource(world); err != nil {
		return false, s.usage(err.Error(), helpLine(cmd)), false
	}
	v, notes, err := coreapi.NewestRelease(ctx, world, f.source)
	if why := coreapi.UnlistedSSH(f.source); err != nil && why != "" {
		said := "the versions of the source could not be listed: " + err.Error()
		if mend := coreapi.ListingMend(err); mend != "" {
			said += ": " + mend
		}
		why = said + "; " + why + ": if that is so, name the version with --version, or clone the repository and give the clone's folder with --from"
		if !s.canAsk() {
			return false, s.usage(why, helpLine(cmd)), false
		}
		s.warn("%s", why)
	}
	if err != nil || v == "" {
		return false, 0, true
	}
	for _, n := range notes {
		s.warn("%s", n)
	}
	f.version = v
	return true, 0, true
}

// initProject runs the project form; pinned says the folder has a pin.
func (s *session) initProject(ctx context.Context, cmd *cobra.Command, f initFlags, pinned bool) int {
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
	if pinned {
		over, code, ok := s.overPin(ctx, world, root, f)
		if !ok {
			return code
		}
		f = over
	}
	// The questions and the plan read the release the answers name, and a dry
	// run may fetch it into the releases cache, held to the hash given, as
	// --apply does: nothing is written under the project, and the copy is
	// placed in the cache, then verified before any use, a mismatch being
	// discarded.
	read := func(f initFlags, kinds []string) (coreapi.ProjectChoices, error) {
		form := coreapi.ProjectInit{Rulebook: f.rulebook, Source: f.source, Version: f.version, ContentHash: f.contentHash, Kinds: kinds}
		form.Releases = s.releases(true, "")
		if err := form.CheckRelease(world); err != nil {
			return coreapi.ProjectChoices{}, fmt.Errorf("read the release: %w", err)
		}
		return coreapi.ReadProjectChoices(ctx, world, form, kinds)
	}
	chosen, code, ok := s.newestVersion(ctx, cmd, world, &f)
	if !ok {
		return code
	}
	givenHash := f.contentHash
	versionAsked := s.askProject(ctx, cmd, &f, read) || chosen
	s.applied = applyGiven(cmd)
	// the version is the release's, so a default of the rulebook form is no
	// answer: only one given is read
	version := ""
	if cmd.Flags().Changed("version") || versionAsked {
		version = f.version
	}
	// a version no flag gave is in the lines, so the line to apply is for the
	// release the plan shows, though a newer one is made in between
	fill := map[string][]string{}
	if versionAsked {
		fill["version"] = []string{version}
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
	record, line, err := s.planLines(commandArgv(cmd, initProject, []string{"kind"}, fill))
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	form.Releases = s.releases(true, line)
	if form.Wiring, err = s.projectWiring(ctx, root, f.tools); err != nil {
		return s.wiringEnded(cmd, err)
	}
	// a content hash no flag gave, answered or the tag's, is in the lines too, so
	// a tag moved after the plan is refused by the line to apply, not followed
	if form = form.AtItsHash(ctx, world); form.ContentHash != givenHash {
		fill["content-hash"] = []string{form.ContentHash}
		if record, line, err = s.planLines(commandArgv(cmd, initProject, []string{"kind"}, fill)); err != nil {
			return s.usage(err.Error(), helpLine(cmd))
		}
		form.Releases = s.releases(true, line)
	}
	change, err := coreapi.InitProject(world, root, form, coreapi.Lines{Command: record, Applies: line, Who: cmd.CommandPath()}, run, s.build.Version)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	s.sayProjectWiring(form.Wiring)
	return s.plan(ctx, planRun{cmd: cmd, change: change, next: line, ask: s.canAsk()})
}
