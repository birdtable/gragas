package coreapi

// The plan of init's project form: the files it would write and what they
// change, made from what was read of them before.

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// projectInitInputs reads the files init would write, for the plan's input
// set: the digest of each, the empty digest for one that is not there.
func projectInitInputs(tree port.Tree, root model.Root) ([]model.Input, error) {
	var out []model.Input
	for _, name := range projectInitFiles() {
		b, err := tree.Read(root, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			out = append(out, model.Input{Path: name})
		case err != nil:
			return nil, fmt.Errorf("%s could not be read: %w", name, err)
		default:
			out = append(out, model.Input{Path: name, Digest: apply.DigestBytes(b)})
		}
	}
	return out, nil
}

// digestIn is the digest file had when inputs were read, empty when it was not
// there.
func digestIn(inputs []model.Input, file string) model.Digest {
	i := slices.IndexFunc(inputs, func(in model.Input) bool { return in.Path == file })
	if i < 0 {
		return ""
	}
	return inputs[i].Digest
}

func projectSummary(f ProjectInit, file string) string {
	if file == projectPinPath {
		return "the rulebook followed: " + f.Rulebook + " " + f.Version
	}
	return f.stateHolds()
}

// projectOwn is the pin and the state file init writes, over what inputs read
// of them. A pin the form replaces is written only over the bytes read, one it
// keeps is not written, and a state file beside either stays as it is.
func projectOwn(f ProjectInit, inputs []model.Input) ([]model.Target, error) {
	var own []model.Target
	if !f.kept {
		pin, err := project.RenderPin(f.pin())
		if err != nil {
			return nil, fmt.Errorf("the pin this form would write is refused: %w", err)
		}
		own = []model.Target{{Path: projectPinPath, Data: pin}}
	}
	if f.replaced != nil {
		own[0].Before = digestIn(inputs, projectPinPath)
	}
	if (f.kept || f.replaced != nil) && digestIn(inputs, projectStatePath) != "" {
		return own, nil
	}
	var held model.ProjectState
	if f.list.next != nil {
		held = *f.list.next
	}
	held.Format = project.StateFormat
	state, err := project.RenderState(held)
	if err != nil {
		return nil, fmt.Errorf("init: the state file: %w", err)
	}
	return append(own, model.Target{Path: projectStatePath, Data: state}), nil
}

// projectPlan is the files, those the release places first and the lock last,
// and the plan for the release got. The harnesses of the lock was, and the
// files written through them, stay: init writes neither.
func projectPlan(f ProjectInit, got release.Fetched, own []model.Target, placed project.Placing, was model.LockRecord) ([]model.Target, model.Plan, error) {
	var files []model.LockFile
	var plugins []string
	for _, e := range got.List.Files {
		files = append(files, model.LockFile{Path: e.Path, Digest: digest.Prefix + e.Digest})
		if strings.HasPrefix(e.Path, "plugins/") && strings.HasSuffix(e.Path, ".wasm") {
			plugins = append(plugins, e.Path+" "+digest.Prefix+e.Digest)
		}
	}
	lock := model.LockRecord{
		Release: f.Rulebook, Version: f.Version, Commit: got.Commit, Fingerprint: f.ContentHash,
		Files: files, Tools: slices.Concat([]model.LockFile{}, placed.Tools), Plugins: slices.Concat([]model.LockPlugin{}, was.Plugins), Written: was.Written,
	}
	targets := slices.Concat(placed.Targets, own)
	pl := model.Plan{Delta: model.Delta{Changes: slices.Clone(placed.Changes)}}
	for _, t := range own {
		c := model.Change{Entity: "file:" + t.Path, Field: "content", After: projectSummary(f, t.Path)}
		if t.Path == projectPinPath && f.replaced != nil {
			c.Before = "the rulebook followed: " + f.replaced.Rulebook + " " + f.replaced.Version
		}
		pl.Delta.Changes = append(pl.Delta.Changes, c)
	}
	pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + lockPath(), Field: "content", After: "the release resolved, and the digest of each of its files"})
	data, err := project.WriteLockRecord(lock)
	if err != nil {
		return nil, model.Plan{}, fmt.Errorf("init: the lock: %w", err)
	}
	targets = append(targets, model.Target{Path: lockPath(), Data: data})
	pl.Sections = []model.Section{{Title: "what changes", Lines: []string{
		fmt.Sprintf("the project follows %s %s, fetched from %s and held to %s", f.Rulebook, f.Version, f.Source, f.ContentHash),
		"its parts are " + strings.Join(f.Parts, ", "),
	}}}
	if f.replaced != nil {
		// the true lines are raw, so the plan is one plan under every list;
		// the pin's line has a drawn form too, said before its source is cut
		at := len(pl.Sections[0].Lines)
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, replacedLines(f.replaced, nil)...)
		if f.say != nil {
			shown := make([]string, at+1)
			shown[at] = replacedLines(f.replaced, f.say)[0]
			pl.Sections[0].Shown = &model.Section{Lines: shown}
		}
	}
	if f.kept {
		made := lockPath()
		if len(own) > 0 {
			made = own[0].Path + " and " + made
		}
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, projectPinPath+" says so already and stays as it is: it has no lock, and this makes "+made+" beside it")
	}
	pl.Sections = append(pl.Sections, placedSection(placed)...)
	if len(plugins) > 0 {
		pl.Sections = append(pl.Sections, model.Section{Title: "plugins the release carries", Lines: plugins})
	}
	warnings := slices.Clone(f.list.rows)
	if m := got.Moved; m != nil {
		warnings = append(warnings, fmt.Sprintf("the tag for %s moved: the lock holds it at %s and it names %s now; the content hash still holds, so the release is the same one", f.Version, m.Locked, m.Now))
	}
	if len(warnings) > 0 {
		pl.Sections = append(pl.Sections, model.Section{Title: "warning", Lines: warnings})
	}
	if row := WithoutAdapter(f.Wiring); row != "" {
		pl.Sections = append(pl.Sections, model.Section{Title: "wiring", Lines: []string{row}})
	}
	return targets, pl, nil
}
