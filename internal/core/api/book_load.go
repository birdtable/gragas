package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrNotReady is a rulebook the engine cannot read yet, whose message names
// what is needed: a file in a format newer than this engine reads ends "not
// ready", naming both versions (store.schemas.2). The root ends the run on the
// word, exit code 4.
var ErrNotReady = port.ErrNotReady

// ErrNoBook is a repository with no rulebook.json, and ErrTwoBooks one with
// more than one.
var (
	ErrNoBook   = format.ErrNoBook
	ErrTwoBooks = format.ErrTwoBooks
)

// BookReport is a rulebook read from a repository: where its files are, what
// was read and what is wrong with it.
type BookReport struct {
	// Dir is the folder of rulebook.json below the root, "" for the root.
	Dir string
	// tables says the rulebook is kept as tables.
	tables bool
	// Book is the identity and the structure; a file with a finding is the
	// zero value.
	Book model.Book
	// say hides listed names in what proof cuts of the book's words, before
	// the cut; nil for a book loaded with no names file.
	say proof.Say
	// replaced are the rules of the rulebook a project's own rules take out.
	replaced []replacedRule
	// Findings are the problems, each entity "file:line" (or the file when
	// no line is known).
	Findings []model.Finding
	// Resolve returns the rule that has the id as its id or as an alias. It
	// is built once with the report; other contexts are handed it as an
	// argument and never import the loader.
	Resolve func(model.RuleID) (model.Rule, bool)
	// Notices are what the load says that is not a problem, such as a names
	// check that did not run and why, or a parent or an import the overlay
	// and import contracts were not checked against. A notice never changes
	// the closing word.
	Notices []model.Notice
	// Checkers are the checker-code declarations read from checkers/, the
	// rulebook's own and an import's by reference; a refused one is a
	// finding and not here.
	Checkers []model.Checker
	// Held is how many migrated rules the prose lint holds, each statement
	// still with the digest its conversion recorded.
	Held int
	// files are the table files of a rulebook kept as tables, as they were read.
	files []model.StoreFile
	// Refused is whether the store refused the rulebook's tables. Book is
	// then empty and one finding says why, so nothing is planned from it.
	Refused bool
	// prose says, beside the finding of the same index, whether the prose
	// lint made it: the one finding migrate's read-back counts, not refuses.
	prose []bool
	// namesAt is the index in Findings of each finding the names check made.
	namesAt []int
	// NamesOff is why the names check did not run, "" when it ran: no list
	// was named, the list is not there, or it holds no name. A caller whose
	// whole job is the check ends not ready on it; the notice says the same.
	NamesOff string
	// sites is where each rule is written, by entity (rule:<id>), as the
	// loader read it: check places a proof finding at its rule.
	sites map[string]format.Site
	// names is the private list the load read, nil for none: the project check
	// hands the same list to its repository checks, and reads none again.
	names *format.Names
	// clashed is where the later rule of each id two rules took is written:
	// the place of the finding the clash made, which fix offers a renumber for.
	clashed map[model.RuleID]format.Site
}

// LoadBook finds the one rulebook.json in the repository at root and reads its
// identity and structure through the Tree and Schema ports, and checks the
// overlay and import contracts. A file in a newer
// format is ErrNotReady; findings are in the report, not the error.
func LoadBook(ctx context.Context, p port.Ports, root model.Root) (BookReport, error) {
	return LoadBookNamed(ctx, p, root, "")
}

// LoadBookNamed is LoadBook with the names check on: namesFile is the absolute
// path of the private names list, which lies outside the repository and is read
// through the Tree's owned read. An empty path, a file that is not there, or
// one with no name in it turns the check off with a notice in the report. A
// pattern that does not compile, or a file another account owns or can write,
// ends ErrNotReady, since the check cannot say what it would have found.
func LoadBookNamed(ctx context.Context, p port.Ports, root model.Root, namesFile string) (BookReport, error) {
	return loadBookComposed(ctx, p, root, namesFile, nil)
}

// bookAsRead is loadBookComposed's reading.
func bookAsRead(ctx context.Context, p port.Ports, root model.Root, namesFile string, compose func(model.Book) (format.Composed, error)) (BookReport, error) {
	names, notice, err := readBookNames(p.Owned, namesFile)
	if err != nil {
		return BookReport{}, err
	}
	at, err := findBook(p.Tree, root)
	if err != nil {
		return BookReport{}, maskErr(names, err)
	}
	return loadTableBook(ctx, p, root, at.dir, heldNames{names, notice}, compose)
}

// note adds each of notices to the report, with its fix in its words.
func (r *BookReport) note(notices []format.Finding) {
	for _, n := range notices {
		msg := n.Msg
		if n.Fix != "" {
			msg += " (fix: " + n.Fix + ")"
		}
		file, line := placeOf(n)
		r.Notices = append(r.Notices, model.Notice{Entity: entityOf(n), Msg: msg, File: file, Line: line})
	}
}

// placeOf is the file and line f is about, from its fields: "" and 0 for the
// names check, which is about no file.
func placeOf(f format.Finding) (string, int) {
	if f.File == format.NamesNoticeFile {
		return "", 0
	}
	return f.File, max(f.Line, 0)
}

func entityOf(f format.Finding) string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return f.File
}

// checkerCode is what link reads of the rulebook's checker code: the listing
// of checkers/ below the rulebook's folder dir, every file in every scope,
// since a tool loads an untracked file as readily as a tracked one; and the
// checker code of the parent and the imports handed in. A rulebook with no
// checkers/ folder has none. written is each checker.yaml of an artifact's
// folder, for the names list: it declares nothing. Nothing is loaded or run.
func checkerCode(p port.Ports, root model.Root, dir string, b model.Book, composed format.Composed) (in link.CheckerCode, written []model.File, err error) {
	in = link.CheckerCode{Book: b}
	if composed.Parent != nil {
		in.Parent = &link.Imported{Rulebook: composed.Parent.Rulebook, Code: composed.Parent.CheckerCode}
	}
	for _, f := range composed.Imports {
		in.Imports = append(in.Imports, link.Imported{Rulebook: f.Rulebook, Code: f.CheckerCode})
	}
	if dir == "" {
		rows, err := checkerRowNames(p.Tree, root)
		if err != nil {
			return in, nil, err
		}
		in.Named = rows
	}
	base := path.Join(dir, model.CheckersDir)
	if _, err := p.Tree.Stat(root, base); errors.Is(err, fs.ErrNotExist) {
		return in, nil, nil
	} else if err != nil {
		return in, nil, err
	}
	entries, err := p.Tree.List(root, base, model.Every)
	if err != nil {
		return in, nil, err
	}
	for _, e := range entries {
		if e.Dir {
			continue
		}
		rel := strings.TrimPrefix(e.Path, dir+"/")
		if dir == "" {
			rel = e.Path
		}
		in.Listing = append(in.Listing, rel)
		if path.Base(rel) != model.CheckerFile || strings.Count(rel, "/") != 2 {
			continue
		}
		data, err := p.Tree.Read(root, e.Path)
		if err != nil {
			return in, nil, err
		}
		written = append(written, model.File{Path: rel, Data: data})
	}
	return in, written, nil
}

// inDir is each finding with its file below the rulebook's folder dir, as a
// finding's file is relative to the repository's root.
func inDir(dir string, found []model.Finding) []model.Finding {
	out := make([]model.Finding, 0, len(found))
	for _, f := range found {
		if f.File != "" && dir != "" {
			f.File = path.Join(dir, f.File)
			f.Entity = f.File
			if f.Line > 0 {
				f.Entity = fmt.Sprintf("%s:%d", f.File, f.Line)
			}
		}
		out = append(out, f)
	}
	return out
}
