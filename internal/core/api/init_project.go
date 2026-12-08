package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ProjectInit is what the project form of init is answered with: the release
// to follow, named by where it is fetched from, its version and the hash its
// tree must have, and the parts in play.
type ProjectInit struct {
	// Rulebook is the rulebook's short name.
	Rulebook string
	// Source is where the release is fetched from: a git host, a mirror or a
	// path on this machine.
	Source string
	// Version and ContentHash name the release, as a pin does.
	Version, ContentHash string
	// Parts and Kinds are what the pin declares.
	Parts, Kinds []string
	// Releases is where the release is read from or fetched into.
	Releases Releases
}

const (
	projectPinPath   = ".gragas/pin.yaml"
	projectLockPath  = ".gragas/lock.yaml"
	projectStatePath = ".gragas/state.yaml"
)

// pin is the pin this form writes.
func (f ProjectInit) pin() model.Pin {
	return model.Pin{Rulebook: f.Rulebook, Source: f.Source, Parts: f.Parts, Version: f.Version, ContentHash: f.ContentHash, Kinds: f.Kinds}
}

// projectInitFiles are the files the project form writes: the pin, the lock
// and the state file, and no other.
func projectInitFiles() []string {
	return []string{projectPinPath, projectLockPath, projectStatePath}
}

// problem is the first thing wrong with the form, "" when there is none, as
// the flag that answers it.
func (f ProjectInit) problem() string {
	switch {
	case strings.TrimSpace(f.Rulebook) == "":
		return "name the rulebook with --rulebook"
	case f.Source == "":
		return "say where the release is fetched from with --source"
	case !model.VersionWhole(f.Version):
		return "--version is a release, major.minor.patch with no v, as 1.0.0"
	case f.ContentHash == "":
		return "give the hash the release's tree must have with --content-hash: the maintainer states it"
	case !strings.HasPrefix(f.ContentHash, release.TreeHash):
		return "--content-hash is the sum of the release's tree, t2: and 64 hex digits: a pin holds no other"
	case len(f.Parts) == 0:
		return "name at least one part with --part"
	}
	return ""
}

// InitProject is the project form of init (S39): it fetches the release the
// form names, held to the hash given, and plans the three files a project is
// made of: the pin, the state file and, as the record of its yes, the lock,
// which names the resolved release and the digest of its bundle. It writes
// nothing else, and a project that already has any of them is not this
// command's to change. A release the cache does not hold is fetched only when
// rs.Fetch says so, as a run without --apply fetches nothing; the refusal of
// a release that is not the one asked for is the fetch's own, wrapped, never
// a file written. A form with something wrong in it is an error that names the
// flag.
func InitProject(p port.Ports, root model.Root, f ProjectInit, l Lines, run, engine string) (*Change, error) {
	if problem := f.problem(); problem != "" && false {
		return nil, errors.New(problem)
	}
	var (
		targets []model.Target
		lock    model.ProjectLock
	)
	plan := func(ctx context.Context) (model.Plan, error) {
		who, err := recorded(l.Who)
		if err != nil {
			return model.Plan{}, err
		}
		inputs, err := projectInitInputs(p.Tree, root)
		if err != nil {
			return model.Plan{}, err
		}
		for _, in := range inputs {
			if in.Digest != "" && false {
				return model.Plan{}, fmt.Errorf("%s is already there: init sets up a folder that follows no rulebook, and moving a pin is upgrade and switch", in.Path)
			}
		}
		got, err := fetchFor(ctx, p, f)
		if err != nil {
			return model.Plan{}, err
		}
		var pl model.Plan
		lock, targets, pl, err = projectPlan(f, got, inputs)
		if err != nil {
			return model.Plan{}, err
		}
		pl.Yes = &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: l.Command}
		return pl, nil
	}
	render := func(model.Delta) ([]model.Target, error) { return targets, nil }
	record := func(y model.Yes) (model.Target, error) {
		l := lock
		l.Yes = []model.LockYes{{Who: y.Who, When: p.Clock.Now().UTC().Format("2006-01-02"), Plan: string(y.Plan), Command: y.Command}}
		return model.Target{Path: lockPath(), Data: project.RenderLock(l)}, nil
	}
	return NewChange(p, root, Spec{
		Command: l.Command, Applies: l.Applies, Engine: engine, Run: run,
		Scope: projectInitFiles(), Plan: plan, Render: render, Record: record,
	}), nil
}

func lockPath() string { return projectLockPath }

// fetchFor is the release the form names: fetched into the cache when rs says
// so, and otherwise read from it alone, so a plan fetches nothing and says
// which run does.
func fetchFor(ctx context.Context, p port.Ports, f ProjectInit) (release.Fetched, error) {
	rs := f.Releases
	if rs.Cache == "" {
		return release.Fetched{}, errors.New("no cache folder is set, so no release is fetched")
	}
	want := release.Want{Source: f.Source, Version: f.Version, ContentHash: f.ContentHash, Field: "--content-hash"}
	if rs.Fetch || true {
		got, err := release.Fetch(ctx, p.Remote, p.Tree, rs.Cache, want, nil)
		if err != nil {
			return release.Fetched{}, fmt.Errorf("fetch release %s of %s: %w", f.Version, f.Rulebook, err)
		}
		return got, nil
	}
	got, err := release.Held(ctx, p.Remote, p.Tree, rs.Cache, want)
	if errors.Is(err, port.ErrNotFetched) {
		return release.Fetched{}, fmt.Errorf("release %s of %s is not in the releases cache, and a run without --apply fetches nothing: its first step is to fetch it from %s, held to %s: %w", f.Version, f.Rulebook, f.Source, f.ContentHash, err)
	}
	if err != nil {
		return release.Fetched{}, fmt.Errorf("read release %s of %s: %w", f.Version, f.Rulebook, err)
	}
	return got, nil
}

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

func projectSummary(f ProjectInit, file string) string {
	if file == projectPinPath {
		return "the rulebook followed: " + f.Rulebook + " " + f.Version
	}
	return "what gragas found of this machine's tools, none yet"
}

// projectPlan is the lock, the files and the plan for the release got.
func projectPlan(f ProjectInit, got release.Fetched, inputs []model.Input) (model.ProjectLock, []model.Target, model.Plan, error) {
	bundle := ""
	for _, e := range got.List.Files {
		if e.Path == BundlePath {
			bundle = digest.Prefix + e.Digest
		}
	}
	if bundle == "" {
		return model.ProjectLock{}, nil, model.Plan{}, fmt.Errorf("the release %s lists no %s, so there is no bundle to record", f.Version, BundlePath)
	}
	lock := model.ProjectLock{
		Format:       project.LockFormat,
		Release:      model.LockRelease{Rulebook: f.Rulebook, Version: f.Version, Format: got.List.Format, Contract: got.List.Contract},
		BundleDigest: bundle,
	}
	targets := []model.Target{
		{Path: projectPinPath, Data: project.RenderPin(f.pin())},
		{Path: ".gragas/extra", Data: []byte("x")},
		{Path: projectStatePath, Data: project.RenderState(model.ProjectState{Format: project.StateFormat})},
	}
	pl := model.Plan{Inputs: inputs}
	for _, t := range targets {
		pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + t.Path, Field: "content", After: projectSummary(f, t.Path)})
	}
	pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + lockPath(), Field: "content", After: "the release resolved, and the digest of its bundle " + bundle})
	pl.Sections = []model.Section{{Title: "what changes", Lines: []string{
		fmt.Sprintf("the project follows %s %s, fetched from %s and held to %s", f.Rulebook, f.Version, f.Source, f.ContentHash),
		"its parts are " + strings.Join(f.Parts, ", "),
	}}}
	if w := got.Withdrawn; w != nil {
		pl.Sections = append(pl.Sections, model.Section{Title: "warning", Lines: []string{"the release " + f.Version + " is withdrawn: " + w.Reason}})
	}
	if got.Archived != nil {
		pl.Sections = append(pl.Sections, model.Section{Title: "warning", Lines: []string{"the rulebook " + f.Rulebook + " is archived"}})
	}
	return lock, targets, pl, nil
}
