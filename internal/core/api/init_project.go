package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/contract"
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
	// Wiring is the lines the run prints (ProjectWiringOf). The plan carries
	// only the one row that names the tools it made no line for; init writes
	// none of it.
	Wiring model.ProjectWiring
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
	if p := f.releaseProblem(); p != "" {
		return p
	}
	if len(f.Parts) == 0 {
		return "name at least one part with --parts"
	}
	return ""
}

// releaseProblem is the first thing wrong with the answers that name the
// release, as problem says it, "" when there is none.
func (f ProjectInit) releaseProblem() string {
	switch {
	case strings.TrimSpace(f.Rulebook) == "":
		return "name the rulebook with --rulebook"
	case f.Source == "":
		return "say where the release is fetched from with --from"
	case !model.VersionWhole(f.Version):
		return "--version is a release, major.minor.patch with no v, as 1.0.0"
	case f.ContentHash == "":
		return "give the hash the release's tree must have with --content-hash: the maintainer states it"
	case !strings.HasPrefix(f.ContentHash, release.TreeHash):
		return "--content-hash is the sum of the release's tree, t2: and 64 hex digits: a pin holds no other"
	}
	return ""
}

// CheckRelease judges the answers that name the release alone, as Check does
// and before the parts are chosen: a question that reads the release is asked
// only once they hold.
func (f ProjectInit) CheckRelease() error {
	if problem := f.releaseProblem(); problem != "" {
		return errors.New(problem)
	}
	return nil
}

// Check judges the form as InitProject does, and writes and fetches nothing: a
// flag that is wrong is named, and the pin the form would write is read as a pin
// file is, so a source that holds a secret is refused. A command calls it
// before it makes any line from its arguments, as a line quotes the source.
func (f ProjectInit) Check(p port.Ports) error {
	if problem := f.problem(); problem != "" {
		return errors.New(problem)
	}
	if _, err := project.ParsePin(p.FileNames, projectPinPath, project.RenderPin(f.pin())); err != nil {
		return fmt.Errorf("the pin this form would write is refused: %w", err)
	}
	return nil
}

// InitProject is the project form of init (S39): it fetches the release the
// form names, held to the hash given, and plans the three files a project is
// made of: the pin, the state file and, as the record of its yes, the lock,
// which names the resolved release and the digest of its bundle. It writes
// nothing else, and a project that already has any of them is not this
// command's to change. A release the cache does not hold is fetched only when
// rs.Fetch says so, which the command sets for a dry run too, the fetch going
// to the releases cache and not into the project; the refusal of
// a release that is not the one asked for is the fetch's own, wrapped, never
// a file written. A form with something wrong in it is an error that names the
// flag.
func InitProject(p port.Ports, root model.Root, f ProjectInit, l Lines, run, engine string) (*Change, error) {
	if err := f.Check(p); err != nil {
		return nil, err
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
			if in.Digest != "" {
				return model.Plan{}, fmt.Errorf("%s is already there: init sets up a folder that follows no rulebook, and moving a pin is upgrade and switch", in.Path)
			}
		}
		got, err := readRelease(ctx, p, f)
		if err != nil {
			return model.Plan{}, err
		}
		var pl model.Plan
		lock, targets, pl, err = projectPlan(f, got.held, inputs)
		if err == nil {
			pl.Sections = append(pl.Sections, summarySection(f, releaseBook(got)))
		}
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

// readRelease is the release the form names, read by the one path that holds a
// pinned release to its hash: fetched into the cache when the form's releases
// say so, and otherwise read from it alone.
func readRelease(ctx context.Context, p port.Ports, f ProjectInit) (pinnedRelease, error) {
	pin := pinned{role: "project", rulebook: f.Rulebook, version: f.Version, source: f.Source, hash: f.ContentHash, field: "--content-hash"}
	return readPinned(ctx, p, f.Releases, pin)
}

// releaseBook is the release's rules, with their scope and the bindings the
// release gives them, and its structure.
func releaseBook(r pinnedRelease) model.Book {
	book := contract.BookOf(r.doc)
	at := make(map[model.RuleID]int, len(book.Rules))
	for i, rule := range book.Rules {
		at[rule.ID] = i
	}
	attach(book.Rules, at, r.doc.Bindings)
	return book
}

// ProjectChoices is what the form's questions are offered from the release it
// names: its layers with their parts, ticked as the files show, and the book
// the summary counts over.
type ProjectChoices struct {
	Layers []LayerChoice
	Book   model.Book
}

// LayerChoice is one layer of the picker, with its parts, as the core makes it.
type LayerChoice = project.LayerChoice

// PartChoice is one part of the picker: its slug, name and whether it is on.
type PartChoice = project.PartChoice

// TickedParts is the slugs of the parts ticked, in the order the layers list them.
func TickedParts(cs []LayerChoice) []string { return project.Ticked(cs) }

// PickParts ticks the numbers an answer names, counted from 1 down the layers,
// keeping the always-on parts; a number outside the list is returned as the
// second value, and an empty answer keeps what was ticked.
func PickParts(cs []LayerChoice, answer []int) ([]LayerChoice, int) {
	return project.Pick(cs, answer)
}

// ReadProjectChoices reads the release the form names, as the plan does: by the
// path that fetches into the releases cache only when f.Releases says so, and
// verifies the release by its hash. The form needs its release, its source and
// its content hash; kinds are the ones the files show.
func ReadProjectChoices(ctx context.Context, p port.Ports, f ProjectInit, kinds []string) (ProjectChoices, error) {
	got, err := readRelease(ctx, p, f)
	if err != nil {
		return ProjectChoices{}, err
	}
	book := releaseBook(got)
	return ProjectChoices{Layers: project.Choices(book.Structure, kinds), Book: book}, nil
}

// Summary is the rules of the book that apply to the form's parts and kinds,
// as the plan says them before the yes.
func (c ProjectChoices) Summary(parts, kinds []string) project.Counts {
	return project.Count(c.Book, parts, kinds)
}

// summarySection is the plan's line of how many rules apply, how many a tool
// holds and how many only review text holds.
func summarySection(f ProjectInit, book model.Book) model.Section {
	c := project.Count(book, f.Parts, f.Kinds)
	return model.Section{Title: "the rules that apply", Lines: []string{
		fmt.Sprintf("%d rules apply to the parts followed", c.Apply),
		fmt.Sprintf("%d are held by a tool", c.Tool),
		fmt.Sprintf("%d are held only by review text", c.Review),
		"the release is kept in the releases cache, outside this folder, once its hash is checked",
	}}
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
	if row := WithoutAdapter(f.Wiring); row != "" {
		pl.Sections = append(pl.Sections, model.Section{Title: "wiring", Lines: []string{row}})
	}
	return lock, targets, pl, nil
}

// DetectKinds is the kinds the files of root show, for init to offer ticked.
func DetectKinds(p port.Ports, root model.Root) ([]string, error) {
	kinds, err := project.DetectKinds(p.Tree, root)
	if err != nil {
		return nil, fmt.Errorf("read the kinds of the project's files: %w", err)
	}
	return kinds, nil
}
