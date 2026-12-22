package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// errBothForms is a tree that holds the rulebook both as tables and in the old
// form. It is one kind of holding more than one rulebook.
var errBothForms = fmt.Errorf("%w: the rulebook is there in both forms", format.ErrTwoBooks)

// bookAt is where a tree holds its rulebook and in which form.
type bookAt struct {
	dir    string
	tables bool
}

// identity is the file that makes the folder a rulebook.
func (b bookAt) identity() string {
	if b.tables {
		return join(b.dir, contract.TableFiles()["rulebook"])
	}
	return join(b.dir, format.IdentityFile)
}

// findBook finds the rulebook of the tree at root, in either form, without
// reading it. Of the two forms the shallower wins, as among books of one form: a
// deeper one is a fixture. Both at one depth are refused, so neither is half
// read.
func findBook(tree port.Tree, root model.Root) (bookAt, error) {
	tables, terr := format.FindTables(tree, root, contract.TableFiles()["rulebook"])
	old, oerr := format.Find(tree, root)
	switch {
	case terr != nil && !errors.Is(terr, format.ErrNoBook):
		return bookAt{}, fmt.Errorf("%w", terr) // the words are the finder's own
	case terr != nil:
		if oerr != nil {
			return bookAt{dir: old}, fmt.Errorf("%w", oerr)
		}
		return bookAt{dir: old}, nil
	case errors.Is(oerr, format.ErrNoBook):
		return bookAt{dir: tables, tables: true}, nil
	case oerr != nil:
		return bookAt{}, fmt.Errorf("%w", oerr)
	case deeper(tables) < deeper(old):
		return bookAt{dir: tables, tables: true}, nil
	case deeper(old) < deeper(tables):
		return bookAt{dir: old}, nil
	}
	return bookAt{}, fmt.Errorf("%w: %s and %s; keep one", errBothForms, bookAt{tables, true}.identity(), bookAt{dir: old}.identity())
}

// bookToLoad is findBook for a load: a tree with no book is left to the loader,
// which says what it looked for.
func bookToLoad(tree port.Tree, root model.Root) (bookAt, error) {
	at, err := findBook(tree, root)
	if errors.Is(err, format.ErrNoBook) {
		return at, nil
	}
	return at, err
}

// deeper is how many folders down dir is.
func deeper(dir string) int {
	if dir == "" {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

// read loads the book at b from tree, by the one loader its form has.
func (b bookAt) read(ctx context.Context, p port.Ports, tree port.Tree, root model.Root) (format.Loaded, error) {
	if b.tables {
		l, err := format.LoadTables(ctx, tree, root, b.dir, format.TableStore{Load: storeLoad(p), Value: jsonValue}, contract.MaxDocument)
		if err != nil {
			return l, fmt.Errorf("the tables: %w", err)
		}
		return l, nil
	}
	l, err := format.Load(ctx, tree, p.Schema, root)
	if err != nil {
		return l, fmt.Errorf("%w", err)
	}
	return l, nil
}

// sides are the two trees check compares and the name of the merge base.
type sides struct {
	at, head port.Tree
	base     string
}

// gateBooks reads the books the gate judges, the merge base's and HEAD's, and
// answers the gate's input as far as they give it, with HEAD's book. A gate
// with Gone set judges nothing else.
//
// A merge base in the old form under a HEAD in tables is the change that moves
// a project over: nothing is compared with it, and a notice says so. The other
// way round is refused.
func gateBooks(ctx context.Context, p port.Ports, ask CheckAsk, s sides, out *model.RulebookCheck) (release.GateIn, format.Loaded, *model.Refusal, error) {
	var in release.GateIn
	var none format.Loaded
	was, wasErr := findBook(s.at, ask.Root)
	if wasErr != nil && !noOneBook(wasErr) {
		return in, none, nil, fmt.Errorf("the merge base's rulebook could not be read: %w", wasErr)
	}
	now, nowErr := findBook(s.head, ask.Root)
	moving := wasErr == nil && nowErr == nil && !was.tables && now.tables
	switch {
	case wasErr != nil:
		// No book, or two: there is no one base book to hold HEAD to.
		in.NoBase = true
	case moving:
		in.NoBase = true
		out.Validation.Notices = append(out.Validation.Notices, model.Notice{
			Entity: now.identity(),
			Msg:    "the base " + s.base + " holds the rulebook in the old form, so nothing is compared with it; the next check does",
		})
	case nowErr == nil && was.tables && !now.tables:
		r, err := model.NewRefusal(model.Refused, "the base "+s.base+" holds the rulebook as tables, and HEAD holds it in the old form", nil, "keep the rulebook as tables")
		if err != nil {
			err = fmt.Errorf("make the refusal: %w", err)
		}
		return in, none, &r, err
	default:
		l, err := was.read(ctx, p, s.at, ask.Root)
		if err != nil {
			return in, none, nil, fmt.Errorf("the merge base's rulebook could not be read: %w", err)
		}
		in.Base = l.Book
		if err := histories(ctx, p, ask, s.at, join(was.dir, format.HistoryFile), &in); err != nil {
			return in, none, nil, err
		}
	}
	if noOneBook(nowErr) && !in.NoBase {
		// The working folder holds one, HEAD none or two: committed so.
		in.Gone, in.GoneFile = "HEAD "+holds(nowErr), was.identity()
		return in, none, nil, nil
	}
	if nowErr != nil {
		return in, none, nil, fmt.Errorf("HEAD's rulebook could not be read: %w", nowErr)
	}
	if !in.NoBase && now.dir != was.dir {
		// The shallowest book wins, so a branch can move the book by adding a
		// shallower one: the gate judges the one book of the merge base.
		in.Gone, in.GoneFile = "HEAD's rulebook is "+now.identity()+", so the old one is no longer judged", was.identity()
		return in, none, nil, nil
	}
	l, err := now.read(ctx, p, s.head, ask.Root)
	if err != nil {
		return in, none, nil, fmt.Errorf("HEAD's rulebook could not be read: %w", err)
	}
	return in, l, nil, nil
}

// identityFile is the file the report's rulebook says who it is in.
func (r BookReport) identityFile() string { return bookAt{dir: r.Dir, tables: r.tables}.identity() }
