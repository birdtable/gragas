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
	start, err := c.Flags().GetString("start-upstream")
	if err != nil {
		return s.die("read --start-upstream: %v", err)
	}
	// judged here, for the lists are read before the change is planned
	argv, _ := ruleArgv(c, nil)
	if code, ok := s.noAddressTyped(c, argv); !ok {
		return code
	}
	if here, err := k.HoldsRulebook(ctx); err == nil && !here {
		if pinned, err := k.HoldsPin(ctx); err == nil && pinned {
			if start != "" {
				return s.end(ending{word: model.Refused, what: "--start-upstream is for a rulebook: a project has no upstream list", next: "gragas preset"})
			}
			return s.presetProject(ctx, c, check)
		}
	}
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	if err := s.askCompilerForBook(root); err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	rep, err := coreapi.PresetCheck(ctx, s.p.World, root)
	// a book that makes no preset file can still have a list to write
	if err != nil && (!errors.Is(err, coreapi.ErrNoPresets) || start == "") {
		return s.presetNotReady(err)
	}
	if err := coreapi.ReadUpstreamLists(ctx, s.p.World, root, s.listReads(string(root)), start, &rep); err != nil {
		return s.presetNotReady(err)
	}
	shown, _, err := coreapi.MaskPreset(s.p.World.Owned, s.p.Config.NamesFile, rep, "")
	if err != nil {
		return s.presetNotReady(err)
	}
	s.data = shown
	if check {
		return s.presetChecked(shown, "what the rulebook makes")
	}
	return s.presetWritten(ctx, c, shown, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		return coreapi.PresetWithLists(ctx, w, ask, rep)
	})
}

// presetWritten runs the change that writes the preset files of rep, the report
// as the names list lets it be shown, and says in the run's document which it
// wrote. The document is made after the run ends: only a run that ended done
// wrote its files.
func (s *session) presetWritten(ctx context.Context, c *cobra.Command, rep coreapi.PresetReport, change func(port.Ports, model.ChangeAsk) (*coreapi.Change, *model.Refusal, error)) int {
	s.applied = applyGiven(c)
	code := s.ruleChange(ctx, c, nil, change)
	if s.applied && code == exit.Done {
		for i, f := range rep.Files {
			if f.State == coreapi.PresetDiffers && !f.Kept() {
				rep.Files[i].State = coreapi.PresetWritten
			}
		}
		if held, ok := s.data.(coreapi.PresetReport); ok {
			rep.Lines = held.Lines
		}
		s.data = rep
	}
	return code
}

// presetChecked ends a --check: done with the count when every file is than,
// what it is held to in words, otherwise findings, each differing file named with where it
// first differs. Each tool of hand_written_presets is named as hand-written,
// and each file the project owns as the project's, for neither is compared
// nor counted.
func (s *session) presetChecked(rep coreapi.PresetReport, than string) int {
	var lead []model.Block
	for _, note := range rep.Notes {
		lead = append(lead, model.Note{Text: note})
	}
	for _, tool := range rep.HandWritten {
		lead = append(lead, model.Note{Text: tool + ": hand-written (hand_written_presets), so not compared"})
	}
	for _, path := range rep.Owned {
		lead = append(lead, model.Note{Text: path + ": the project's (its mark removed), so not compared"})
	}
	n, unwanted, kept := 0, 0, 0
	for _, f := range rep.Files {
		if f.Kept() {
			kept++
		}
		switch f.State {
		case coreapi.PresetDiffers:
			n++
			lead = append(lead, model.Note{Text: f.Path + ": differs from " + than + ": " + f.First})
		case coreapi.PresetDropped:
			n++
			lead = append(lead, model.Note{Text: f.Path + ": " + f.First})
		case coreapi.PresetUnwanted:
			unwanted++
			lead = append(lead, model.Note{Text: f.Path + ": " + f.First})
		case coreapi.PresetSame, coreapi.PresetWritten:
		}
	}
	if rep.NoneKept {
		return s.reported(noneKeptEnding(n, unwanted, kept, rep.Compared-unwanted), lead...)
	}
	if n == 0 {
		return s.reported(ending{word: model.Done, what: fmt.Sprintf("%s compared, none differs", model.Plural(rep.Compared, "preset file"))}, lead...)
	}
	next := "gragas preset --apply"
	if kept == n {
		next = "change each binding named above, then " + next
	}
	return s.reported(ending{word: model.Findings, what: fmt.Sprintf("%d of %s differ", n, model.Plural(rep.Compared, "preset file")), next: next}, lead...)
}

// noneKeptEnding is how a --check ends in a rulebook that keeps no generated
// preset: unwanted of them lie in the tree, and differ of the lists files of
// the upstream lists, the only ones compared, differ.
func noneKeptEnding(differ, unwanted, kept, lists int) ending {
	end := ending{word: model.Done, what: "this rulebook keeps no generated preset"}
	if unwanted > 0 {
		end = ending{word: model.Findings, what: fmt.Sprintf("%s, and %d in the tree", end.what, unwanted), next: "take out each file named"}
	}
	switch {
	case differ > 0:
		end.word, end.next = model.Findings, "gragas preset --apply"
		if kept == differ {
			end.next = "change each binding named above, then " + end.next
		}
		if unwanted > 0 {
			end.next = "take out each file named, then " + end.next
		}
		end.what += fmt.Sprintf("; %d of %s of the upstream lists differ", differ, model.Plural(lists, "file"))
	case lists > 0:
		end.what += fmt.Sprintf("; %s of the upstream lists compared, none differs", model.Plural(lists, "file"))
	}
	return end
}

// presetNotReady ends a run whose presets cannot be made: not ready for a
// folder with no rulebook, findings, a missing settings input or no file to
// compare, failed for any other.
func (s *session) presetNotReady(err error) int {
	var findings *coreapi.FindingsError
	var stop *model.PresetStop
	next, byPlugin := coreapi.PluginNext(err)
	switch {
	case byPlugin:
		return s.end(ending{word: model.NotReady, what: err.Error(), next: next, prose: coreapi.PluginProse(err)})
	case errors.As(err, &stop):
		return s.end(ending{word: stop.Word, what: stop.Why, next: stop.Next, prose: stop.Advice})
	case errors.Is(err, coreapi.ErrOldForm):
		return s.end(endingOf(kit.OldForm(err)))
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return s.end(ending{word: model.NotReady, what: err.Error() + ". preset writes a rulebook's presets", next: "gragas init"})
	case errors.Is(err, coreapi.ErrNoPlugin):
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: "gragas plugin add <folder>"})
	case errors.As(err, &findings):
		return s.end(ending{word: model.NotReady, what: err.Error(), next: "gragas validate"})
	case errors.Is(err, coreapi.ErrNoPresets):
		return s.end(ending{word: model.NotReady, what: "the rulebook makes no preset file, so there is nothing to compare: no rule has a binding", next: "gragas validate"})
	case coreapi.IsOpenRecord(err):
		return s.end(ending{word: coreapi.OpenWord(err), what: coreapi.Reason(err), next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrSettingsInputMissing), errors.Is(err, coreapi.ErrNotReady):
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: "gragas validate"})
	}
	return s.end(ending{word: model.Failed, what: "the presets could not be made: " + err.Error(), steps: model.StepsOf(err)})
}

// presetProject is preset in a project: the files the lock's release places
// there, written on --apply, compared under --check.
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
	pask.Fresh = freshGiven(c)
	if err := s.askCompiler(); err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	rep, version, err := coreapi.ProjectPresetCheck(ctx, world, string(here), pinPath, pask)
	if err != nil {
		return s.presetNotReady(err)
	}
	shown, version, err := coreapi.MaskPreset(world.Owned, pask.NamesFile, rep, version)
	if err != nil {
		return s.presetNotReady(err)
	}
	s.data = shown
	if check {
		return s.presetChecked(shown, "what release "+version+" places")
	}
	return s.presetWritten(ctx, c, shown, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "preset")
		if err != nil {
			return nil, nil, err
		}
		return coreapi.PresetProject(ctx, w, ask, string(here), pinPath, pask)
	})
}

// listReads is auditPlugins journalled for preset.
func (s *session) listReads(dir string) coreapi.AuditPlugins {
	reads := s.auditPlugins(dir)
	reads.Command = "preset"
	return reads
}
