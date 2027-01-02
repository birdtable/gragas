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

// ErrOldForm is a rulebook kept as YAML, which is read by nothing. It is not
// ErrNoBook: the folder holds a rulebook, and no command may take it for one
// that holds none.
var ErrOldForm = errors.New("gragas reads a rulebook from its JSON tables, and this one is kept as YAML")

// bookAt is where a tree holds its rulebook and in which form.
type bookAt struct {
	dir    string
	tables bool
}

// identity is the file that makes the folder a rulebook.
func (b bookAt) identity() string {
	if b.tables {
		return join(b.dir, format.RulebookFile)
	}
	return join(b.dir, format.IdentityFile)
}

// findBook finds the rulebook of the tree at root, in either form, without
// reading it. Of the two forms the shallower wins, as among books of one form: a
// deeper one is a fixture, and so are two of them. Both at one depth are
// refused, so neither is half read. One book of the old form is answered with
// ErrOldForm, naming its file and the way out.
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
		b, err := oneBook(bookAt{dir: old}, oerr)
		if err == nil {
			err = fmt.Errorf("%w (%s): write it as tables, rulebook.json and its .jsonl files, and remove %s", ErrOldForm, b.identity(), b.identity())
		}
		return b, err
	}
	return bookAt{}, fmt.Errorf("%w: %s and %s; keep one", errBothForms, bookAt{tables, true}.identity(), bookAt{dir: old}.identity())
}

// HoldsBook is whether a command finds one book it may read in the folder at
// root or below it. It looks for the identity files and loads nothing.
func HoldsBook(tree port.Tree, root model.Root) bool {
	_, err := findBook(tree, root)
	return err == nil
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

// deeper is how many folders down dir is.
func deeper(dir string) int {
	if dir == "" {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

// read loads the tables of the book at b from tree.
func (b bookAt) read(ctx context.Context, p port.Ports, tree port.Tree, root model.Root) (format.Loaded, error) {
	l, err := format.LoadTables(ctx, tree, root, b.dir, format.TableStore{Load: ownLoad(p), Value: jsonValue, Schema: p.Schema}, contract.MaxDocument)
	if err != nil {
		return l, fmt.Errorf("the tables: %w", err)
	}
	return l, nil
}

// sides are the two trees check compares and the name of the merge base.
type sides struct {
	at, head port.Tree
	base     string
}

// gateBooks reads the books the gate judges, the merge base's and HEAD's, gives
// in what they hold of the gate's input, and answers HEAD's book. A gate with
// Gone set judges nothing else.
//
// A merge base in the old form under a HEAD in tables is the change that moves
// a project over, and a merge base the store refuses is one only a later change
// can mend. Neither book is compared with HEAD's, and a notice says so; the
// lines of its history and its folder are still held. Where the tip of the
// base ref holds a book that reads, such a merge base is refused instead: the
// merge of the base ref gives one that can be compared with. A move back to the
// old form is refused.
func gateBooks(ctx context.Context, p port.Ports, ask CheckAsk, s sides, in *release.GateIn, out *model.RulebookCheck) (format.Loaded, *model.Refusal, error) {
	var none format.Loaded
	was, wasErr := findBook(s.at, ask.Root)
	// The base's book is there to be held to, though nothing reads it.
	if errors.Is(wasErr, ErrOldForm) {
		wasErr = nil
	}
	if wasErr != nil && !noOneBook(wasErr) {
		return none, nil, fmt.Errorf("the merge base's rulebook could not be read: %w", wasErr)
	}
	now, nowErr := findBook(s.head, ask.Root)
	switch {
	case wasErr != nil:
		// No book, or two: there is no one base book to hold HEAD to.
		in.NoBase = true
	case was.tables && errors.Is(nowErr, ErrOldForm):
		r, err := model.NewRefusal(model.Refused, "the base "+s.base+" holds the rulebook as tables, and HEAD holds it in the old form", nil, "keep the rulebook as tables")
		if err != nil {
			err = fmt.Errorf("make the refusal: %w", err)
		}
		return none, &r, err
	default:
		notice, ref, err := baseBook(ctx, p, ask, s, was, in)
		if ref != nil || err != nil {
			return none, ref, err
		}
		if notice != nil {
			out.Validation.Notices = append(out.Validation.Notices, *notice)
		}
	}
	if noOneBook(nowErr) && !in.NoBase {
		// The working folder holds one, HEAD none or two: committed so.
		in.Gone, in.GoneFile = "HEAD "+holds(nowErr), was.identity()
		return none, nil, nil
	}
	if nowErr != nil {
		return none, nil, fmt.Errorf("HEAD's rulebook could not be read: %w", nowErr)
	}
	if wasErr == nil && now.dir != was.dir {
		// The shallowest book wins, so a branch can move the book by adding a
		// shallower one: the gate judges the one book of the merge base.
		in.Gone, in.GoneFile = "HEAD's rulebook is "+now.identity()+", so the old one is no longer judged", was.identity()
		return none, nil, nil
	}
	l, err := now.read(ctx, p, s.head, ask.Root)
	if err != nil {
		return none, nil, fmt.Errorf("HEAD's rulebook could not be read: %w", err)
	}
	return l, nil, nil
}

// unheldNote says what nothing looks for where the merge base's book is not
// compared with HEAD's.
const unheldNote = ": rules and governance changed with no entry in the history, and a pin taken away, are not looked for, and a person must read this change for them"

// baseBook gives the gate the merge base's book at was and its history. A book
// that is not compared with HEAD's, the old form under a move or one that is
// refused, is refused where the base ref's tip holds one that reads. Where the
// tip holds none, it leaves the gate the lines of its history alone and answers
// the notice that says why. The notice and the refusal quote what a book's
// refusal does, so they are said under the names mask.
func baseBook(ctx context.Context, p port.Ports, ask CheckAsk, s sides, was bookAt, in *release.GateIn) (*model.Notice, *model.Refusal, error) {
	why := "the base " + s.base + " holds the rulebook in the old form"
	refused := false
	if was.tables {
		l, err := was.read(ctx, p, s.at, ask.Root)
		switch {
		case notRead(err):
			why, refused = "the rulebook of the base "+s.base+" is refused ("+err.Error()+")", true
		case err != nil:
			return nil, nil, fmt.Errorf("the merge base's rulebook could not be read: %w", err)
		default:
			in.Base, in.Tables = l.Book, true
			return nil, nil, histories(ctx, p, ask, s.at, join(was.dir, format.HistoryFile), in)
		}
	}
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	reads, err := tipReads(ctx, p, ask)
	if err != nil {
		return nil, nil, err
	}
	if reads {
		r, err := model.NewRefusal(model.Refused, textSaid(names, why+", and "+ask.BaseRef+" holds one that reads"), nil,
			textSaid(names, "merge "+ask.BaseRef+" into the branch and check again"))
		if err != nil {
			return nil, nil, fmt.Errorf("make the refusal: %w", err)
		}
		return nil, &r, nil
	}
	if refused {
		why += ", so HEAD's is not compared with it"
	} else {
		why += ", so nothing is compared with it"
	}
	in.NoBase, in.GoneFile = true, was.identity()
	kept, err := readOr(s.at, ask.Root, join(was.dir, format.HistoryFile))
	if err != nil {
		return nil, nil, err
	}
	in.Kept = kept
	return &model.Notice{Entity: textSaid(names, was.identity()), Msg: textSaid(names, why+unheldNote)}, nil, nil
}

// notRead is whether err is a book that is refused, and not one that could not
// be reached.
func notRead(err error) bool {
	return errors.Is(err, port.ErrRulebookRefused) || errors.Is(err, format.ErrBadTables)
}

// tipReads is whether the tip of the base ref holds one rulebook, as tables,
// that is not refused.
func tipReads(ctx context.Context, p port.Ports, ask CheckAsk) (bool, error) {
	tip, err := newRevTree(ctx, p.Tree, p.History, ask.Root, ask.BaseRef, false)
	if err != nil {
		return false, err
	}
	at, err := findBook(tip, ask.Root)
	switch {
	case errors.Is(err, ErrOldForm) || noOneBook(err):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("the rulebook of %s could not be read: %w", ask.BaseRef, err)
	}
	_, err = at.read(ctx, p, tip, ask.Root)
	switch {
	case notRead(err):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("the rulebook of %s could not be read: %w", ask.BaseRef, err)
	}
	return true, nil
}

// identityFile is the file the report's rulebook says who it is in.
func (r BookReport) identityFile() string { return bookAt{dir: r.Dir, tables: r.tables}.identity() }
