package root

// The parts init proposes from the tracked files, said part by part: ticked in
// the picker, and where there is nobody to ask, named in the plan's line to
// apply. A person says yes to them either way.

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// seeParts says what the tracked files show of the release's parts, and
// answers the picker's choices with those ticked and, where a part was seen,
// the lines said with names hidden.
func (s *session) seeParts(ctx context.Context, c coreapi.ProjectChoices) ([]model.LayerChoice, []string) {
	root, ok := s.folder()
	if !ok {
		return c.Layers, nil
	}
	// where the list cannot be read, nothing is said and nothing is proposed
	say, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		return c.Layers, nil
	}
	choices, lines, found := coreapi.SeeParts(ctx, root, func() (port.History, error) { return s.p.History(dryRun) }, s.p.World.Dependencies, c, say)
	for i, line := range lines {
		lines[i] = say(line)
		s.sayReport(line)
	}
	if !found {
		return choices, nil
	}
	return choices, lines
}

// seeOtherTags says which tags of other dimensions than the part's the tracked
// files show, names hidden, and answers them with the lines said.
func (s *session) seeOtherTags(ctx context.Context, c coreapi.ProjectChoices) (tags, lines []string) {
	root, ok := s.folder()
	if !ok {
		return nil, nil
	}
	say, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		return nil, nil // the run ends not ready on the same list, and says why
	}
	tags, lines = coreapi.SeeOtherTags(ctx, root, func() (port.History, error) { return s.p.History(dryRun) }, s.p.World.Dependencies, c, say)
	for _, line := range lines {
		s.sayReport(line)
	}
	return tags, lines
}

// planParts is the plan of a project form, or its refusal: a proposal is a
// person's to take, so where nobody was asked it is planned and not applied.
func (s *session) planParts(ctx context.Context, pr planRun, tags []string) int {
	if s.proposed != nil && s.applied {
		s.sayBelow()
		return s.usage("no --tags was named and nobody can be asked: the tracked files propose "+strings.Join(tags, ",")+"; apply with --tags "+strings.Join(tags, ","), pr.next)
	}
	return s.plan(ctx, pr)
}

// proposeTags is the tags of a form that names none where nobody can be asked:
// the parts the files show, with the ones always on, and every other tag they
// show, nil where they show no part or the release cannot be read, which
// refusedForm then says.
func (s *session) proposeTags(ctx context.Context, f *initFlags, read readChoices) []string {
	got, err := read(*f, f.kinds)
	if err != nil {
		s.releaseUnread = err
		return nil
	}
	choices, seen := s.seeParts(ctx, got)
	var others, otherLines []string
	if len(f.kinds) == 0 && len(f.others) == 0 {
		others, otherLines = s.seeOtherTags(ctx, got)
	}
	if len(seen) == 0 && len(others) == 0 {
		return nil
	}
	s.proposed = append(append([]string{}, seen...), otherLines...) // not nil: planParts applies no proposal
	f.parts = coreapi.TickedParts(choices)
	f.takeTags(others)
	tags := f.allTags()
	s.sayReport("the tags proposed: " + strings.Join(tags, ", ") + "; --tags decides")
	return tags
}

// refusedForm ends the run on a form that does not hold. Where the release
// could not be read for the parts to propose, and the answers that name it hold,
// that reason is said and no --tags is asked for.
func (s *session) refusedForm(cmd *cobra.Command, refused error, release func() error) int {
	if s.releaseUnread == nil || release() != nil {
		return s.usage(refused.Error(), helpLine(cmd))
	}
	if code, ended := s.olderBuild(s.releaseUnread); ended {
		return code
	}
	return s.usage("no part is proposed for --tags, as the release could not be read: "+s.releaseUnread.Error(), helpLine(cmd))
}
