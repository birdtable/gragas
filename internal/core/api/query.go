package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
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
	a, err := guarded(ctx, rb, repo, q, name, files)
	_, refused := errors.AsType[*QueryRefused](err)
	_, setting := errors.AsType[*settingRefused](err)
	if refused && !setting && name != "" && readsAProject(ctx, p.Store, tables, q, name, files) {
		err = &queryNotReady{msg: "the query reads what applies to a project, and this folder holds a rulebook and no project"}
	}
	a.Dir = dir
	return a, err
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
	return err == nil
}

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
	rb, missing, err := LoadFacts(ctx, p, start, ask.Files, tables, named)
	if err != nil {
		return model.QueryAnswer{}, storeNotReady(err)
	}
	if err := wholeBook(ctx, rb); err != nil {
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	own, err := projectFS(p.Tree, l.Root, l.Folder)
	if err != nil {
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	a, err := guarded(ctx, rb, own, q, name, files)
	a.Dir, a.Release, a.Missing = dir, l.Pin.Version, missing
	return a, err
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

// guarded resolves the settings of the call, runs q on rb, closes rb, and
// holds the answer to the size guard.
func guarded(ctx context.Context, rb port.Rulebook, own fs.FS, q model.QueryAsk, name string, files []string) (model.QueryAnswer, error) {
	settings, findings, err := SettingsInForce(ctx, rb, own, q.Flags)
	if err != nil {
		if refused, ok := errors.AsType[*settingRefused](err); ok {
			err = &QueryRefused{Err: err, Msg: refused.Msg}
		}
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	rows, err := selected(ctx, rb, q, name, files)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	if q.Offset > len(rows.Rows) {
		return model.QueryAnswer{}, &QueryUsage{Msg: fmt.Sprintf("--offset %d is past the answer, which has %s", q.Offset, model.Plural(len(rows.Rows), "row"))}
	}
	a := model.QueryAnswer{Findings: findings}
	a.Rows, a.Cut = asking.Guard(rows, q.Offset, settings.SizeGuard.Value)
	return a, nil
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

// holdNext marks a cut whose next command would hold a listed name: the
// command repeats what was typed, and one with a name hidden would not run.
func holdNext(names *format.Names, q model.QueryAsk, cut *model.QueryCut) {
	if names == nil || cut == nil {
		return
	}
	typed := append([]string{q.SQL}, q.Files...)
	for _, v := range q.Params {
		typed = append(typed, v.Name+"="+v.Value)
	}
	cut.NextHidden = slices.ContainsFunc(typed, func(s string) bool { return names.Mask(s) != s })
}

// maskQueryErr is err with each name of the list hidden, also in the words of a
// refusal, which a command prints by themselves: the engine's can quote a row.
func maskQueryErr(names *format.Names, err error) error {
	if usage, ok := errors.AsType[*QueryUsage](err); ok && names != nil {
		return &QueryUsage{Msg: names.Mask(usage.Msg)}
	}
	if refused, ok := errors.AsType[*QueryRefused](err); ok && names != nil {
		return &QueryRefused{Msg: names.Mask(refused.Msg), Err: maskErr(names, refused.Err)}
	}
	return maskErr(names, err)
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
	return "gragas version"
}

// selected runs q on rb, every value bound, and closes rb. name is the saved
// query q is, "" for a SELECT that was typed.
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
		return model.StoreRows{}, errors.Join(notAnswered(ctx, err), rb.Close())
	}
	if err := rb.Close(); err != nil {
		return model.StoreRows{}, fmt.Errorf("close the store: %w", err)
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
