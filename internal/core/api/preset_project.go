package coreapi

// gragas preset in a project: the project's lint file is written whole
// from the lint preset the release its lock names makes, rendered in
// memory from the release as the releases cache holds it (the render a
// rulebook's gragas preset runs), and the project's own lint/project.yml, by
// the slot lines the preset carries (internal/slots). Nothing is fetched and
// nothing is added to the release: one that makes no such preset is not ready.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/slots"
)

const (
	// ProjectLintOverrides is the project's overrides of the preset's slots,
	// below the folder that holds .gragas/.
	ProjectLintOverrides = "lint/project.yml"
)

// NoLintPreset is a release that holds no preset for a project to extend: the
// command writes nothing, and the preset is not added to the bundle by it.
type NoLintPreset struct{ Release string }

func (e *NoLintPreset) Error() string {
	return fmt.Sprintf("release %s makes no lint preset for a project: no rule of it binds an entry of a tool whose installed plugin writes a preset a project extends", e.Release)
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
	// Tool is the tool whose plugin made the preset.
	Tool string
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
	base, err := lintRender(ctx, p, l, ask)
	if err != nil {
		return ProjectPreset{}, err
	}
	return projectPresetOf(p, l, base, ask.Files)
}

// presetBaseName is the one name the project's lint file takes, the base name
// of the path the plugin gives, or a refusal: a path with no name, or a name
// that is one of the engine's own project files (the overrides, the pin, the
// lock, the waivers, the baselines, the state, the manifest), which a preset
// never takes the place of. It is ErrNotReady, and says why.
func presetBaseName(l project.Loaded, at string, files ProjectNames) (string, error) {
	name := path.Base(at)
	if at == "" || name == "." || name == ".." || name == "/" {
		return "", fmt.Errorf("%w: the lint preset of release %s names no file (its path is %q)", ErrNotReady, l.Pin.Version, at)
	}
	// the two folders the engine keeps beside the preset's own: a write there
	// meets a folder, so it is refused here, with the reason, and not as a failure
	if slices.Contains([]string{path.Dir(ProjectLintOverrides), ".gragas"}, name) {
		return "", fmt.Errorf("%w: the lint preset of release %s is named %s, the name of the project's own folder, and is not written over it", ErrNotReady, l.Pin.Version, name)
	}
	for _, own := range []string{ProjectLintOverrides, l.PinPath, files.Lock, files.Waivers, files.Baselines, files.State, files.Manifest} {
		if own != "" && path.Base(own) == name {
			return "", fmt.Errorf("%w: the lint preset of release %s is named %s, the name of the project's own file %s, and is not written over it", ErrNotReady, l.Pin.Version, name, own)
		}
	}
	return name, nil
}

// projectPresetOf joins base, the release's preset, with the project's
// overrides and compares the result with the file in the tree. files names the
// engine's own project files, which the preset's name is never one of.
func projectPresetOf(p port.Ports, l project.Loaded, base renderedLint, files ProjectNames) (ProjectPreset, error) {
	name, err := presetBaseName(l, base.Path, files)
	if err != nil {
		return ProjectPreset{}, err
	}
	overrides := path.Join(l.Folder, ProjectLintOverrides)
	project, err := p.Tree.Read(l.Root, overrides)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		project = []byte("{}\n") // a project that overrides nothing
	case err != nil:
		return ProjectPreset{}, fmt.Errorf("read %s: %w", overrides, err)
	}
	joined, err := slots.Join(base.Data, project, slots.Options{
		Mark: slots.Mark, BaseName: "the lint preset of release " + l.Pin.Version, ProjectName: overrides,
	})
	if err != nil {
		return ProjectPreset{}, &LintJoinError{Err: err}
	}
	out := ProjectPreset{Release: l.Pin.Version, Root: l.Root, Tool: base.Tool, Path: path.Join(l.Folder, name), Data: joined.Text, State: PresetSame}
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
	return PresetReport{Compared: 1, Files: []PresetFileState{{Path: m.Path, Tool: m.Tool, State: m.State, First: m.First}}}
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

// renderedLint is the preset a project extends: its text, the path its plugin
// gives it, and the tool that made it.
type renderedLint struct {
	Data       []byte
	Path, Tool string
}

// lintRender is the preset the held release makes for a project to extend, the
// render gragas preset runs in a rulebook (the plugin's Preset over the
// bindings that ship, with the inputs of the release's presets folder), in
// memory: nothing is written and nothing is fetched. The file is the one a
// plugin that extends makes (the copy is the engine's to write again), by the
// path the plugin gives. A release none of whose plugins write one is
// NoLintPreset, and more than one is refused: the project's overrides name
// the slots of one file.
func lintRender(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (_ renderedLint, err error) {
	book, err := bookAtLock(ctx, p, l, ask)
	if err != nil {
		return renderedLint{}, err
	}
	served, err := presetPlugins(ctx, p, l.Rulebook, book.Identity.Tested)
	if err != nil {
		return renderedLint{}, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			err = cerr
		}
	}()
	chain, err := presetChain(ctx, p, l.Rulebook, book)
	if err != nil {
		return renderedLint{}, err
	}
	if err := settledIn(l.Pin.Version, chain, served); err != nil {
		return renderedLint{}, err
	}
	gen, err := generatePresets(ctx, p, l.Rulebook, book, chain, served)
	if err != nil {
		return renderedLint{}, err
	}
	var out []renderedLint
	for _, f := range gen.Files {
		if !f.CopyOnce {
			out = append(out, renderedLint{Data: f.File.Data, Path: f.File.Path, Tool: f.Tool})
		}
	}
	return soleLint(l.Pin.Version, out)
}

// settledIn refuses the render of a release, "" for a book read whole, whose
// chain has an open conflict on a tool of served. A release's bundle says a
// decision for display only and not whose binding it names, so what the
// release's own presets hold of the entry cannot be told from it, and a preset
// that drops the entry or picks a side is never written.
func settledIn(version string, chain model.Chain, served map[string]port.Plugin) error {
	for _, c := range chain.Conflicts {
		if _, ok := served[c.Entry.Tool]; ok && version != "" && c.Open() {
			return fmt.Errorf("%w: %s, and the bundle of release %s does not say which of them ships, so no preset is made from it", ErrNotReady, link.ConflictLine(c), version)
		}
	}
	return nil
}

// soleLint is the one preset out holds: none is NoLintPreset, and more than
// one is refused, since the project's overrides name the slots of one file.
func soleLint(release string, out []renderedLint) (renderedLint, error) {
	switch len(out) {
	case 0:
		return renderedLint{}, &NoLintPreset{Release: release}
	case 1:
		return out[0], nil
	}
	return renderedLint{}, fmt.Errorf("%w: release %s makes %d presets a project extends, and lint/project.yml names the slots of one", ErrNotReady, release, len(out))
}
