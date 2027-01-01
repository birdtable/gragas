package coreapi

import (
	"context"
	"errors"
	"time"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ProjectInit is what the project form of init is answered with: the release
// to follow, named by where it is fetched from, its version and the hash its
// tree must have, and the parts in play.
type ProjectInit struct {
	// Books are what the command answers for the rulebooks of the pin, nil for
	// nothing.
	Books *BookAnswers
	// answered is the pin with those answers, and bookRows what the plan says of
	// the settings two rulebooks set two ways.
	answered *model.Pin
	bookRows []string
	// NamesFile is the names list what init says of a withdrawn list is held
	// to, "" for none.
	NamesFile string
	// Files names the project's files beside the pin, a package's manifest
	// among them, and OpenHistory opens
	// the repository's history: with them init finds the packages it builds
	// for. With no manifest name the project is one package.
	Files       ProjectNames
	OpenHistory func() (port.History, error)
	// Rulebook is the rulebook's short name.
	Rulebook string
	// Source is where the release is fetched from: a git host, a mirror or a
	// path on this machine.
	Source string
	// Version and ContentHash name the release, as a pin does.
	Version, ContentHash string
	// More are the rulebooks the project follows beside that one, in the pin's
	// order.
	More []FurtherRulebook
	// Parts, Kinds and Others are the tags the pin declares: the slugs of its
	// parts and of its kinds, and its tags of other dimensions as written.
	Parts, Kinds, Others []string
	// Places is what the project names, as a places file holds it, nil for
	// none: a pin replaced then keeps its own.
	Places map[string]any
	// packages reads the scopes of the project's packages, once overPackages set it.
	packages func(model.Book, []string) []project.Scope
	// look is what init's plan looks for the marks of places among.
	look func() markLook
	// shown says the parts the files show and the pin doesn't name.
	shown partsShown
	// Publishers are the publishers of checks the command says yes to.
	Publishers []string
	// Installed is the installed package the command names and what this run knows
	// of it, one value for every form of a run. Nil names none.
	Installed *InitPackage
	// Moves says the command moves the parts of a pinned project (PartsToMove):
	// Parts are those it is to follow, and the other answers are the pin's.
	Moves bool
	// Releases is where the release is read from or fetched into.
	Releases Releases
	// Checksums is the text of the named file of this gragas release's sums,
	// the lock's gragas row written from it; nil leaves the row as it is.
	Checksums []byte
	// Engine is this build's version, as the build recorded it: the release's
	// engine minimum is held to it.
	Engine string
	// Wiring is the lines the run prints (ProjectWiringOf). The plan carries
	// only the one row that names the tools it made no line for; init writes
	// none of it.
	Wiring model.ProjectWiring
	// replaced is the pin the plan replaces, nil when there is none.
	replaced *model.Pin
	// replacedWhy is why no project is set up on the release of replaced, as
	// holdsSource says it.
	replacedWhy []string
	// bookMoves says each rulebook of a kept pin of several whose version is not
	// the one the history last records for it (movedBooks).
	bookMoves []string
	// pinWas is the bytes of the pin that is there, nil when there is none.
	pinWas []byte
	// moved is the pin of a set up project whose parts this form moves, nil
	// when it moves none.
	moved *model.Pin
	// lockCommit is the commit the project's lock names this form's release at,
	// "" where it holds another release or names none.
	lockCommit string
	// wasLock is that lock, which says the same of each rulebook of several.
	wasLock model.LockRecord
	// gone are the tools the parts moved from had and the new ones have not.
	gone []string
	// say hides what the names list holds in the drawn form of a line that cuts
	// a word; nil draws it as it is. Nothing written or digested goes through it.
	say func(string) string
	// line makes the lines a refusal of a move names.
	line LineMaker
	// row is the lock's gragas row and rowLines what the plan says of it.
	row      model.LockGragas
	rowLines []string
	// kept says the project has the pin this form says, of a built release and
	// with no lock: it stays as it is, and the files beside it are made.
	kept bool
	// keeps is the pin that stays, where kept says one does.
	keeps model.Pin
	// code is what the publishers of the release's checks come to.
	code codeYeses
	// unread is why AtItsHash could not read the release, nil when it could.
	unread error
	// list is what the plan read of the withdrawn list.
	list initList
	// taken is what the plan says and writes of the installed package.
	taken packageTaken
}

const (
	projectPinPath   = ".gragas/pin.json"
	projectLockPath  = ".gragas/lock.json"
	projectStatePath = ".gragas/state.json"
)

// InitProject is the project form of init (S39): it fetches the release the
// form names, held to the hash given, and plans the three files a project is
// made of: the pin, the state file and the lock, which names the resolved
// release and the digest of each of its files; and the files the release
// places for a tool that cannot extend an installed build, each with its
// digest in the lock. Its yes is one line appended to the project's history,
// the run's last step. Beside them it writes the .gitignore of the state
// file where that is missing, and nothing else, and a project that already has
// a pin or a lock is not this command's to change, but for a pin with no lock
// (UnlockedPin): one written by hand to the rulebook's source, which the plan
// names and replaces, and one of a built release, which stays as it is and gets
// the lock it lacks. A state file beside such a pin stays too, and one with no
// pin beside it makes no project: it takes the list read and keeps the rest
// (projectOwn). The state file it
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
	var code codeYeses
	var brings *pluginsYes
	var ch *Change
	var notes []string
	ways := &lineWays{}
	none := map[string]bool{}
	kept := newKeeping(p, projectPinPath, SayBeforeCut(p.Owned, f.NamesFile))
	asked := &rootAsk{taken: map[string]bool{}}
	words := LoadCIWords(p.Assets).read
	ci := &ciFacts{tree: p.Tree, root: root, workflow: words.Workflow, goPath: goPathWrite(words), goBin: words.GoBin, fileStep: words.ToolsFile}
	plan := func(ctx context.Context) (model.Plan, error) {
		ci.start()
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
		// no pin, or an empty one, is written anew; one whose text a writer
		// would lose is refused
		if f.pinWas, err = writablePin(p.Tree, root, say); err != nil {
			return model.Plan{}, err
		}
		f.say, f.line = say, l.Line
		f, got, err := f.readOver(ctx, p, root, l.Command, say)
		if err != nil {
			return model.Plan{}, err
		}
		pinned := project.Loaded{Root: root, Pin: f.pin(), PinPath: projectPinPath}
		day := p.Clock.Now().UTC().Format(time.DateOnly)
		if f, pinned.Pin, err = f.answeredOverBook(ctx, p, pinned, answeredOver{day, got.book(), say, len(f.pinWas) == 0}); err != nil {
			return model.Plan{}, f.refusedPlan(MaskRefusal(p.Owned, f.NamesFile, err), l.Command, say)
		}
		if f.row, f.rowLines, err = gragasRow(f.Engine, f.Checksums, heldLock(p.Tree, root).Gragas); err != nil {
			return model.Plan{}, err
		}
		code = f.code
		kept.say = say
		var pl model.Plan
		clear(*ways)
		clear(none)
		f = f.overPackages(ctx, p, root)
		f.look = initLook(ctx, p, root, f.OpenHistory)
		f.shown = partsShown{p: p, l: project.Loaded{Root: root}, rows: LoadReaders(p.Assets).Rows, open: f.OpenHistory,
			take: func(tags string) string { return "take the part with " + tags + " in --tags" }}
		brings = &pluginsYes{trust: p.Trust, line: l.Line, say: say}
		units := initUnits(ctx, p, root, f, got.book())
		readers := LoadReaders(p.Assets)
		asked.offers = nil
		targets, pl, notes, err = initPlan(ctx, ownSettings{rooted: asked, none: none, day: p.Clock.Now().UTC().Format(time.DateOnly), tree: p.Tree, root: root, plugins: p.Plugins, at: root, again: typedAgain(l.Command, say), say: say, release: brings, ways: ways, known: sourcesOf(readers.Rows), folders: readers.Folders, keep: kept, line: l.Line, modules: moduleImports(p.Dependencies, p.Tree, root, ""), comments: f.commentsOf(p, root, say), ownIDs: f.ownIDsOf(p, root), join: f.ownJoin(p, root)}, f, got, inputs, units)
		_, ch.nothingToAdd = errors.AsType[*unserved](err)
		if err != nil {
			return model.Plan{}, f.refusedPlan(err, l.Command, say)
		}
		pl.Yes = &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: l.Command}
		ci.released = readReleased(p.Tree, got.held)
		ci.packages = packageLines{words: words, places: LoadTiers(p.Assets).table.Wired[string(model.WiringCI)]}
		ask := ProjectAsk{Files: f.Files, NamesFile: f.NamesFile, OpenHistory: f.OpenHistory}
		if ci.packages.dirs, err = packageFolders(ctx, p, root, pinned.Pin, ci.released, ask); err != nil {
			return model.Plan{}, err
		}
		return pl, ci.then(targets, say, refusedInit(ch, pl.Delta.Changes, targets, code, brings))
	}
	render := func(model.Delta) ([]model.Target, error) { return targets, nil }
	record := func(y model.Yes) (model.Target, error) {
		return initRecord(p, root, f, code, y)
	}
	ch = NewChange(p, root, Spec{
		Command: l.Command, Applies: l.Applies, Engine: engine, Run: run,
		Scope: append(projectInitFiles(), placeScope(""), stateIgnorePath, recordsAttributesPath, weakerRecordPath),
		Plan:  plan, Render: render, Record: record,
	})
	ch.lateScope(func() []string { return rootScope(p.Tree, root, "", projectLockPath) })
	ch.unanswered = func() (string, wayOn) { return firstOpen(code, l.Applies, brings) }
	ch.notes = func() []string { return notes }
	ch.ways, ch.none, ch.filled = ways, none, ci
	ch.rooted = asked
	ch.ask(kept)
	return ch, nil
}

// readOver is f read over the folder's pin and the release it names. A refusal
// of either is said as the plan's.
func (f ProjectInit) readOver(ctx context.Context, p port.Ports, root model.Root, command string, say func(string) string) (ProjectInit, pinnedRelease, error) {
	f, err := f.overPin(ctx, p, root)
	if err != nil {
		return f, pinnedRelease{}, f.refusedPlan(err, command, say)
	}
	f, got, err := f.reading(ctx, p)
	if err != nil {
		return f, got, f.refusedPlan(err, command, say)
	}
	f, err = f.listedAnswers(ctx, p, root, got)
	return f, got, err
}

// answeredOverBook is the pin with what the run answers of its rulebooks, held
// against each other over the book.
func (f ProjectInit) answeredOverBook(ctx context.Context, p port.Ports, pinned project.Loaded, over answeredOver) (ProjectInit, model.Pin, error) {
	var err error
	f.answered = nil
	if pinned.Pin, f.bookRows, err = answeredPin(ctx, p, pinned, over, f.Books); err != nil {
		return f, pinned.Pin, err
	}
	if f.Books.given() {
		f.answered = &pinned.Pin
	}
	_, _, _, err = booksAgree(ctx, p, pinned, over.day, over.book)
	return f, pinned.Pin, err
}

func initRecord(p port.Ports, root model.Root, f ProjectInit, code codeYeses, y model.Yes) (model.Target, error) {
	var more []format.Entry
	for _, m := range f.More {
		more = append(more, format.Entry{Kind: "init", Entity: "release:" + m.Rulebook + "@" + m.Version})
	}
	return format.ProjectRecord(p.Tree, p.Schema, root, "", format.Entry{Kind: "init", Entity: "release:" + f.Rulebook + "@" + f.Version}, append(more, code.entries()...)...)(y)
}

// listedAnswers is f with what the source's list and the release answer.
func (f ProjectInit) listedAnswers(ctx context.Context, p port.Ports, root model.Root, got pinnedRelease) (ProjectInit, error) {
	for i, v := range f.each() {
		// each source's list is read over what the reads before it keep
		v.list = f.list
		v, err := v.readingList(ctx, p, root, releasesOf(got)[i].book().Identity)
		if err != nil {
			return f, err
		}
		f.list = v.list
	}
	return f.answering(p, root, got)
}

// initUnits reads the packages of the project at root, and the nested projects,
// held to no merge base, under the pin it is given, for f and the release's book.
func initUnits(ctx context.Context, p port.Ports, root model.Root, f ProjectInit, book model.Book) func(model.Pin) ([]unit, project.Nested, error) {
	return func(pin model.Pin) ([]unit, project.Nested, error) {
		at := project.Loaded{Root: root, Pin: pin, PinPath: projectPinPath}
		repo, err := p.Tree.FS(root)
		if err != nil {
			return nil, project.Nested{}, err
		}
		out, _, nested, err := projectUnits(ctx, p, repo, at, ProjectAsk{Files: f.Files, NamesFile: f.NamesFile, OpenHistory: f.OpenHistory}, project.ImplicationsOf(book.Vocabulary))
		return out, nested, err
	}
}
