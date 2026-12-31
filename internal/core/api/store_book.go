package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldNames is the names list a load holds, nil for none, and the notice that
// says why it holds none.
type heldNames struct {
	names  *format.Names
	notice string
}

// loadTableBook is loadBookComposed for a rulebook in the store form, whose
// folder dir holds the table files. The book is read through the Store, and a
// rulebook the store refuses is one finding in the store's words, which name
// the file and the line.
func loadTableBook(ctx context.Context, p port.Ports, root model.Root, dir string, list heldNames) (BookReport, error) {
	names, notice := list.names, list.notice
	var files []model.StoreFile
	load := ownLoad(p)
	// a project's folder of own rules stands on no base, and a release a
	// project pins holds every rule its own name
	switch p.Tree.(type) {
	case ownTree, *heldTree:
		load = storeLoad(p)
	}
	kept := func(ctx context.Context, f []model.StoreFile) (port.Rulebook, error) {
		files = f
		return load(ctx, f)
	}
	tree, read := format.Reading(p.Tree)
	l, err := format.LoadTables(ctx, tree, root, dir, format.TableStore{Load: kept, Value: jsonValue, Schema: p.Schema}, contract.MaxDocument)
	r := BookReport{Dir: dir, tables: true, names: names, clashed: map[model.RuleID]format.Site{}}
	switch {
	case errors.Is(err, port.ErrRulebookRefused), errors.Is(err, format.ErrBadTables):
		// the list was not run over a refused book either, and that is said
		r.unlisted(notice)
		return refusedBook(r, files, err)
	case isNewer(err):
		return BookReport{Dir: dir}, maskErr(names, fmt.Errorf("%w: %w", ErrNotReady, err))
	case err != nil:
		return BookReport{}, maskErr(names, err)
	}
	history, bad, err := format.ReadHistory(tree, p.Schema, root, dir)
	if nr, ok := errors.AsType[*format.NotReady](err); ok {
		return BookReport{Dir: dir}, maskErr(names, fmt.Errorf("%w: %w", ErrNotReady, nr))
	}
	if err != nil {
		return BookReport{}, maskErr(names, err)
	}
	l.Book.History = history
	r.files = files
	r.Book, r.Resolve = l.Book, format.NewTable(l.Book.Rules).Resolve
	if r.sites, err = ruleSites(dir, files); err != nil {
		return BookReport{}, maskErr(names, err)
	}
	if err := format.CheckTables(p.Tree, root, &l, r.sites); err != nil {
		return BookReport{}, maskErr(names, err)
	}
	r.Held = l.Held
	// First, so prose stays beside the finding of its index.
	for _, found := range l.Findings {
		r.add(found)
		r.prose = append(r.prose, found.Prose)
	}
	// a project's own folder may tighten a rule of the rulebook beside it,
	// which the join with that rulebook checks
	if _, own := p.Tree.(ownTree); !own {
		for _, f := range tightenedInPlace(l.Book.Rules, r.sites) {
			r.add(f)
			r.prose = append(r.prose, f.Prose)
		}
	}
	r.Notices = append(r.Notices, r.settingsNotices()...)
	listed, unlisted := handWrittenFindings(ctx, p, root, l, below(dir, format.RulebookFile))
	for _, f := range slices.Concat(bad, listed, namesInTables(names, l.Book, read())) {
		r.add(f)
	}
	r.unlisted(notice)
	for _, n := range unlisted {
		file, line := placeOf(n)
		r.Notices = append(r.Notices, model.Notice{Entity: entityOf(n), Msg: n.Msg, File: file, Line: line})
	}
	code, written, err := tableCode(p, root, l)
	if err != nil {
		return BookReport{}, maskErr(names, err)
	}
	// the rows declare the code; a declaration file left there is still held to the names list
	for _, f := range append(tableRows(dir, l.Checkers), checkerNames(names, l, code.Listing, written)...) {
		r.add(f)
	}
	var held []model.Finding
	r.Checkers, held = link.Checkers(code)
	r.Findings = append(r.Findings, inDir(dir, held)...)
	masked(names, &r)
	return r, nil
}

// tightenedInPlace is a finding for each binding that names a rule it
// tightens: a rulebook's rules are its own, and an own rule is bound in place.
func tightenedInPlace(rules []model.Rule, sites map[string]format.Site) []format.Finding {
	var out []format.Finding
	for _, r := range rules {
		for _, b := range r.Bindings {
			if b.Tightens != "" {
				// a binding stands on its rule's line
				s := sites["rule:"+string(r.ID)]
				out = append(out, format.Finding{File: s.File, Line: s.Line,
					Msg: fmt.Sprintf("tightens names %s, and a rulebook tightens no rule: drop tightens, and state the binding as it is meant", b.Tightens)})
			}
		}
	}
	return out
}

// unlisted notes that the names check did not run, for a report that holds no
// names list, in notice's words or, where it has none, as no list given.
func (r *BookReport) unlisted(notice string) {
	if r.names != nil {
		return
	}
	if notice == "" {
		notice = format.NamesUnlisted
	}
	r.NamesOff = notice
	r.Notices = append(r.Notices, model.Notice{Entity: format.NamesNoticeFile, Msg: notice})
}

// refusedBook is r for a rulebook the load refused with cause: the finding in
// the store's words, and no rule.
func refusedBook(r BookReport, files []model.StoreFile, cause error) (BookReport, error) {
	checks, err := loadChecks()
	if err != nil {
		return BookReport{}, err
	}
	r.files = files
	// Without the sites a row of a rule is said in the store's words.
	sites, err := ruleSites(r.Dir, files)
	if err != nil {
		sites = nil
	}
	r.Findings = refusedTables(r.Dir, files, sites, checks, cause)
	r.Resolve = format.NewTable(nil).Resolve
	r.Refused = true
	masked(r.names, &r)
	return r, nil
}

// namesInTables holds every line and path of the files the load of the tables
// read, the rule maps and history.jsonl among them, to the private list, nil
// for no list. A term's literal is a name a rulebook may write.
func namesInTables(names *format.Names, book model.Book, files []model.File) []format.Finding {
	if names == nil {
		return nil
	}
	literals := format.Literals(book.Terms)
	var out []format.Finding
	for _, f := range files {
		out = append(out, format.NamesIn(names, literals, f.Path, f.Data)...)
	}
	return out
}

// ruleSites is the line of its rule file each rule is written on, by entity
// (rule:<id>), over the files the Store is handed: the rule files' lines are
// joined in one of them, which says whose each line is.
func ruleSites(dir string, files []model.StoreFile) (map[string]format.Site, error) {
	sites := map[string]format.Site{}
	for _, f := range files {
		if f.Name != format.RuleLinesFile {
			continue
		}
		for i, line := range bytes.Split(f.Data, []byte("\n")) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			name, n := f.Place(i + 1)
			var row struct {
				ID model.RuleID `json:"id"`
			}
			if err := json.Unmarshal(line, &row); err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path.Join(dir, name), n, err)
			}
			sites["rule:"+string(row.ID)] = format.Site{File: path.Join(dir, name), Line: n}
		}
	}
	return sites, nil
}

// isNewer is whether err is a file in a format newer than this engine reads.
func isNewer(err error) bool {
	_, ok := errors.AsType[*format.NotReady](err)
	return ok
}
