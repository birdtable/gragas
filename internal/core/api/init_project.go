package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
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
	// replaced is the pin the plan replaces, nil when there is none.
	replaced *model.Pin
}

const (
	projectPinPath   = ".gragas/pin.json"
	projectLockPath  = ".gragas/lock.json"
	projectStatePath = ".gragas/state.yaml"
)

// pin is the pin this form writes.
func (f ProjectInit) pin() model.Pin {
	pin := model.Pin{Rulebook: f.Rulebook, Source: f.Source, Tags: model.DeclaredTags(f.Parts, f.Kinds), Version: f.Version, ContentHash: f.ContentHash}
	if f.replaced != nil {
		pin.KeyFingerprint = f.replaced.KeyFingerprint
	}
	return pin
}

// projectInitFiles are the files the project form writes: the pin, the lock,
// the state file and the history its yes is appended to, and no other.
func projectInitFiles() []string {
	return []string{projectPinPath, projectLockPath, projectStatePath, format.ProjectHistoryFile}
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
	case f.ContentHash != "" && !strings.HasPrefix(f.ContentHash, release.TreeHash):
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
	checked := f
	if checked.ContentHash == "" {
		// the tag's message states the hash: a stand-in is rendered here
		// so the rest of the pin is still checked.
		checked.ContentHash = release.TreeHash + strings.Repeat("0", 64)
	}
	pin, err := project.RenderPin(checked.pin())
	if err != nil {
		return fmt.Errorf("the pin this form would write is refused: %w", err)
	}
	if _, err := project.ParsePin(p.FileNames, projectPinPath, pin); err != nil {
		return fmt.Errorf("the pin this form would write is refused: %w", err)
	}
	return nil
}

// InitProject is the project form of init (S39): it fetches the release the
// form names, held to the hash given, and plans the three files a project is
// made of: the pin, the state file and the lock, which names the resolved
// release and the digest of each of its files. Its yes is one line appended to the
// project's history, the run's last step. It writes nothing else, and a
// project that already has any of the three is not this command's to change,
// but for a pin written by hand to the rulebook's source (SourcePin), which
// the plan names and replaces, leaving a state file that is there. A
// release the cache does not hold is fetched only when rs.Fetch says so,
// which the command sets for a dry run too, the fetch going to the releases
// cache and not into the project; the refusal of
// a release that is not the one asked for is the fetch's own, wrapped, never
// a file written. A form with something wrong in it is an error that names the
// flag.
func InitProject(p port.Ports, root model.Root, f ProjectInit, l Lines, run, engine string) (*Change, error) {
	if err := f.Check(p); err != nil {
		return nil, err
	}
	var targets []model.Target
	plan := func(ctx context.Context) (model.Plan, error) {
		who, err := recorded(l.Who)
		if err != nil {
			return model.Plan{}, err
		}
		inputs, err := projectInitInputs(p.Tree, root)
		if err != nil {
			return model.Plan{}, err
		}
		f, err := f.replacing(ctx, p, root)
		if err != nil {
			return model.Plan{}, err
		}
		got, err := readRelease(ctx, p, f)
		if err != nil {
			return model.Plan{}, err
		}
		var pl model.Plan
		if f.ContentHash == "" {
			f.ContentHash = got.held.Hash
		}
		targets, pl, err = projectPlan(f, got.held, inputs)
		if err == nil {
			pl.Sections = append(pl.Sections, summarySection(f, releaseBook(got)))
		}
		if err != nil {
			return model.Plan{}, err
		}
		same, err := f.held(inputs, targets)
		if err != nil {
			return model.Plan{}, err
		}
		pl.Yes = &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: l.Command}
		if same {
			// a plan with nothing to change, so the run ends done and writes no yes
			pl, targets = model.Plan{Inputs: inputs, Yes: pl.Yes}, nil
		}
		return pl, nil
	}
	render := func(model.Delta) ([]model.Target, error) { return targets, nil }
	record := format.ProjectRecord(p.Tree, p.Schema, root, "", format.Entry{Kind: "init", Entity: "release:" + f.Rulebook + "@" + f.Version})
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
