package root

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Preset writes every tool's preset file from the rulebook's bindings, or, with
// check, says which differ from what would be written and writes nothing. The
// words live in internal/cli/cmd/preset.
func (k kitSession) Preset(ctx context.Context, cmd kit.Cmd, check bool) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the preset command was run with %T, not a cobra command", cmd)
	}
	if here, err := k.HoldsRulebook(ctx); err == nil && !here {
		if pinned, err := k.HoldsPin(ctx); err == nil && pinned {
			return s.presetProject(ctx, c, check)
		}
	}
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	rep, err := coreapi.PresetCheck(ctx, s.p.World, root)
	if err != nil {
		return s.presetNotReady(err)
	}
	s.data = rep
	if check {
		return s.presetChecked(rep)
	}
	s.applied = applyGiven(c)
	code := s.ruleChange(ctx, c, nil, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		return coreapi.Preset(ctx, w, ask)
	})
	if s.applied && code == exit.Done {
		// the document is made after the run ends: only a run that ended done
		// wrote its files
		for i, f := range rep.Files {
			if f.State == coreapi.PresetDiffers {
				rep.Files[i].State = coreapi.PresetWritten
			}
		}
		s.data = rep
	}
	return code
}

// presetChecked ends a --check: done with the count when every file is what the
// book makes, otherwise findings, each differing file named with where it
// first differs. Each tool of hand_written_presets is named as hand-written,
// and each file the project owns as the project's, for neither is compared
// nor counted.
func (s *session) presetChecked(rep coreapi.PresetReport) int {
	var lead []model.Block
	for _, tool := range rep.HandWritten {
		lead = append(lead, model.Note{Text: tool + ": hand-written (hand_written_presets), so not compared"})
	}
	for _, path := range rep.Owned {
		lead = append(lead, model.Note{Text: path + ": the project's (its mark removed), so not compared"})
	}
	n := 0
	for _, f := range rep.Files {
		if f.State == coreapi.PresetDiffers {
			n++
			lead = append(lead, model.Note{Text: f.Path + ": differs from what the rulebook makes: " + f.First})
		}
	}
	if n == 0 {
		return s.end(ending{word: model.Done, what: fmt.Sprintf("%s compared, none differs", model.Plural(rep.Compared, "preset file"))}, lead...)
	}
	return s.end(ending{word: model.Findings, what: fmt.Sprintf("%d of %s differ", n, model.Plural(rep.Compared, "preset file")), next: "gragas preset --apply"}, lead...)
}

// presetNotReady ends a run whose presets cannot be made: not ready for a
// folder with no rulebook, findings, a missing settings input or no file to
// compare, failed for any other.
func (s *session) presetNotReady(err error) int {
	var findings *coreapi.FindingsError
	var noPreset *coreapi.NoLintPreset
	var joinErr *coreapi.LintJoinError
	var unapproved *coreapi.UnapprovedPlugin
	switch {
	case errors.As(err, &unapproved):
		return s.end(ending{word: model.NotReady, what: err.Error(), next: "gragas plugin approve " + unapproved.Ref.Name + "@" + unapproved.Ref.Version})
	case errors.As(err, &noPreset):
		return s.end(ending{word: model.NotReady, what: err.Error() + ": pin a release that makes it, or install the plugin that does", next: "gragas plugin add <folder>"})
	case errors.As(err, &joinErr):
		return s.end(ending{word: model.NotReady, what: err.Error(), next: "edit " + coreapi.ProjectLintOverrides + ", then run gragas preset"})
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return s.end(ending{word: model.NotReady, what: err.Error() + ". preset writes a rulebook's presets", next: "gragas init"})
	case errors.Is(err, coreapi.ErrNoPlugin):
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: "gragas plugin add <folder>"})
	case errors.As(err, &findings):
		return s.end(ending{word: model.NotReady, what: err.Error(), next: "gragas validate"})
	case errors.Is(err, coreapi.ErrNoPresets):
		return s.end(ending{word: model.NotReady, what: "the rulebook makes no preset file, so there is nothing to compare", next: "gragas bind"})
	case coreapi.IsOpenRecord(err):
		return s.end(ending{word: coreapi.OpenWord(err), what: coreapi.Reason(err), next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrSettingsInputMissing), errors.Is(err, coreapi.ErrNotReady):
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: "gragas validate"})
	}
	return s.end(ending{word: model.Failed, what: "the presets could not be made: " + err.Error(), steps: model.StepsOf(err)})
}

// presetProject is preset in a project: the lint file made from the lock's
// release and lint/project.yml, written on --apply, compared under --check.
func (s *session) presetProject(ctx context.Context, c *cobra.Command, check bool) int {
	k := kitSession{s}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	world, err := k.withRemote("preset")
	if err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	pask := k.projectAsk(string(here))
	m, err := coreapi.ReadProjectPreset(ctx, world, string(here), pinPath, pask)
	if err != nil {
		return s.presetNotReady(err)
	}
	rep := coreapi.ProjectPresetReport(m)
	s.data = rep
	if check {
		return s.presetProjectChecked(m)
	}
	s.applied = applyGiven(c)
	code := s.ruleChange(ctx, c, nil, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "preset")
		if err != nil {
			return nil, nil, err
		}
		return coreapi.PresetProject(ctx, w, ask, string(here), pinPath, pask)
	})
	if s.applied && code == exit.Done && m.State == coreapi.PresetDiffers {
		rep.Files[0].State = coreapi.PresetWritten
		s.data = rep
	}
	return code
}

// presetProjectChecked ends a --check in a project: done when the lint file is
// what the release and lint/project.yml make, otherwise findings naming the
// first line that differs and whether it lies inside a slot.
func (s *session) presetProjectChecked(m coreapi.ProjectPreset) int {
	if m.State != coreapi.PresetDiffers {
		return s.end(ending{word: model.Done, what: "1 preset file compared, none differs"})
	}
	note := model.Note{Text: m.Path + ": differs from what release " + m.Release + " and " + coreapi.ProjectLintOverrides + " make: " + m.First}
	return s.end(ending{word: model.Findings, what: "1 of 1 preset file differs", next: "gragas preset --apply"}, note)
}
