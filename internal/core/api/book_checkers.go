package coreapi

// The checker code of a rulebook kept in tables: the rows of checkers.jsonl,
// and what a row that takes a check from another rulebook is held to.

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// tableCode is checkerCode for the rulebook l, kept in tables: its
// declarations are the rows of its table, and no file of checkers/ is one.
func tableCode(p port.Ports, root model.Root, l format.Loaded, composed format.Composed) (code link.CheckerCode, written []model.File, err error) {
	code, err = checkerCode(p, root, l.Dir, l.Book, composed)
	written = code.Files
	code.Files, code.Table, code.Rows = nil, release.CheckerTable, saidRows(l.Checkers)
	return code, written, err
}

// saidRows is a copy of rows with each cell a finding may write as
// release.SaidCell says it.
func saidRows(rows []model.CheckerRecord) []model.CheckerRecord {
	out := slices.Clone(rows)
	for i := range out {
		r := &out[i]
		r.Name, r.Tool = release.SaidCell(r.Name), release.SaidCell(r.Tool)
		r.Publisher, r.From = release.SaidCell(r.Publisher), release.SaidCell(r.From)
	}
	return out
}

// tableRows is the finding, if any, about the words of rows, the table of
// checker code in the rulebook's folder dir: what a project would refuse the
// release for.
func tableRows(dir string, rows []model.CheckerRecord) []format.Finding {
	err := release.CheckerRows(rows)
	if err == nil {
		return nil
	}
	return []format.Finding{{File: below(dir, release.CheckerTable), Msg: err.Error(), Fix: "mend that row"}}
}

// heldToSource holds each of rows, a release's, that takes its check from
// another rulebook to that rulebook's own release: the parent or the import
// lists a check of that name, for that tool, by that publisher, with that
// digest. One whose release isn't read here is refused, since nothing then says
// whose files they are.
func heldToSource(ctx context.Context, p port.Ports, rs Releases, book model.Book, rows []model.CheckerRecord) error {
	if !slices.ContainsFunc(rows, func(r model.CheckerRecord) bool { return r.From != "" }) {
		return nil
	}
	composed, err := composedOf(ctx, p, rs, book)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.From == "" {
			continue
		}
		if err := takenFrom(r, checkSourceOf(r.From, book, composed)); err != nil {
			return err
		}
	}
	return nil
}

// checkSource is the release a row takes its check from: the checks it lists,
// and where it wasn't read, why and the way on, each "" where nothing says.
type checkSource struct {
	read     bool
	code     []model.CheckerArtifact
	why, way string
}

// checkSourceOf is the release of the rulebook from among what book is composed of.
func checkSourceOf(from string, book model.Book, c format.Composed) checkSource {
	if c.Parent != nil && c.Parent.Rulebook == from {
		return checkSource{read: true, code: c.Parent.CheckerCode}
	}
	for _, im := range c.Imports {
		if im.Rulebook == from {
			return checkSource{read: true, code: im.CheckerCode}
		}
	}
	if pin, ok := parentPin(book); ok && pin.rulebook == from {
		return checkSource{why: c.ParentWhy, way: c.ParentWay}
	}
	for _, pin := range importPins(book) {
		if pin.rulebook == from {
			return checkSource{why: c.ImportWhy[pin.name()], way: c.ImportWay[pin.name()]}
		}
	}
	return checkSource{}
}

// refusedCheck is the refusal of a row that takes a check from another
// rulebook, with hint, what to do about it.
func refusedCheck(hint, format string, args ...any) error {
	return &release.Refusal{Msg: fmt.Sprintf(format, args...), Hint: hint, Advice: true}
}

// takenFrom is why r is refused beside src, the release of its rulebook, nil
// where that lists the same check.
func takenFrom(r model.CheckerRecord, src checkSource) error {
	name, from := model.ShownApart(r.Name), model.ShownApart(r.From)
	if !src.read {
		why := src.why
		if why == "" {
			why = "this rulebook names no such release"
		}
		hint := "fetch it with " + FetchParentLine + ", then run this again"
		if src.way != "" {
			hint = "mend that first: " + src.way
		}
		return refusedCheck(hint, "%s takes the check %s from %s, whose release is not read here: %s", release.CheckerTable, name, from, why)
	}
	code := src.code
	at := slices.IndexFunc(code, func(a model.CheckerArtifact) bool {
		return a.Name == r.Name && a.Tool == r.Tool && a.Publisher == r.Publisher
	})
	switch {
	case at < 0:
		return refusedCheck("give the row the name, the tool and the publisher it has there",
			"%s takes the check %s for %s by %s from %s, whose release lists no such check", release.CheckerTable, name, model.ShownApart(r.Tool), model.ShownApart(r.Publisher), from)
	case !release.IsDigest(code[at].Digest):
		return refusedCheck("take the row out, or take a release of "+from+" that gives one",
			"%s takes the check %s from %s, whose release gives no digest for it", release.CheckerTable, name, from)
	case code[at].Digest != r.Digest:
		return refusedCheck("give --checkers the files of that release, or list the check as this rulebook's own under another name",
			"the files of the check %s are not the ones %s released: their digest is %s, and %s lists %s", name, from, r.Digest, from, code[at].Digest)
	}
	return nil
}
