package coreapi

// What explain says of one rule, whether a tool holds it or not: its text from
// the held release's book, and one example pair from the release's pair files.
// The files are read from the installed build when every file of it is the
// lock's, and else from the copy the project was read at.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// readForRule is readProject for explain. Where one word in the form of a rule
// id is asked and the releases cache holds no copy of the pinned release, that
// release is fetched first, as fetch --apply does: held to the lock's
// fingerprint, or removed again. It is the one fetch a reading command makes,
// and it writes the releases cache alone. A run of a rulebook folder, a path, a tool entry and every other
// failure to read the project reach no network.
func readForRule(ctx context.Context, p port.Ports, start, pinFile string, asked []string, ask listedAsk) (*projectRead, error) {
	r, err := readProject(ctx, p, start, pinFile, ask)
	// a run of a rulebook folder fetches nothing: what it lacks, the folder named
	if ask.Unreleased != "" || !errors.Is(err, port.ErrNotFetched) || len(asked) != 1 || !ruleIDForm(asked[0]) {
		return r, err
	}
	_, failed := fetchedProject(ctx, p, ask.NamesFile, start, pinFile)
	if stopped := ctx.Err(); stopped != nil {
		return nil, stopped
	}
	if refused, ok := errors.AsType[*project.HashRefused](failed); ok {
		// said as a copy in the cache with another hash is: at the pin's line
		return nil, projectNotReady(&project.PinError{Finding: refused.Finding})
	}
	if failed != nil {
		// masked here, since the text of the two is made here
		return nil, fmt.Errorf("%w; it could not be fetched: %w", maskedOut(err, ask.names), maskedOut(failed, ask.names))
	}
	return readProject(ctx, p, start, pinFile, ask)
}

// ruleIDForm is whether word has the form of a rule's id: three or more parts
// between dots, each beginning with a lower-case letter but the last, which is
// a number, and no slash. A version and a file's name are not of it.
func ruleIDForm(word string) bool {
	parts := strings.Split(word, ".")
	last := len(parts) - 1
	if last < 2 || strings.ContainsAny(word, "/\\") {
		return false
	}
	if n, err := strconv.Atoi(parts[last]); err != nil || n < 1 || strconv.Itoa(n) != parts[last] {
		return false
	}
	return !slices.ContainsFunc(parts[:last], func(s string) bool { return s == "" || s[0] < 'a' || s[0] > 'z' })
}

// ruleText is what the release says of the rule of row. The statement and the
// reasoning are the book's, the pair is read from its files. A rule the book
// does not hold, as one an overlay dropped, has the index's statement alone.
func (r *projectRead) ruleText(ctx context.Context, row project.IndexRow) (model.RuleText, error) {
	out := model.RuleText{Rule: model.RuleID(row.ID), Statement: row.Statement, Status: row.Standing, HeldBy: pathRules([]project.IndexRow{row})[0].HeldBy}
	book, err := r.book()
	if err != nil {
		return model.RuleText{}, err
	}
	i := slices.IndexFunc(book.Rules, func(x model.Rule) bool { return x.ID == out.Rule })
	if i < 0 {
		out.NoPair = "the release's own book does not hold the rule, so it has no example of it"
		return out, nil
	}
	rule := book.Rules[i]
	out.Statement, out.Reasoning, out.NoTool = rule.Statement, rule.Reasoning, project.NoTool(rule)
	if rule.Held {
		out.NoPair = "its examples are " + model.HeldText
		return out, nil
	}
	out.Pair, out.NoPair = r.pairOf(ctx, out.Rule, book.Identity.Tested)
	return out, nil
}

// pairPlace is where a release's pair files are read: below dir of root, by
// names, with the digest the lock holds for each by its path in the release, no
// digest where no lock lists the files. installed is the installed build's
// folder, "" for the copy the project was read at.
type pairPlace struct {
	root      model.Root
	dir       string
	names     port.Names
	installed string
}

// pairPlace is the first installed build, from the working folder up, whose
// every file is the lock's, its manifest and so its version among them; with none, the copy the
// project was read at, which was held to the pin or to the lock when it was
// opened. A build with one file changed gives no file: the changed one may be
// the plugin's or the preset's, and then the build is not the release. No lock,
// a folder's pin and a run whose plugins cannot say where a build lies read the
// copy too.
func (r *projectRead) pairPlace(ctx context.Context, tested *model.Tested) pairPlace {
	held := pairPlace{root: r.l.Rulebook, names: port.AnyName}
	if r.l.Records.Lock.ReleaseVersion() == "" || r.l.Pin.Version == "" {
		return held
	}
	locates, _, err := installLocates(ctx, atRelease(r.p.Tree, r.l.Rulebook, nil), r.ask.Plugins, tested)
	if err != nil {
		return held // the copy is the same release: where a build lies is not needed
	}
	for _, l := range locates {
		c, err := nearestBuild(r.p.Tree, r.l.Root, dirOrDot(r.here), l)
		if err != nil {
			continue
		}
		if len(heldInstalled(r.p.Tree, r.l.Root, c.at, r.l.Records.Lock.First().Files, theLock)) > 0 {
			continue
		}
		return pairPlace{root: r.l.Root, dir: c.at, names: port.LinkedName, installed: c.at}
	}
	return held
}

// pairOf is the whole pair of the rule id with the lowest number, or why there
// is none, in the words of the first that is not whole. The pair files say which
// pairs there are: the bundle's own list of them is for display alone.
func (r *projectRead) pairOf(ctx context.Context, id model.RuleID, tested *model.Tested) (pair *model.RulePair, why string) {
	r, local := r.releaseWriting(id)
	files, err := r.pairFiles(local)
	if err != nil {
		return nil, "the release's example pairs could not be listed: " + err.Error()
	}
	var numbers []int
	for _, f := range files {
		_, n, _, _ := proof.PairFile(f.Path)
		numbers = append(numbers, n)
	}
	if len(numbers) == 0 {
		return nil, "the release holds no example pair for the rule"
	}
	slices.Sort(numbers)
	at := r.pairPlace(ctx, tested)
	for _, n := range slices.Compact(numbers) {
		got := model.RulePair{Number: n, Installed: at.installed}
		var bad string
		if got.Good, bad = r.example(at, files, n, "good"); bad == "" {
			got.Bad, bad = r.example(at, files, n, "bad")
		}
		if bad == "" {
			return &got, ""
		}
		if why == "" {
			why = fmt.Sprintf("pair %d is not shown: %s", n, bad)
		}
	}
	return nil, why
}

// releaseWriting is r over the release that the rule id is written for, and id
// as that release writes it: a later rulebook's rule is <book>:<id>, and its
// release names it id.
func (r *projectRead) releaseWriting(id model.RuleID) (*projectRead, model.RuleID) {
	book, local, later := id.Booked()
	if !later {
		return r, id
	}
	i := slices.IndexFunc(r.l.Pin.Entries(), func(e model.PinEntry) bool { return e.Rulebook == book })
	if i < 0 {
		return r, id
	}
	of := *r
	of.l = r.l.Of(i)
	return &of, local
}

// pairFiles are the pair files of the rule id by their paths in the release:
// the ones the lock names, each with its digest, so a file added to a build is
// never read as the release's; with no lock, and for a folder's pin, the ones
// the rulebook's folder lists.
func (r *projectRead) pairFiles(id model.RuleID) ([]model.LockFile, error) {
	var all []model.LockFile
	if r.l.Pin.Version != "" && r.l.Records.Lock.ReleaseVersion() != "" {
		all = r.l.Records.Lock.First().Files
	} else {
		entries, err := proof.PairEntries(r.p.Tree, r.l.Rulebook, id)
		if err != nil {
			return nil, fmt.Errorf("read the rulebook's folder: %w", err)
		}
		for _, e := range entries {
			all = append(all, model.LockFile{Path: e.Path})
		}
	}
	var out []model.LockFile
	for _, f := range all {
		if of, _, _, ok := proof.PairFile(f.Path); ok && of == id {
			out = append(out, f)
		}
	}
	return out, nil
}

// example is the one file of side, good or bad, of pair n among files, read at
// the place at and held to its digest at this read; why says what is wrong with
// it, "" for a file that is whole. The text is the file's own, so an example of
// a secret keeps the parts it is written in and none is joined.
func (r *projectRead) example(at pairPlace, files []model.LockFile, n int, side string) (text model.PairText, why string) {
	var of []model.LockFile
	for _, f := range files {
		_, m, file, _ := proof.PairFile(f.Path)
		if m == n && strings.HasPrefix(file, side+"/") {
			return model.PairText{}, fmt.Sprintf("the release holds its %s side as a folder of files, which is not shown: read it under %s%s/", side, strings.TrimSuffix(f.Path, file), side)
		}
		if m == n && strings.HasPrefix(file, side+".") {
			of = append(of, f)
		}
	}
	if len(of) != 1 {
		return model.PairText{}, fmt.Sprintf("the release holds %s of its %s side, and a pair has one", model.Plural(len(of), "file"), side)
	}
	f := of[0]
	data, err := r.p.Tree.ReadWithin(at.root, path.Join(at.dir, f.Path), proof.MostExample, at.names)
	switch {
	case err != nil:
		return model.PairText{}, f.Path + " could not be read: " + err.Error()
	case f.Digest != "" && digest.Prefixed(data) != f.Digest:
		return model.PairText{}, f.Path + " is not the file the lock holds"
	case !utf8.Valid(data):
		return model.PairText{}, f.Path + " is not UTF-8 text"
	}
	return model.PairText{File: f.Path, Text: string(data)}, ""
}
