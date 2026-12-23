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
// deeper one is a fixture, and so are two of them. Both at one depth are
// refused, so neither is half read.
func findBook(tree port.Tree, root model.Root) (bookAt, error) {
	tables, terr := format.FindTables(tree, root, contract.TableFiles()["rulebook"])
	old, oerr := format.Find(tree, root)
	// found says the finder met the form: one folder of it, or two at a depth.
	found := func(err error) bool { return err == nil || errors.Is(err, format.ErrTwoBooks) }
	switch {
	case !found(terr) && !errors.Is(terr, format.ErrNoBook):
		return bookAt{}, fmt.Errorf("%w", terr) // the words are the finder's own
	case !found(oerr) && !errors.Is(oerr, format.ErrNoBook):
		return bookAt{}, fmt.Errorf("%w", oerr)
	case found(terr) && (!found(oerr) || deeper(tables) < deeper(old)):
		return oneBook(bookAt{dir: tables, tables: true}, terr)
	case !found(terr) || deeper(old) < deeper(tables):
		return oneBook(bookAt{dir: old}, oerr)
	}
	return bookAt{}, fmt.Errorf("%w: %s and %s; keep one", errBothForms, bookAt{tables, true}.identity(), bookAt{dir: old}.identity())
}

// oneBook is the book at b as its form's finder answered it.
func oneBook(b bookAt, err error) (bookAt, error) {
	switch {
	case errors.Is(err, format.ErrTwoBooks):
		return bookAt{}, fmt.Errorf("%w", err)
	case err != nil:
		return b, fmt.Errorf("%w", err)
	}
	return b, nil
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
		l, err := format.LoadTables(ctx, tree, root, b.dir, format.TableStore{Load: storeLoad(p), Value: jsonValue, Schema: p.Schema}, contract.MaxDocument)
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
	// moving says the base holds the old form and HEAD the tables.
	moving bool
}

// gateBooks reads the books the gate judges, the merge base's and HEAD's, and
// answers the gate's input as far as they give it, with HEAD's book. A gate
// with Gone set judges nothing else.
//
// A merge base in the old form under a HEAD in tables is the change that moves
// a project over, and a merge base the store refuses is one only a later change
// can mend. Neither book is compared with HEAD's, and a notice says so; the
// lines of its history and its folder are still held. A move back to the old
// form is refused.
func gateBooks(ctx context.Context, p port.Ports, ask CheckAsk, s sides, out *model.RulebookCheck) (release.GateIn, format.Loaded, *model.Refusal, error) {
	var in release.GateIn
	var none format.Loaded
	was, wasErr := findBook(s.at, ask.Root)
	if wasErr != nil && !noOneBook(wasErr) {
		return in, none, nil, fmt.Errorf("the merge base's rulebook could not be read: %w", wasErr)
	}
	now, nowErr := findBook(s.head, ask.Root)
	switch {
	case wasErr != nil:
		// No book, or two: there is no one base book to hold HEAD to.
		in.NoBase = true
	case nowErr == nil && was.tables && !now.tables:
		r, err := model.NewRefusal(model.Refused, "the base "+s.base+" holds the rulebook as tables, and HEAD holds it in the old form", nil, "keep the rulebook as tables")
		if err != nil {
			err = fmt.Errorf("make the refusal: %w", err)
		}
		return in, none, &r, err
	default:
		s.moving = nowErr == nil && !was.tables && now.tables
		notice, err := baseBook(ctx, p, ask, s, was, &in)
		if err != nil {
			return in, none, nil, err
		}
		if notice != nil {
			out.Validation.Notices = append(out.Validation.Notices, *notice)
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
	if wasErr == nil && now.dir != was.dir {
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

// baseBook gives the gate the merge base's book at was and its history. A book
// that is not compared with HEAD's, the old form under a move or one that is
// refused, leaves the gate the lines of its history alone and answers the
// notice that says why. The notice quotes what a refusal does, so it is said
// under the names mask.
func baseBook(ctx context.Context, p port.Ports, ask CheckAsk, s sides, was bookAt, in *release.GateIn) (*model.Notice, error) {
	why := "the base " + s.base + " holds the rulebook in the old form, so nothing is compared with it; the next check does"
	if !s.moving {
		l, err := was.read(ctx, p, s.at, ask.Root)
		switch {
		case errors.Is(err, port.ErrRulebookRefused) || errors.Is(err, format.ErrBadTables):
			why = "the rulebook of the base " + s.base + " is refused (" + err.Error() + "), so HEAD's is not compared with it"
		case err != nil:
			return nil, fmt.Errorf("the merge base's rulebook could not be read: %w", err)
		default:
			in.Base, in.Tables = l.Compared(), was.tables
			return nil, histories(ctx, p, ask, s.at, join(was.dir, format.HistoryFile), in)
		}
	}
	in.NoBase, in.GoneFile = true, was.identity()
	kept, err := readOr(s.at, ask.Root, join(was.dir, format.HistoryFile))
	if err != nil {
		return nil, err
	}
	in.Kept = kept
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, err
	}
	return &model.Notice{Entity: textSaid(names, was.identity()), Msg: textSaid(names, why)}, nil
}

// identityFile is the file the report's rulebook says who it is in.
func (r BookReport) identityFile() string { return bookAt{dir: r.Dir, tables: r.tables}.identity() }
