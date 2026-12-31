package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Query answers q from the tables of the rulebook at root, which holds no
// project: a query of a project's tables is refused there. A rulebook kept as
// YAML is ErrOldForm, and one the store refuses is ErrNotReady. It writes
// nothing.
func Query(ctx context.Context, p port.Ports, root model.Root, namesFile string, contracts port.Schema, q model.QueryAsk) (model.QueryAnswer, error) {
	if err := ctx.Err(); err != nil {
		return model.QueryAnswer{}, err
	}
	names, _, err := readBookNames(p.Owned, namesFile)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	out, err := queryBook(ctx, p, root, contracts, q, names)
	return heldAnswer(names, q, out, ""), maskQueryErr(names, err)
}

func queryBook(ctx context.Context, p port.Ports, root model.Root, contracts port.Schema, q model.QueryAsk, names *format.Names) (model.QueryAnswer, error) {
	files, err := queryPaths(q.Files, "", "")
	if err != nil {
		return model.QueryAnswer{}, err
	}
	if err := refuseOpenRun(ctx, p, root); err != nil {
		return model.QueryAnswer{}, err
	}
	ctx = askedCopy(ctx, p.Tree, root, "", q.Flags)
	dir, tables, err := bookTables(p.Tree, root)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	q, name, err := namedQuery(p.Assets, tables, q)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	facts, proofs, uncounted, err := bookStandingFiles(ctx, p, root, contracts)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	history, err := bookHistoryFiles(p.Tree, root, dir)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	tables = append(append(tables, facts...), history...)
	rb, err := loadOwnTables(ctx, p.Store, tables)
	if err != nil {
		return model.QueryAnswer{}, storeNotReady(err)
	}
	repo, err := p.Tree.FS(root)
	if err != nil {
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	if q.Rules {
		return model.QueryAnswer{}, errors.Join(&model.QueryRefused{Msg: "the rules for a file are asked in a project, which says what its packages are; this folder holds a rulebook"}, rb.Close())
	}
	a, err := guarded(ctx, rb, repo, namedAsk{q: q, name: name, files: files, names: names}, nil)
	_, refused := errors.AsType[*model.QueryRefused](err)
	_, setting := errors.AsType[*settingRefused](err)
	if refused && !setting && name != "" && readsAProject(ctx, p.Store, tables, q, name, files) {
		err = &queryNotReady{msg: "the query reads what applies to a project, and this folder holds a rulebook and no project"}
	}
	a.Dir = dir
	if err == nil && proofs {
		if a.Unaged, err = readsStanding(ctx, p.Store, q, files); err != nil {
			return model.QueryAnswer{}, errors.Join(err, rb.Close())
		}
	}
	if err == nil {
		err = saidIfRead(ctx, p.Store, q, files, model.QueryUnheld{Trials: uncounted}, &a)
	}
	return closed(rb, a, err)
}

// readsStanding says whether q reads a rule's standing, which a proof decides:
// it does not when it runs in a store that has every other table and view,
// with no row in any. The other standing tables hold nothing a proof decides. Asked as readsTags asks.
func readsStanding(ctx context.Context, s port.Store, q model.QueryAsk, files []string) (bool, error) {
	views := slices.DeleteFunc(link.Definitions(), func(d port.Definition) bool { return d.Name == "rule_standing" })
	return readsFrom(ctx, s, q, files, "binding_proofs", views)
}

// readsFrom says whether q does not run in a store that has views and every
// table but table, with no row in any.
func readsFrom(ctx context.Context, s port.Store, q model.QueryAsk, files []string, table string, views []port.Definition) (bool, error) {
	tables := slices.DeleteFunc(slices.Concat(contract.Tables(), contract.ProjectTables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables()), func(t contract.Table) bool {
		return t.Name == table
	})
	rb, err := s.Load(ctx, tables, nil, views, nil)
	if err != nil {
		return true, fmt.Errorf("load a store with no %s: %w", table, err)
	}
	_, stopped := selected(ctx, rb, q, "", files)
	if err := errors.Join(ctx.Err(), rb.Close()); err != nil {
		return true, fmt.Errorf("ask a store with no %s: %w", table, err)
	}
	return stopped != nil, nil
}

// readsAProject reports whether q, which the rulebook's tables alone did not
// answer, is answered once a project's tables and views are there too, with no
// row of a project in them.
func readsAProject(ctx context.Context, s port.Store, book []model.StoreFile, q model.QueryAsk, name string, files []string) bool {
	rb, err := s.Load(ctx, slices.Concat(contract.Tables(), contract.ProjectTables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables()), contract.TableChecks(), link.Definitions(), book)
	if err != nil {
		return false
	}
	_, err = selected(ctx, rb, q, name, files)
	return errors.Join(err, rb.Close()) == nil
}

// closed is a, or err, once rb is closed: no answer goes out with an error.
func closed(rb port.Rulebook, a model.QueryAnswer, err error) (model.QueryAnswer, error) {
	if cerr := rb.Close(); cerr != nil {
		err = errors.Join(err, fmt.Errorf("%w: %w", errNotClosed, cerr))
	}
	if err != nil {
		return model.QueryAnswer{}, err
	}
	return a, nil
}

// errNotClosed is a store that did not close: a fault of the machine, whatever
// the query ended on.
var errNotClosed = errors.New("close the store")

// QueryProject answers q from the rulebook the pin of the project at start
// names, as the lock holds it, and from the project's own packages and files.
// The paths of q are typed from the working folder. A project whose rulebook
// is not there as tables, all of its rules in them, is ErrNotReady: nothing is
// answered from a part of the rules. It writes nothing in the project.
func QueryProject(ctx context.Context, p port.Ports, start, pinFile string, q model.QueryAsk, ask ProjectAsk) (model.QueryAnswer, error) {
	if err := ctx.Err(); err != nil {
		return model.QueryAnswer{}, err
	}
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	ask.further = true
	at := projectAt{start: start, pinFile: pinFile}
	out, err := queryProject(ctx, p, at, q, writingNothing(ask), names)
	// before the answer is held to its size, which measures the hook's text
	out.Unreleased = triedRun(p, ask.NamesFile, ask.Unreleased, at, names)
	out = heldAnswer(names, q, out, ask.Unreleased)
	return out, maskQueryErr(names, err)
}

// projectAt is where a project's query starts and the pin file it reads.
type projectAt struct{ start, pinFile string }

func queryProject(ctx context.Context, p port.Ports, at projectAt, q model.QueryAsk, ask ProjectAsk, names *format.Names) (model.QueryAnswer, error) {
	start, pinFile := at.start, at.pinFile
	l, err := loadAtLock(ctx, p, start, pinFile, ask)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	ctx = askedCopy(ctx, p.Tree, l.Root, l.Folder, q.Flags)
	here, err := hereOf(p.Tree, l.Root, start)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	files, err := queryPaths(q.Files, here, l.Folder)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	rel := files
	files, nested, err := ownFiles(p, l, q, files, names)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	dir, tables, joined, unheld, err := pinnedTables(ctx, p, l, ask)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	q, name, err := namedQuery(p.Assets, tables, q)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	named, err := onDisk(ctx, p.History, l, files)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	absent := withoutFile(p.Tree, l, files)
	facts, err := loadFacts(ctx, p, factsFrom{ask: ask, start: start, joined: joined}, ask.Files, tables, namedFiles{here: named, absent: absent})
	if err != nil {
		return model.QueryAnswer{}, storeNotReady(err)
	}
	var a model.QueryAnswer
	var own fs.FS
	if err = wholeBook(ctx, facts.rb, joined, l.BookName()); err == nil {
		own, err = projectFS(p.Tree, l.Root, l.Folder)
	}
	if err == nil {
		// A query that cannot be run says so first, whatever a package declares.
		if q.Rules {
			// the notes stand in front of what a hook prints, so the rules are cut with them there
			var more []string
			more, err = unchosenNotes(ctx, p, unchosen{l: l, ask: ask, rb: facts.rb, files: files, say: maskedShown(names)})
			nested = append(nested, more...)
			base := model.QueryAnswer{Dir: dir, Release: l.Pin.Version, SourceUnasked: l.Unasked, Nested: append(slices.Clip(nested), newNote(absent, rel, q.Files)...)}
			if err == nil {
				a, err = ruled(ctx, p.Assets, facts, own, filesAsk{q: q, files: files, names: names, base: base, folder: ask.Unreleased})
			}
		} else {
			a, err = guarded(ctx, facts.rb, own, namedAsk{q: q, name: name, files: files, names: names}, func(a model.QueryAnswer) (model.QueryAnswer, error) {
				return judged(ctx, p.Store, facts, q, files, a)
			})
		}
	}
	a.Dir, a.Release, a.Nested = dir, l.Pin.Version, append(nested, newNote(absent, rel, q.Files)...)
	a.SourceUnasked = l.Unasked
	a.LockedRead = facts.release
	if err == nil && !q.Rules {
		err = saidIfRead(ctx, p.Store, q, files, unheld, &a)
	}
	return closed(facts.rb, a, err)
}

// onDisk are those of files, paths from the project's folder, that are on disk.
// The facts take a named file HEAD does not hold and refuse one that is not
// there, so a file with no file yet goes to them by its path alone.
func onDisk(ctx context.Context, h port.History, l project.Loaded, files []string) ([]string, error) {
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = path.Join(l.Folder, f)
	}
	objects, err := h.WorkObjects(ctx, l.Root, paths)
	if err != nil {
		return nil, fmt.Errorf("the files on disk: %w", err)
	}
	var out []string
	for i, f := range files {
		if objects[i] != "" {
			out = append(out, f)
		}
	}
	return out, nil
}

// selected runs q on rb, every value bound. name is the saved query q is, ""
// for a SELECT that was typed or is judged.
func selected(ctx context.Context, rb port.Rulebook, q model.QueryAsk, name string, files []string) (model.StoreRows, error) {
	var params []any
	if files != nil {
		params = append(params, port.Named{Name: model.QueryFiles, Value: files})
	}
	for _, v := range q.Params {
		params = append(params, port.Named{Name: v.Name, Value: v.Value})
	}
	rows, err := rb.Select(ctx, q.SQL, params...)
	if err != nil {
		q.Files = files
		return model.StoreRows{}, notAnswered(ctx, q, err)
	}
	return ranked(name, rows)
}

// notAnswered is err, which the store answered q with, as the query's refusal:
// the caller typed the query, so what stops it is theirs to mend. A caller that
// stopped, or a closed store, is the run's failure. err is judged by its kind,
// never its text, which may hold a login in a form no check knows. An error of
// no known kind gets the names that have no match, or the general advice.
func notAnswered(ctx context.Context, q model.QueryAsk, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, port.ErrClosed):
		return fmt.Errorf("run the query: %w", port.ErrClosed)
	case errors.Is(err, port.ErrReachesFile):
		return &model.QueryRefused{Err: port.ErrReachesFile, Msg: "the query was refused: it needs more memory than a query may take, or it reads a file or an address, which no query may; ask for fewer rows, columns or files"}
	case errors.Is(err, port.ErrNotSelect):
		return &model.QueryRefused{Err: port.ErrNotSelect, Msg: "a query is one SELECT that only reads the tables: it parses, it changes nothing, it opens no file and no address, and it calls no function that runs other SQL"}
	case errors.Is(err, context.DeadlineExceeded):
		return outOfTime(q, err)
	}
	if stop, ok := errors.AsType[*model.QueryStopped](err); ok {
		return &model.QueryRefused{Msg: shownWhy(q, stop.Why)}
	}
	if names := unmatched(q); names != "" {
		return &model.QueryRefused{Msg: "the query was not run; " + names}
	}
	return &model.QueryRefused{Msg: "the query was not run; check that each $name in it has a value and that each value has its $name: " + wordsHidden}
}
