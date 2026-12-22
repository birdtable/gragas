package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// QueryRefused is a query that is not answered: a path no file of the project
// can have, or a statement the store does not run. It ends refused.
type QueryRefused struct {
	Msg string
	Err error
}

func (e *QueryRefused) Error() string { return e.Msg }
func (e *QueryRefused) Unwrap() error { return e.Err }

// Query answers q from the tables of the rulebook at root, which holds no
// project: a query of a project's tables is refused there. A rulebook kept in
// the old form is ErrNotReady, since the store reads tables alone, and so is
// one the store refuses. It writes nothing.
func Query(ctx context.Context, p port.Ports, root model.Root, namesFile string, q model.QueryAsk) (model.QueryAnswer, error) {
	if err := ctx.Err(); err != nil {
		return model.QueryAnswer{}, err
	}
	names, _, err := readBookNames(p.Owned, namesFile)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	out, err := queryBook(ctx, p, root, q)
	holdNext(names, q, out.Cut)
	return maskAnswer(names, out), maskQueryErr(names, err)
}

func queryBook(ctx context.Context, p port.Ports, root model.Root, q model.QueryAsk) (model.QueryAnswer, error) {
	files, err := queryPaths(q.Files, "", "")
	if err != nil {
		return model.QueryAnswer{}, err
	}
	if err := refuseOpenRun(ctx, p, root); err != nil {
		return model.QueryAnswer{}, err
	}
	dir, tables, err := bookTables(p.Tree, root, "the rulebook")
	if err != nil {
		return model.QueryAnswer{}, err
	}
	q, name, err := namedQuery(p.Assets, tables, q)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	rb, err := loadViews(ctx, p.Store, link.AsOffered(link.StandingDefinitions()), tables)
	if err != nil {
		return model.QueryAnswer{}, storeNotReady(err)
	}
	repo, err := p.Tree.FS(root)
	if err != nil {
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	a, err := guarded(ctx, rb, repo, q, name, files, nil)
	_, refused := errors.AsType[*QueryRefused](err)
	_, setting := errors.AsType[*settingRefused](err)
	if refused && !setting && name != "" && readsAProject(ctx, p.Store, tables, q, name, files) {
		err = &queryNotReady{msg: "the query reads what applies to a project, and this folder holds a rulebook and no project"}
	}
	a.Dir = dir
	return closed(rb, a, err)
}

// readsAProject reports whether q, which the rulebook's tables alone did not
// answer, is answered once a project's tables and views are there too, with no
// row of a project in them.
func readsAProject(ctx context.Context, s port.Store, book []model.StoreFile, q model.QueryAsk, name string, files []string) bool {
	rb, err := s.Load(ctx, slices.Concat(contract.Tables(), contract.ProjectTables(), contract.CopyTables()), contract.TableChecks(), link.AsOffered(link.Definitions()), book)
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
	out, err := queryProject(ctx, p, start, pinFile, q, ask)
	holdNext(names, q, out.Cut)
	return maskAnswer(names, out), maskQueryErr(names, err)
}

func queryProject(ctx context.Context, p port.Ports, start, pinFile string, q model.QueryAsk, ask ProjectAsk) (model.QueryAnswer, error) {
	l, err := loadAtLock(ctx, p, start, pinFile, ask)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	here, err := hereOf(p.Tree, l.Root, start)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	files, err := queryPaths(q.Files, here, l.Folder)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	dir, tables, err := pinnedTables(ctx, p, l, ask)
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
	facts, err := loadFacts(ctx, p, start, ask.Files, tables, named)
	if err != nil {
		return model.QueryAnswer{}, storeNotReady(err)
	}
	var a model.QueryAnswer
	var own fs.FS
	if err = wholeBook(ctx, facts.rb); err == nil {
		own, err = projectFS(p.Tree, l.Root, l.Folder)
	}
	if err == nil {
		// A query that cannot be run says so first, whatever a package declares.
		a, err = guarded(ctx, facts.rb, own, q, name, files, func(a model.QueryAnswer) (model.QueryAnswer, error) {
			return judged(ctx, p.Store, facts, q, files, a)
		})
	}
	a.Dir, a.Release = dir, l.Pin.Version
	return closed(facts.rb, a, err)
}

// projectFS reads the files of the project in folder below root.
func projectFS(tree port.Tree, root model.Root, folder string) (fs.FS, error) {
	repo, err := tree.FS(root)
	if err != nil || folder == "" || folder == "." {
		return repo, err
	}
	sub, err := fs.Sub(repo, folder)
	if err != nil {
		return nil, fmt.Errorf("read the project's folder %s: %w", folder, err)
	}
	return sub, nil
}

// onDisk are those of files, paths from the project's folder, that are on disk.
// The facts take a named file HEAD does not hold and refuse one that is not
// there, and a query of such a file answers no row of it instead.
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

// storeNotReady is a load's error: a rulebook the store refuses is one to mend
// first, and any other is the engine's own.
func storeNotReady(err error) error {
	if errors.Is(err, port.ErrRulebookRefused) {
		return &queryNotReady{msg: "the store refuses the rulebook: " + err.Error(), err: err}
	}
	return err
}

// queryNotReady is why a query found no rules ready to read. It matches
// ErrNotReady, whose words the closing word already says.
type queryNotReady struct {
	msg string
	err error // nil when nothing beneath failed
}

func (e *queryNotReady) Error() string        { return e.msg }
func (e *queryNotReady) Is(target error) bool { return target == ErrNotReady }
func (e *queryNotReady) Unwrap() error        { return e.err }

// QueryInforms says whether err, of Query or QueryProject, says only that the
// question has no answer yet: no project or rulebook, a release not fetched, a
// rulebook not all there as tables, or a manifest that names what its pin does
// not. A hook goes on after such an end. All else is a mistake in the line or a
// fault, a pin or a store that is broken and a pin whose source is no folder
// among them, and so is an error not known here.
func QueryInforms(err error) bool {
	if errors.Is(err, errNotClosed) || errors.Is(err, port.ErrUnavailable) {
		return false
	}
	if nr, ok := errors.AsType[*queryNotReady](err); ok {
		return nr.err == nil
	}
	if _, ok := errors.AsType[*project.NoSource](err); ok {
		return false
	}
	if _, ok := errors.AsType[*project.NotReady](err); ok {
		return true
	}
	if _, ok := errors.AsType[*project.Widened](err); ok {
		return true
	}
	return errors.Is(err, port.ErrNotFetched) || errors.Is(err, ErrNoBook)
}

// QueryNext is the line to type after a query that found no rules ready to
// read; pinned says a project's were asked, and line is the caller's line
// maker, as ProjectNext takes it.
func QueryNext(err error, pinned bool, line func([]string) (string, error)) string {
	if !pinned && errors.Is(err, port.ErrRulebookRefused) {
		return "gragas validate"
	}
	if next := ProjectNext(err, "gragas query", line); next != "" {
		return next
	}
	// The refusal names the manifest, with a listed name in its path hidden.
	if _, ok := errors.AsType[*project.Widened](err); ok {
		return "edit the manifest, then run gragas query"
	}
	return "gragas version"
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
		return model.StoreRows{}, notAnswered(ctx, err)
	}
	return ranked(name, rows)
}

// notAnswered is err, which the store answered a query with, as the query's
// refusal: the query was typed by the caller, so what stops it is theirs to
// mend. A caller that stopped, or a store that is closed, is the run's failure.
func notAnswered(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, port.ErrClosed):
		return fmt.Errorf("run the query: %w", err)
	case errors.Is(err, port.ErrNotSelect):
		return &QueryRefused{Err: err, Msg: "a query is one SELECT that only reads the tables: it parses, it changes nothing, it opens no file and no address, and it calls no function that runs other SQL"}
	case errors.Is(err, context.DeadlineExceeded):
		return &QueryRefused{Err: err, Msg: "the query ran longer than a query may"}
	}
	if stop, ok := errors.AsType[*model.QueryStopped](err); ok {
		if strings.Contains(stop.Why, link.StandingNotOffered) {
			return &QueryRefused{Err: err, Msg: link.StandingNotOffered}
		}
		return &QueryRefused{Err: err, Msg: stop.Why}
	}
	return &QueryRefused{Err: err, Msg: "the query was not run; check that each $name in it has a value and that each value has its $name: " + err.Error()}
}
