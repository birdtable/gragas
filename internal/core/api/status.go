package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// StatusSchema is the schema number of StatusDocument.
const StatusSchema = 1

// StatusDocument is the --json document of status.
type StatusDocument struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	model.ProjectStatus
}

// StatusDoc is the document of a status.
func StatusDoc(s model.ProjectStatus) StatusDocument {
	return StatusDocument{Schema: StatusSchema, Contract: model.ContractVersion, ProjectStatus: s}
}

// StatusAsk is what the layer above gives status. Nothing in it is read from
// the repository.
type StatusAsk struct {
	// Files names the project's files beside the pin.
	Files ProjectNames
	// WithdrawnDays is how old the last fetch may be before the withdrawn
	// list is read as not checked.
	WithdrawnDays int
	// Engine is this build's version.
	Engine string
	// Contracts reads the rulebook's proof grid; nil reads none, and a grid
	// that is there is then refused.
	Contracts port.Schema
	// OpenHistory opens the repository's history, to ask whether git tracks
	// the state file; nil asks nothing, and the file is then not taken as this
	// machine's own.
	OpenHistory func() (port.History, error)
	// Readers are check's, which say what rule a tool holds already.
	Readers Readers
	// Tiers is check's too: the tier table, whose rules the tier contract holds.
	Tiers TierTable
	// Releases reads a release pin's bundle from the cache.
	Releases Releases
	// NamesFile is the private names list's path; "" when none is named.
	NamesFile string
	// Unreleased is --try-rulebook, and CI whether the run is a CI's, as in
	// ProjectAsk.
	Unreleased string
	CI         bool
}

// StatusAt finds the project the working folder start is in, with the pin at
// pinFile, and says what applies to it. A project with an open run is
// ErrOpenRecord, asked before its files are read. A project that is not there
// to load, and a rulebook that cannot be read against the pin, are
// ErrNotReady. For a release it holds the pin to the withdrawn list as check
// does (withdrawnFor): a list this machine fetched recently enough speaks as
// it is, otherwise the list is read at the tip of the pin's source, and the
// one file it writes is the state file, when that read found something new.
// The names list is read first, and one that cannot be read is ErrNotReady:
// nothing of the project is then said. What it lists is hidden in the answer
// (maskedStatus) and in the error (maskedOut).
func StatusAt(ctx context.Context, p port.Ports, start, pinFile string, ask StatusAsk) (model.ProjectStatus, error) {
	names, err := projectNames(ctx, p.Owned, ask.NamesFile)
	if err != nil {
		return model.ProjectStatus{}, err
	}
	out, err := statusRead(ctx, p, start, pinFile, ask, names)
	if err != nil {
		return model.ProjectStatus{}, maskedOut(err, names)
	}
	out = maskedStatus(out, names)
	out.Unreleased = triedRun(p, ask.NamesFile, ask.Unreleased, projectAt{start: start, pinFile: pinFile}, names)
	return out, nil
}

// projectGrid is the proof grid of the project's rulebook: its release's, or
// that of the folder dir the pin follows. proofs is false where the release
// holds none.
func projectGrid(p port.Ports, l project.Loaded, got *pinnedRelease, dir string, contracts port.Schema) (grid model.ProofGrid, proofs bool, err error) {
	proofs = true
	if got != nil {
		grid, proofs, err = gridOf(p.Tree, *got, gridDecoder(p, contracts))
	} else {
		read, refused := heldRulebook(p, l)
		grid, err = proof.Read(read.Tree, l.Rulebook, dir, gridDecoder(p, contracts))
		if r := refused(); r != nil {
			return grid, proofs, r
		}
	}
	if err != nil {
		return grid, proofs, fmt.Errorf("read the proof grid: %w", err)
	}
	return grid, proofs, nil
}

// statusRead is StatusAt before the mask is laid on its answer. names is for
// the reasons that quote a word, which are masked where they are made.
func statusRead(ctx context.Context, p port.Ports, start, pinFile string, ask StatusAsk, names *format.Names) (model.ProjectStatus, error) {
	var none model.ProjectStatus
	ask, l, err := loadForStatus(ctx, p, start, pinFile, ask)
	if err != nil {
		return none, projectNotReady(err)
	}
	if err := refuseOpenRun(ctx, p, l.Root); err != nil {
		return none, err
	}
	if l.Records, err = projectRecords(p, ask.NamesFile, l, ask.Files); err != nil {
		return none, projectNotReady(err)
	}
	rep, got, err := projectBook(ctx, p, l, ProjectAsk{Releases: ask.Releases, NamesFile: ask.NamesFile})
	if err != nil {
		return none, err
	}
	grid, proofs, err := projectGrid(p, l, got, rep.Dir, ask.Contracts)
	if err != nil {
		return none, err
	}
	held, err := ViewStanding(ctx, p, rep.files, rep.Book, proof.Truths(rep.Book, grid.Cells), model.Chain{})
	if err != nil {
		return none, fmt.Errorf("%w: %w", ErrNotReady, err)
	}
	unheld := notEnforced(held, rep.unchecked)
	in := project.StatusInput{
		Unreleased: ask.Unreleased != "", Loaded: l, Book: rep.Book, Held: held, Engine: ask.Engine, NoProofs: !proofs,
		// status opens no plugin, which comparing a proof's age takes
		Unaged: got == nil && slices.ContainsFunc(grid.Cells, hasResult),
	}
	if ask.Files.State != "" {
		in = withState(p, l, in, ask)
	}
	if l.Pin.Version != "" {
		state := in.State
		in = withdrawnFor(ctx, p, l, in, ask, machineList{&state, names})
		if got != nil {
			for i := 1; i < len(got.entries); i++ {
				v := l.Of(i)
				of := withdrawnFor(ctx, p, v, project.StatusInput{Unread: in.Unread, StatePath: in.StatePath, Present: in.Present}, ask, machineList{&state, names})
				in.Further = append(in.Further, project.StatusRulebook{
					Rulebook: v.Pin.Rulebook, Version: v.Pin.Version, Locked: v.Records.Lock.ReleaseVersion(), Archived: got.entries[i].book().Identity.Kind == model.KindArchived,
					Withdrawn: of.Withdrawn, WithdrawnAsOf: of.WithdrawnAsOf, WithdrawnRows: of.WithdrawnRows,
				})
			}
		}
	}
	asked := ProjectAsk{Files: ask.Files, Readers: ask.Readers, Tiers: ask.Tiers, OpenHistory: ask.OpenHistory, NamesFile: ask.NamesFile}
	units, packages, err := readUnits(ctx, p, l, asked, rep.Book)
	if err != nil {
		return none, err
	}
	l, in.Loaded, in.Units = l.WithPackages(packages), in.Loaded.WithPackages(packages), scopesOf(units)
	in.Day = skipDay(p, l)
	out := project.Status(in)
	out.NotChecked = append(out.NotChecked, unheld...)
	out.NotChecked = append(out.NotChecked, undecidedRows(rep.Book, units, l.PinPath)...)
	out.NotChecked = append(out.NotChecked, placesSaid(rep.Book, l.Pin.Places, out.Groups)...)
	for _, row := range uncomposedBases(rep.Book, loginsThen(names.Mask)) {
		out.NotChecked = append(out.NotChecked, row.Msg)
	}
	out.Warnings = append(out.Warnings, eachPublisherWarnings(ctx, p, l, got, ProjectAsk{Releases: ask.Releases, NamesFile: ask.NamesFile}, loginsThen(names.Mask))...)
	pkg, err := packageWarnings(ctx, p.Tree, l, ask.Files.Lock, names)
	if err != nil {
		return none, err
	}
	out.Warnings = append(out.Warnings, pkg...)
	out.Holds = statusHolds(p, l, ask.Files, ask.Contracts, rep.Book, loginsThen(names.Mask))
	if out.ProjectChecks, err = heldIn(ctx, p, l, asked, rep.Book, &pluginsShut{got}); err != nil {
		return none, err
	}
	left, lines, err := statusLeft(ctx, p, l, asked, rep.Book, got)
	if err != nil {
		return none, err
	}
	out.RulesLeft, out.NotChecked = left, append(out.NotChecked, lines...)
	return out, nil
}

// withState is in with this machine's state file, where there is one, or why it
// could not be read.
func withState(p port.Ports, l project.Loaded, in project.StatusInput, ask StatusAsk) project.StatusInput {
	in.StatePath = path.Join(l.Folder, ask.Files.State)
	data, err := p.Tree.Read(l.Root, in.StatePath)
	in.Present = !errors.Is(err, fs.ErrNotExist)
	if in.Present {
		if err == nil {
			in.State, err = parseState(p.Owned, ask.NamesFile, in.StatePath, data)
		}
		in.Unread = err
	}
	return in
}

// machineList is the state file's lists as status holds them, and the names
// masked in what it says.
type machineList struct {
	state *model.ProjectState
	names *format.Names
}

// withdrawnFor is in with what the withdrawn list says of the pinned release,
// read as check reads it (readWithdrawn): a state file that could not be read,
// or whose list could not be taken, leaves a row that says why and no list;
// otherwise the list that spoke is in, with the rows that say it speaks with
// a limit. A file that is this machine's own, with the date known, is made to
// hold the list read (WriteState, which leaves a file that says the same
// untouched), so the state file is the one write status makes.
func withdrawnFor(ctx context.Context, p port.Ports, l project.Loaded, in project.StatusInput, ask StatusAsk, machine machineList) project.StatusInput {
	state, names := machine.state, machine.names
	notChecked := func(why string) string { return project.NotCheckedWithdrawn + ": " + why }
	if in.Unread != nil {
		in.WithdrawnRows = []string{notChecked(in.Unread.Error())}
		return in
	}
	if ask.Files.State == "" {
		in.WithdrawnRows = []string{notChecked("no state file is named")}
		return in
	}
	s := &stateAt{file: in.StatePath, held: *state, present: in.Present, today: p.Clock.Now().UTC().Format(time.DateOnly), names: names}
	if in.Present {
		tracked, err := trackedAt(ctx, l.Root, s.file, ask.OpenHistory)
		s.notOwn = notOwn(s.file, tracked, err)
	}
	own := s.held.For(l.Pin.Source)
	stale := project.Stale(s.file, own, s.present, s.today, ask.WithdrawnDays)
	list, asOf := s.held.Releases(l.Pin.Source), "as the list read on "+own.LastFetch+" says"
	if s.notOwn != "" || stale != "" {
		var rows model.ProjectCheck
		got, why := readWithdrawn(ctx, p, l, s, stale, &rows)
		for _, r := range rows.NotChecked {
			in.WithdrawnRows = append(in.WithdrawnRows, r.Msg)
		}
		if why != "" {
			in.WithdrawnRows = append(in.WithdrawnRows, notChecked(why))
			return in
		}
		list, asOf = got.releases, got.asOf
	}
	*state = s.held
	in.Withdrawn, in.WithdrawnAsOf = list, asOf
	return in
}

// skipDay is the day the lines of skip are judged on, "" for a pin with none:
// the clock is read only for them.
func skipDay(p port.Ports, l project.Loaded) string {
	if len(l.Pin.Skips) == 0 {
		return ""
	}
	return p.Clock.Now().UTC().Format(time.DateOnly)
}
