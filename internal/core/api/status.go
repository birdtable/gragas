package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"time"

	"github.com/birdtable/gragas/internal/core/link"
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
}

// StatusAt finds the project the working folder start is in, with the pin at
// pinFile, and says what applies to it. A project with an open run is
// ErrOpenRecord, asked before its files are read. A project that is not there
// to load, and a rulebook that cannot be read against the pin, are
// ErrNotReady. It writes nothing and reaches no network.
func StatusAt(ctx context.Context, p port.Ports, start, pinFile string, ask StatusAsk) (model.ProjectStatus, error) {
	var none model.ProjectStatus
	l, err := project.Load(ctx, p.Tree, p.FileNames, p.Remote, start, pinFile)
	if err != nil {
		return none, projectNotReady(err)
	}
	if err := refuseOpenRun(ctx, p, l.Root); err != nil {
		return none, err
	}
	if l.Records, err = project.ReadRecords(p.Tree, l, project.Names(ask.Files)); err != nil {
		return none, projectNotReady(err)
	}
	rep, err := pinnedBook(ctx, p, l, "")
	if err != nil {
		return none, err
	}
	grid, err := proof.Read(p.Tree, l.Rulebook, rep.Dir, gridDecoder(p, ask.Contracts))
	if err != nil {
		return none, fmt.Errorf("read the proof grid: %w", err)
	}
	held, err := link.Derive(rep.Book, proof.Truths(rep.Book, grid.Cells), model.Chain{})
	if err != nil {
		return none, fmt.Errorf("%w: %w", ErrNotReady, err)
	}
	in := project.StatusInput{
		Loaded: l, Book: rep.Book, Held: held, Engine: ask.Engine,
	}
	if ask.Files.State != "" {
		in.StatePath = path.Join(l.Folder, ask.Files.State)
		data, err := p.Tree.Read(l.Root, in.StatePath)
		in.Present = !errors.Is(err, fs.ErrNotExist)
		if in.Present {
			if err == nil {
				in.State, err = project.ParseState(in.StatePath, data)
			}
			in.Unread = err
		}
	}
	switch {
	case in.Unread != nil:
		in.WithdrawnWhy = in.Unread.Error()
	case l.Pin.Version != "":
		today := p.Clock.Now().UTC().Format(time.DateOnly)
		s := stateAt{file: in.StatePath, held: in.State, present: in.Present, today: today}
		stale := project.Stale(s.file, s.held, s.present, today, ask.WithdrawnDays)
		in.WithdrawnWhy = withdrawnWhy(s, stale, l.Pin.Version)
	}
	return project.Status(in), nil
}
