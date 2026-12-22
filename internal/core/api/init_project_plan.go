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
	return "what gragas found of this machine's tools, none yet"
}

// projectPlan is the files, the lock last, and the plan for the release got.
func projectPlan(f ProjectInit, got release.Fetched, inputs []model.Input) ([]model.Target, model.Plan, error) {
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
		Files: files, Tools: []model.LockFile{}, Plugins: []model.LockPlugin{},
	}
	pin, err := project.RenderPin(f.pin())
	if err != nil {
		return nil, model.Plan{}, fmt.Errorf("the pin this form would write is refused: %w", err)
	}
	targets := []model.Target{{Path: projectPinPath, Data: pin}}
	if f.replaced != nil {
		targets[0].Before = digestIn(inputs, projectPinPath)
	}
	if f.replaced == nil || digestIn(inputs, projectStatePath) == "" {
		targets = append(targets, model.Target{Path: projectStatePath, Data: project.RenderState(model.ProjectState{Format: project.StateFormat})})
	}
	pl := model.Plan{Inputs: inputs}
	for _, t := range targets {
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
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, replacedLines(f.replaced)...)
	}
	if len(plugins) > 0 {
		pl.Sections = append(pl.Sections, model.Section{Title: "plugins the release carries", Lines: plugins})
	}
	if m := got.Moved; m != nil {
		pl.Sections = append(pl.Sections, model.Section{Title: "warning", Lines: []string{
			fmt.Sprintf("the tag for %s moved: the lock holds it at %s and it names %s now; the content hash still holds, so the release is the same one", f.Version, m.Locked, m.Now)}})
	}
	if row := WithoutAdapter(f.Wiring); row != "" {
		pl.Sections = append(pl.Sections, model.Section{Title: "wiring", Lines: []string{row}})
	}
	return targets, pl, nil
}
