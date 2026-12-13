package coreapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// placedScope is the scope a project init writes a placed file in: one tool's
// folder below PresetsDir and one name in it, as path.Match holds a * to one
// step, so no placed file reaches past its tool's folder.
const placedScope = PresetsDir + "/*/*"

// releasePresets is the folder of a release that ships each tool's files,
// presets/<tool>/<name>, as init places them.
const releasePresets = "presets"

// placedPaths are the paths of the files the wiring places, for the plan's
// inputs, each judged by placedName before anything reads it.
func placedPaths(w model.ProjectWiring) ([]string, error) {
	out := make([]string, 0, len(w.Placed))
	for _, p := range w.Placed {
		if _, err := placedName(p); err != nil {
			return nil, err
		}
		out = append(out, p.Path)
	}
	return out, nil
}

// placedName is the name of a file the wiring places, below
// PresetsDir/<tool>/. A plugin's answer is untrusted, so it is judged here
// again: the tool and the name are each one step, as the opener held them,
// and the path is the one they make and no other.
func placedName(p model.WiringPlaced) (string, error) {
	name, ok := strings.CutPrefix(p.Path, PresetsDir+"/"+p.Tool+"/")
	if !ok || !plugins.PlacedStep(p.Tool) || !plugins.PlacedStep(name) || p.Path != placedPath(p.Tool, name) {
		return "", fmt.Errorf("the file %q to place for %q is not one name below %s/<tool>/, so nothing is placed", p.Path, p.Tool, PresetsDir)
	}
	return name, nil
}

// placeFiles is each file the wiring places, as init writes it: the release's
// file at presets/<tool>/<name>, held to the digest the release's list states
// for it, as the target at .gragas/presets/<tool>/<name>, with the lock's
// copied row of that path and digest, and the plan's line for it. Each path
// is judged by placedName at the write as at the read. A file the release does not list, or whose bytes
// are not the ones it lists, is refused, and nothing is written: init places
// the files as the release ships them. The write itself is the one write
// path's, which holds the path to placedScope and to a path no link leaves.
func placeFiles(t port.Tree, got release.Fetched, placed []model.WiringPlaced) ([]model.Target, []model.Digested, []string, error) {
	listed := make(map[string]string, len(got.List.Files))
	for _, e := range got.List.Files {
		listed[e.Path] = e.Digest
	}
	var (
		targets []model.Target
		copied  []model.Digested
		lines   []string
	)
	for _, p := range placed {
		name, err := placedName(p)
		if err != nil {
			return nil, nil, nil, err
		}
		from := releasePresets + "/" + p.Tool + "/" + name
		want, ok := listed[from]
		if !ok {
			return nil, nil, nil, fmt.Errorf("the plugin of %s places %s, and the release ships no %s, so nothing is placed", p.Tool, name, from)
		}
		b, err := t.Read(got.Root, from)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("the release's %s could not be read, so nothing is placed: %w", from, err)
		}
		if digest.Hex(b) != want {
			return nil, nil, nil, fmt.Errorf("the release's %s is not the file its list states, so nothing is placed: the copy in the releases cache changed after it was fetched", from)
		}
		targets = append(targets, model.Target{Path: p.Path, Data: b})
		copied = append(copied, model.Digested{Name: p.Path, Digest: digest.Prefix + want})
		lines = append(lines, fmt.Sprintf("%s, the release's %s for %s, %s", p.Path, from, p.Tool, digest.Prefix+want))
	}
	return targets, copied, lines, nil
}

// placeInPlan adds the files the wiring places to the plan of a project
// init: each as a target, as a row of the lock's copied list, as a change of
// the delta, and as a line of the plan's section of placed files, so the yes
// is given to the files and their digests.
func placeInPlan(t port.Tree, got release.Fetched, w model.ProjectWiring, lock *model.ProjectLock, targets *[]model.Target, pl *model.Plan) error {
	if len(w.Placed) == 0 {
		return nil
	}
	placed, copied, lines, err := placeFiles(t, got, w.Placed)
	if err != nil {
		return err
	}
	*targets = append(*targets, placed...)
	lock.Copied = append(lock.Copied, copied...)
	for _, c := range copied {
		pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + c.Name, Field: "content", After: "placed as the release ships it, " + c.Digest})
	}
	pl.Sections = append(pl.Sections, model.Section{Title: "files placed", Lines: lines})
	return nil
}

// ProjectBuildName answers the build's package name a locate names, as an
// import target's {build} takes it (ProjectWiringAsk.Build): read from the
// release f names, by the one path that holds a pinned release to its hash,
// from the releases cache or fetched into it when f's releases say so, and
// never from the project.
func ProjectBuildName(p port.Ports, f ProjectInit) func(context.Context, modelplugin.Locate) (string, error) {
	return func(ctx context.Context, l modelplugin.Locate) (string, error) {
		got, err := readRelease(ctx, p, f)
		if err != nil {
			return "", err
		}
		name, err := plugins.BuildName(p.Tree, got.held.Root, l)
		if err != nil {
			return "", fmt.Errorf("the build's name in the release %s: %w", f.Version, err)
		}
		return name, nil
	}
}

// initPlan is the plan of the project form: the lock and the files init
// writes, the files the wiring places among them, and the summary of the
// release.
func initPlan(tree port.Tree, f ProjectInit, got pinnedRelease, inputs []model.Input) (model.ProjectLock, []model.Target, model.Plan, error) {
	lock, targets, pl, err := projectPlan(f, got.held, inputs)
	if err == nil {
		err = placeInPlan(tree, got.held, f.Wiring, &lock, &targets, &pl)
	}
	if err != nil {
		return model.ProjectLock{}, nil, model.Plan{}, err
	}
	pl.Sections = append(pl.Sections, summarySection(f, releaseBook(got)))
	return lock, targets, pl, nil
}
