package coreapi

// gragas preset in a project: the project's .golangci.yml is written whole
// from the golangci-lint preset of the release its lock names, as held in the
// releases cache, and the project's own lint/project.yml, by the slot lines
// the preset carries (internal/slots). Nothing is fetched, and no file is
// added to the release: a release that holds no such preset is not ready.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/slots"
)

const (
	// LintPresetFile is the golangci-lint preset in a release, below its
	// rulebook's root.
	LintPresetFile = "presets/golangci-lint/.golangci.yml"
	// ProjectLintFile is the lint file the project owns, written by gragas
	// preset, below the folder that holds .gragas/.
	ProjectLintFile = ".golangci.yml"
	// ProjectLintOverrides is the project's overrides of the preset's slots,
	// below the folder that holds .gragas/.
	ProjectLintOverrides = "lint/project.yml"
	// lintTool names the file's tool in the answer.
	lintTool = "golangci-lint"
)

// NoLintPreset is a release that holds no golangci-lint preset to join: the
// command writes nothing, and the preset is not added to the bundle by it.
type NoLintPreset struct{ Release string }

func (e *NoLintPreset) Error() string {
	return fmt.Sprintf("release %s holds no %s, so no lint file can be made from it", e.Release, LintPresetFile)
}

// Unwrap is ErrNotReady: the project cannot go on until a release that holds the preset is pinned.
func (e *NoLintPreset) Unwrap() error { return ErrNotReady }

// ProjectPreset is the project's lint file as the release and the overrides
// make it, and how the tree stands against it.
type ProjectPreset struct {
	// Release is the version of the release read.
	Release string
	// Root is the project's repository root, and Path the file below it.
	Root model.Root
	Path string
	Data []byte
	// State is same, differs (also a file that is not there), as a preset file's.
	State PresetState
	// New is that the file is not there.
	New bool
	// First says where a file that differs first differs, and Slot the slot
	// that line lies in, "" for none.
	First, Slot string
}

// ReadProjectPreset joins the held release's preset with the project's
// overrides and compares the result with the file in the tree.
func ReadProjectPreset(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (ProjectPreset, error) {
	if err := ctx.Err(); err != nil {
		return ProjectPreset{}, err
	}
	l, err := loadAtLock(ctx, p, start, pinFile, ask)
	if err != nil {
		return ProjectPreset{}, err
	}
	base, err := p.Tree.Read(l.Rulebook, LintPresetFile)
	if errors.Is(err, fs.ErrNotExist) {
		return ProjectPreset{}, &NoLintPreset{Release: l.Pin.Version}
	}
	if err != nil {
		return ProjectPreset{}, fmt.Errorf("read %s of release %s: %w", LintPresetFile, l.Pin.Version, err)
	}
	overrides := path.Join(l.Folder, ProjectLintOverrides)
	project, err := p.Tree.Read(l.Root, overrides)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		project = []byte("{}\n") // a project that overrides nothing
	case err != nil:
		return ProjectPreset{}, fmt.Errorf("read %s: %w", overrides, err)
	}
	joined, err := slots.Join(base, project, slots.Options{
		Mark: slots.Mark, BaseName: "release " + l.Pin.Version + " " + LintPresetFile, ProjectName: overrides,
	})
	if err != nil {
		return ProjectPreset{}, &LintJoinError{Err: err}
	}
	out := ProjectPreset{Release: l.Pin.Version, Root: l.Root, Path: path.Join(l.Folder, ProjectLintFile), Data: joined.Text, State: PresetSame}
	have, err := p.Tree.Read(l.Root, out.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		out.State, out.New, out.First = PresetDiffers, true, "it is not there"
	case err != nil:
		return ProjectPreset{}, fmt.Errorf("read %s: %w", out.Path, err)
	case !bytes.Equal(have, joined.Text):
		out.State = PresetDiffers
		n, first := firstDifferenceAt(have, joined.Text, "the release and "+ProjectLintOverrides+" make")
		out.First = first
		out.Slot = joined.In(n)
		if out.Slot != "" {
			out.First += "; it lies in slot " + out.Slot
		} else {
			out.First += "; it lies outside every slot"
		}
	}
	return out, nil
}

// ProjectPresetReport is the answer of gragas preset --check in a project, the
// report of a rulebook's with the one file.
func ProjectPresetReport(m ProjectPreset) PresetReport {
	return PresetReport{Compared: 1, Files: []PresetFileState{{Path: m.Path, Tool: lintTool, State: m.State, First: m.First}}}
}

// PresetProject is the change that writes the project's lint file: the dry run
// says whether it is new or differs, and --apply writes it through the one
// write path. A file that is what the release and the overrides make is not
// written again.
func PresetProject(ctx context.Context, p port.Ports, ask model.ChangeAsk, start, pinFile string, pask ProjectAsk) (*Change, *model.Refusal, error) {
	first, err := ReadProjectPreset(ctx, p, start, pinFile, pask)
	if err != nil {
		return nil, nil, err
	}
	var cur ProjectPreset
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run,
		Scope: []string{first.Path},
		Plan: func(ctx context.Context) (model.Plan, error) {
			m, err := ReadProjectPreset(ctx, p, start, pinFile, pask)
			if err != nil {
				return model.Plan{}, err
			}
			cur = m
			plan := model.Plan{Command: ask.Command}
			line := m.Path + ": nothing to write: it is what the release and " + ProjectLintOverrides + " make"
			have, err := p.Tree.Read(m.Root, m.Path)
			in := model.Input{Path: m.Path}
			if err == nil {
				in.Digest = apply.DigestBytes(have)
			}
			plan.Inputs = []model.Input{in}
			if m.State == PresetDiffers {
				line = m.Path + ": differs"
				if m.New {
					line = m.Path + ": new"
				}
				plan.Delta.Changes = []model.Change{{Entity: "file:" + m.Path, Field: "content", After: "the lint file of release " + m.Release}}
			}
			plan.Sections = []model.Section{{Title: "Lint file", Lines: []string{line}}}
			return plan, nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			if cur.State != PresetDiffers {
				return nil, nil
			}
			var before model.Digest
			if have, err := p.Tree.Read(cur.Root, cur.Path); err == nil {
				before = apply.DigestBytes(have)
			}
			return []model.Target{{Path: cur.Path, Before: before, Data: cur.Data}}, nil
		},
	}
	return NewChange(p, first.Root, spec), nil, nil
}

// LintJoinError is a release's preset and a project's overrides that do not
// fit (a slot never ended, text for a slot the preset lacks): nothing is
// written. It is ErrNotReady, and the error names the file to mend.
type LintJoinError struct{ Err error }

func (e *LintJoinError) Error() string { return e.Err.Error() }

// Unwrap is the cause, and ErrNotReady.
func (e *LintJoinError) Unwrap() []error { return []error{ErrNotReady, e.Err} }
