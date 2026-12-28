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

// seeOtherTags says which kinds, and which tags of other dimensions than the
// part's, the tracked files show, names hidden.
func (s *session) seeOtherTags(ctx context.Context, c coreapi.ProjectChoices) {
	root, ok := s.folder()
	if !ok {
		return
	}
	say, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		return // the run ends not ready on the same list, and says why
	}
	for _, line := range coreapi.SeeOtherTags(ctx, root, func() (port.History, error) { return s.p.History(dryRun) }, s.p.World.Dependencies, c, say) {
		s.sayReport(line)
	}
}

// planParts is the plan of a project form, or its refusal: a proposal is a
// person's to take, so where nobody was asked it is planned and not applied.
func (s *session) planParts(ctx context.Context, pr planRun, parts []string) int {
	if s.proposed != nil && s.applied {
		s.sayBelow()
		return s.usage("no --parts was named and nobody can be asked: the tracked files propose "+strings.Join(parts, ", ")+"; apply with --parts", pr.next)
	}
	return s.plan(ctx, pr)
}

// proposeParts is the parts of a form that names none where nobody can be
// asked: those the files show, with the ones always on, nil where the files
// show none or the release cannot be read, which refusedForm then says.
func (s *session) proposeParts(ctx context.Context, f initFlags, read readChoices) []string {
	got, err := read(f, f.kinds)
	if err != nil {
		s.releaseUnread = err
		return nil
	}
	choices, seen := s.seeParts(ctx, got)
	if len(seen) == 0 {
		return nil
	}
	s.proposed = seen
	parts := coreapi.TickedParts(choices)
	s.sayReport("the parts proposed: " + strings.Join(parts, ", ") + "; --parts decides")
	return parts
}

// refusedForm ends the run on a form that does not hold. Where the release
// could not be read for the parts to propose, and the answers that name it hold,
// that reason is said and no --parts is asked for.
func (s *session) refusedForm(cmd *cobra.Command, refused error, release func() error) int {
	if s.releaseUnread == nil || release() != nil {
		return s.usage(refused.Error(), helpLine(cmd))
	}
	if code, ended := s.olderBuild(s.releaseUnread); ended {
		return code
	}
	return s.usage("no part is proposed for --parts, as the release could not be read: "+s.releaseUnread.Error(), helpLine(cmd))
}
