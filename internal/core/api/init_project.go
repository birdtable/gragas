package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ProjectInit is what the project form of init is answered with: the release
// to follow, named by where it is fetched from, its version and the hash its
// tree must have, and the parts in play.
type ProjectInit struct {
	// NamesFile is the names list what init says of a withdrawn list is held
	// to, "" for none.
	NamesFile string
	// Rulebook is the rulebook's short name.
	Rulebook string
	// Source is where the release is fetched from: a git host, a mirror or a
	// path on this machine.
	Source string
	// Version and ContentHash name the release, as a pin does.
	Version, ContentHash string
	// Parts and Kinds are what the pin declares.
	Parts, Kinds []string
	// Places is what the project names, as a places file holds it, nil for
	// none: a pin replaced then keeps its own.
	Places map[string]any
	// Releases is where the release is read from or fetched into.
	Releases Releases
	// Engine is this build's version, as the build recorded it: the release's
	// engine minimum is held to it.
	Engine string
	// Wiring is the lines the run prints (ProjectWiringOf). The plan carries
	// only the one row that names the tools it made no line for; init writes
	// none of it.
	Wiring model.ProjectWiring
	// replaced is the pin the plan replaces, nil when there is none.
	replaced *model.Pin
	// say hides what the names list holds in the drawn form of a line that cuts
	// a word; nil draws it as it is. Nothing written or digested goes through it.
	say func(string) string
	// kept says the project has the pin this form says, of a built release and
	// with no lock: it stays as it is, and the files beside it are made.
	kept bool
	// unread is why AtItsHash could not read the release, nil when it could.
	unread error
	// list is what the plan read of the withdrawn list.
	list initList
}

const (
	projectPinPath   = ".gragas/pin.json"
	projectLockPath  = ".gragas/lock.json"
	projectStatePath = ".gragas/state.json"
)

// pin is the pin this form writes.
func (f ProjectInit) pin() model.Pin {
	pin := model.Pin{Rulebook: f.Rulebook, Source: f.Source, Tags: model.DeclaredTags(f.Parts, f.Kinds), Version: f.Version, ContentHash: f.ContentHash, Places: f.Places}
	if f.replaced != nil {
		// a pin replaced keeps what the project named about itself
		pin.KeyFingerprint = f.replaced.KeyFingerprint
		if pin.Places == nil {
			pin.Places = f.replaced.Places
		}
	}
	return pin
}

// projectInitFiles are the files the project form makes a project of: the pin,
// the lock, the state file and the history its yes is appended to. Beside them
// it writes the files the release places (placeScope), and no other.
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
func (f ProjectInit) CheckRelease(p port.Ports) error {
	if problem := f.releaseProblem(); problem != "" {
		return errors.New(problem)
	}
	if len(f.Parts) == 0 {
		// a pin names a part: a stand-in, as no part is chosen yet
		f.Parts = []string{"any"}
	}
	return f.checkPin(p)
}

// CheckSource judges the source as CheckRelease does and before the version is
// known: a source is asked for its versions only once it holds. The rulebook
// may be asked for later, so one not given yet is no fault here.
func (f ProjectInit) CheckSource(p port.Ports) error {
	if strings.TrimSpace(f.Rulebook) == "" {
		f.Rulebook = "any"
	}
	f.Version = "1.0.0"
	return f.CheckRelease(p)
}

// Check judges the form as InitProject does, and writes and fetches nothing: a
// flag that is wrong is named, and the pin the form would write is read as a pin
// file is, so a source that holds a secret is refused. A command calls it
// before it makes any line from its arguments, as a line quotes the source.
func (f ProjectInit) Check(p port.Ports) error {
	if problem := f.problem(); problem != "" {
		return errors.New(problem)
	}
	return f.checkPin(p)
}

// checkPin reads the pin the form would write as a pin file is read.
func (f ProjectInit) checkPin(p port.Ports) error {
	if f.ContentHash == "" {
		// the tag's message states the hash: a stand-in is rendered here
		// so the rest of the pin is still checked.
		f.ContentHash = release.TreeHash + strings.Repeat("0", 64)
	}
	pin, err := project.RenderPin(f.pin())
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
// release and the digest of each of its files; and the files the release
// places for a tool that cannot extend an installed build, each with its
// digest in the lock. Its yes is one line appended to the project's history,
// the run's last step. Beside them it writes the .gitignore of the state
// file where that is missing, and nothing else, and a project that already has
// any of the three is not this command's to change, but for a pin with no lock
// (UnlockedPin): one written by hand to the rulebook's source, which the plan
// names and replaces, and one of a built release, which stays as it is and gets
// the lock it lacks. A state file that is there stays too. The state file it
// writes holds the source's withdrawn list, read as fetch reads it
// (readingList). A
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
	f.Engine = engine
	var targets []model.Target
	plan := func(ctx context.Context) (model.Plan, error) {
		who, err := recorded(l.Who)
		if err != nil {
			return model.Plan{}, err
		}
		say, err := planWords(p.Owned, f.NamesFile)
		if err != nil {
			return model.Plan{}, err
		}
		inputs, err := projectInitInputs(p.Tree, root)
		if err != nil {
			return model.Plan{}, err
		}
		f, err := f.overPin(ctx, p, root)
		if err != nil {
			return model.Plan{}, f.refusedPlan(err, l.Command)
		}
		f.say = say
		got, err := readRelease(ctx, p, f)
		if err != nil {
			return model.Plan{}, f.refusedPlan(err, l.Command)
		}
		if f.ContentHash == "" {
			f.ContentHash = got.held.Hash
		}
		if f, err = f.readingList(ctx, p, root, got.book.Identity.Kind); err != nil {
			return model.Plan{}, err
		}
		var pl model.Plan
		targets, pl, err = initPlan(ctx, ownSettings{tree: p.Tree, root: root, plugins: p.Plugins, at: root, again: typedAgain(l.Command, say), say: say}, f, got, inputs)
		if err != nil {
			return model.Plan{}, f.refusedPlan(err, l.Command)
		}
		pl.Yes = &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: l.Command}
		return pl, nil
	}
	render := func(model.Delta) ([]model.Target, error) { return targets, nil }
	record := format.ProjectRecord(p.Tree, p.Schema, root, "", format.Entry{Kind: "init", Entity: "release:" + f.Rulebook + "@" + f.Version})
	return NewChange(p, root, Spec{
		Command: l.Command, Applies: l.Applies, Engine: engine, Run: run,
		Scope: append(projectInitFiles(), placeScope(""), stateIgnorePath, recordsAttributesPath), Plan: plan, Render: render, Record: record,
	}), nil
}

func lockPath() string { return projectLockPath }

// readRelease is the release the form names, read by the one path that holds a
// pinned release to its hash: fetched into the cache when the form's releases
// say so, and otherwise read from it alone.
func readRelease(ctx context.Context, p port.Ports, f ProjectInit) (pinnedRelease, error) {
	if f.unread != nil {
		return pinnedRelease{}, f.unread
	}
	pin := pinned{role: "project", rulebook: f.Rulebook, version: f.Version, source: f.Source, hash: f.ContentHash, field: "--content-hash", engine: &f.Engine}
	return readPinned(ctx, p, f.Releases, pin)
}

// AtItsHash is f with the content hash of the release it names, read as the
// plan reads it, so a command can say the hash in the lines the plan is made
// with. A form that gives one is answered as it is. A release that could not
// be read leaves none, and the plan of the form answered ends on that error
// and reads no second time: a later read that went well would make a plan
// whose lines name no hash.
func (f ProjectInit) AtItsHash(ctx context.Context, p port.Ports) ProjectInit {
	if f.ContentHash != "" {
		return f
	}
	got, err := readRelease(ctx, p, f)
	if err != nil {
		f.unread = err
		return f
	}
	f.ContentHash = got.held.Hash
	return f
}

// Tried is f once the release its plan is of was read, and why it could not
// be: the plan of the form answered ends on that and reads no second time. A
// form the project's pin refuses is answered as it is, with no release read:
// its plan says why.
func (f ProjectInit) Tried(ctx context.Context, p port.Ports, root model.Root) (ProjectInit, error) {
	if over, err := f.overPin(ctx, p, root); err == nil {
		_, f.unread = readRelease(ctx, p, over)
	}
	return f, f.unread
}

// releaseBook is the release's rules, with their scope and the bindings the
// release gives them, and its structure.
func releaseBook(r pinnedRelease) model.Book { return r.book }
