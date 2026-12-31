package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/rendered"
)

// ErrSettingsInputMissing is what the error of a preset's inputs matches when a
// plugin's manifest names an input and the rulebook has no such file: the tool
// is named in the error, and nothing is generated.
var ErrSettingsInputMissing = errors.New("the plugin's manifest names a preset input and the rulebook has none")

// ErrNoPresets is what a render of the rulebook's presets answers when no tool
// has a preset file to write: the book binds nothing a preset holds. It is the
// compare's ErrNoFile, so a check over no file is not ready and never green.
var ErrNoPresets = rendered.ErrNoFile

// Preset is the change that writes every tool's preset file of the rulebook at
// ask.Root from its bindings: the dry run lists each file that is new or
// differs, and --apply writes them through the one write path. The rulebook's
// own preset is written again on every run, save a copy-once file whose mark
// its owner removed (owned). A file gragas wrote that the book no longer makes
// is removed (planUnbuilt).
func Preset(ctx context.Context, p port.Ports, ask model.ChangeAsk) (*Change, *model.Refusal, error) {
	return PresetWithLists(ctx, p, ask, PresetReport{})
}

// PresetWithLists is Preset that writes too the upstream lists ReadUpstreamLists
// read into rep. It may write where a rulebook's presets and its lists lie
// (presetScope), whatever the plan names. A list saved after rep was read ends
// an applied run refused (planLists), and a names list that cannot be read ends
// it before a plan.
func PresetWithLists(ctx context.Context, p port.Ports, ask model.ChangeAsk, rep PresetReport) (*Change, *model.Refusal, error) {
	mask, err := planWords(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	plan := func(ctx context.Context, again string) (presetPlanned, error) {
		m, err := presetPlan(ctx, p, ask.Root, mask)
		if err != nil {
			return m, err
		}
		return m, rep.planLists(p, ask.Root, mask, again, &m)
	}
	// the history file is in the change's scope only where a line is owed
	var who string
	if len(rep.history) > 0 {
		if who, err = recorded(ask.Who); err != nil {
			return nil, nil, err
		}
	}
	first, err := plan(ctx, "")
	if err != nil {
		return nil, nil, err
	}
	var cur presetPlanned
	var c *Change
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run,
		Scope: presetScope(first.dir),
		Plan: func(ctx context.Context) (model.Plan, error) {
			again := ""
			if c.applying {
				again = ask.Applies
			}
			m, err := plan(ctx, again)
			if err != nil {
				return model.Plan{}, err
			}
			cur = m
			out := model.Plan{Command: ask.Command, Delta: m.delta, Sections: m.sections, Inputs: m.inputs}
			if len(rep.history) > 0 {
				out.Yes = &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: ask.Command}
			}
			return out, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return cur.targets, nil },
	}
	if len(rep.history) > 0 {
		spec.Scope = append(spec.Scope, rep.historyFile)
		spec.Record = func(y model.Yes) (model.Target, error) {
			return format.YesRecord(p.Tree, p.Schema, ask.Root, rep.historyFile, rep.history[0], rep.history[1:]...)(y)
		}
	}
	c = NewChange(p, ask.Root, spec)
	// an applied run names each file it wrote, on the screen as in --json, and
	// says of one that was there that it differed
	c.closing = func() (string, string) { return strings.Join(eachSaid(cur.wrote, mask), "; "), "" }
	// a run that shows no plan still says what the lists did, a kept one too
	c.notes = func() []string { return eachSaid(rep.listNotes, mask) }
	return c, nil, nil
}

// presetScope is where gragas preset may write or remove a file in a rulebook
// whose rulebook.json lies in the folder dir: below the folder of a tool in
// presets/, never in presets/ itself, and the upstream list of a tool.
func presetScope(dir string) []string {
	return []string{path.Join(presetsDir, "*", "**", "*"), path.Join(dir, contract.UpstreamFile("*"))}
}

// presetPlanned is what a read of the tree decides: the targets to write, the
// delta and the sections that say so, and the inputs read.
type presetPlanned struct {
	// dir is the folder of rulebook.json below the root, "" for the root
	dir      string
	targets  []model.Target
	delta    model.Delta
	sections []model.Section
	inputs   []model.Input
	// wrote is what an applied run says of each file it writes
	wrote []project.Said
}

func presetPlan(ctx context.Context, p port.Ports, root model.Root, mask func(string) string) (presetPlanned, error) {
	made, err := presetFiles(ctx, p, root)
	if err != nil {
		return presetPlanned{}, err
	}
	out := presetPlanned{dir: made.dir}
	files, lines := made.toWrite()
	for _, f := range files {
		have, err := p.Tree.Read(root, f.Path)
		in := model.Input{Path: f.Path}
		switch {
		case err == nil:
			in.Digest = apply.DigestBytes(have)
			if f.owned(have) || bytes.Equal(have, f.Data) {
				out.inputs = append(out.inputs, in)
				continue
			}
			lines = append(lines, ofFile("", f.Path, ": differs"))
			out.wrote = append(out.wrote, ofFile("wrote ", f.Path, ", which differed"))
		case errors.Is(err, fs.ErrNotExist):
			lines = append(lines, ofFile("", f.Path, ": new"))
			out.wrote = append(out.wrote, ofFile("wrote ", f.Path, ", which is new"))
		default:
			return presetPlanned{}, fmt.Errorf("%s could not be read: %w", f.Path, err)
		}
		out.inputs = append(out.inputs, in)
		out.targets = append(out.targets, model.Target{Path: f.Path, Before: in.Digest, Data: f.Data})
		out.delta.Changes = append(out.delta.Changes, model.Change{Entity: "file:" + f.Path, Field: "content", After: "the preset of " + f.Tool})
	}
	unbuilt, err := made.planUnbuilt(p, root, &out)
	if err != nil {
		return presetPlanned{}, err
	}
	lines = append(lines, unbuilt...)
	if len(lines) == 0 {
		lines = []project.Said{func(func(string) string) string { return "nothing to write: every preset file is what the book makes" }}
	}
	out.sections = inBothForms(mask, func(say func(string) string) []model.Section {
		s := []model.Section{{Title: "Preset files", Lines: eachSaid(lines, say)}}
		if len(made.notes) > 0 {
			s = append(s, model.Section{Title: "Notes", Lines: eachSaid(made.notes, say)})
		}
		return s
	})
	return out, nil
}

// PresetCheck compares each file the book makes with the tree and answers each
// as same or differs, writing nothing. A copy a project owns that is there is
// not compared and not counted, and is named by its path in Owned: a copy-once
// file whose mark the project removed, whatever it holds (a file never
// compared is not one of the files compared). A copy that carries the mark is
// held byte for byte, whatever the manifest's extends says. The tools of hand_written_presets are named and not compared. A book
// that makes no file is ErrNoPresets: the check has nothing to compare and
// says so, never green.
func PresetCheck(ctx context.Context, p port.Ports, root model.Root) (PresetReport, error) {
	if err := ctx.Err(); err != nil {
		return PresetReport{}, err
	}
	made, err := presetFiles(ctx, p, root)
	if err != nil {
		return PresetReport{}, err
	}
	return compareMade(p, root, made)
}

// comparePresets is PresetCheck over the files made: each compared with the
// tree, the copies a project owns named and not counted.
func comparePresets(p port.Ports, root model.Root, made presetsMade) (PresetReport, error) {
	by := map[string]PresetFile{}
	have := map[string][]byte{}
	owned := map[string]bool{}
	var rf []rendered.File
	for _, f := range made.files {
		by[f.Path] = f
		rf = append(rf, rendered.File{Path: f.Path, Data: f.Data})
	}
	differ, err := rendered.Compare(rf, func(rel string) ([]byte, error) {
		b, err := p.Tree.Read(root, rel)
		if err != nil {
			return b, err
		}
		have[rel] = b
		if by[rel].owned(b) {
			// the project's: answered as the book's bytes so the compare
			// passes it by, and named below, not counted
			owned[rel] = true
			return by[rel].Data, nil
		}
		return b, nil
	})
	if err != nil {
		return PresetReport{}, fmt.Errorf("compare the files: %w", err)
	}
	// files is never null under --json, though every file be the project's
	out := PresetReport{Files: []PresetFileState{}, HandWritten: made.handWritten}
	for _, f := range made.files {
		if owned[f.Path] {
			out.Owned = append(out.Owned, f.Path)
			continue
		}
		st, first := PresetFileState{Path: f.Path, Tool: f.Tool, State: PresetSame}, project.Said(nil)
		if slices.Contains(differ, f.Path) {
			st.State, first = PresetDiffers, inWords("it is not there")
			if b, ok := have[f.Path]; ok {
				first = firstDifference(b, f.Data, inWords("the book makes"))
			}
		}
		out.add(st, first)
	}
	return out, nil
}
