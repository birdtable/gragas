package coreapi

// .gragas/holds.json: how far the project holds the rules that apply to it, as
// a whole check found it. check alone writes it and nothing decides by it; it
// quotes no free text of the project. The paths in made_over are the
// project's own and unmasked, since status reads those files.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const (
	whyNoCheckHere = "the check isn't here"
	whyNoTool      = "it binds no tool"
	whyNoRunShows  = "no recorded run the project asks for shows it"
)

// holdsFrom is what a check found that the four counts are made from.
type holdsFrom struct {
	// contract says whether the tier contract was judged and holds rule
	contract func(rule string) bool
	book     model.Book
	// claimProofs are the claims with a proof that stands.
	claimProofs map[claimLine]bool
	// replaced are the rules an own rule takes out of book.
	replaced []replacedRule
	// unchecked are the rules a private rulebook's held text leaves unchecked
	// (BookReport), which count as held by nothing.
	unchecked map[model.RuleID]bool
	// unlinted are, by rule, the linters that read none of its files.
	unlinted map[model.RuleID][]string
	units    []unit
	judged   []audit.Judged
	// unread are the must rules no installed build judged.
	unread []model.RuleID
	// outside are the tools installed at a version their plugin does not serve.
	outside []string
	// refused and unopened say a tool could not be asked: then there is no
	// record.
	refused  string
	unopened []model.NotChecked
	// held are the rows of the project's own checks.
	held []model.HeldRow
	// repo is what the repository checks judged and what they left open.
	repo RepoFindings
	// recorded are the rows of the recorded runs, partly the rules a judge could not compare all of.
	recorded []model.RecordedRow
	partly   []string
	date     string
	mask     func(string) string
	// own and suppressed are what the check found of the project's own lines.
	own        []model.OwnEntry
	suppressed []model.SuppressedRule
	// counted says own holds every own line (model.ProjectCheck.OwnCounted)
	counted bool
	// proven are the bindings the release records a pass for, nil where its
	// proofs could not be read.
	proven model.Grid
	// noPlugin says of a tool that neither the release nor this machine has a
	// plugin for it.
	noPlugin func(string) bool
}

// whyNoRecord is why holdsRecord has no record of from.
func whyNoRecord(from holdsFrom) string {
	switch {
	case from.refused != "":
		return "a row of the readers table was refused"
	case len(from.unopened) > 0:
		return "not every tool's plugin could be asked"
	}
	return "the release refuses the pin's places"
}

// holdsRecord is the record of what from holds, without the digests of the
// files it was judged by, which the write reads.
func holdsRecord(l project.Loaded, from holdsFrom) *model.HoldsRecord {
	if from.refused != "" || len(from.unopened) > 0 {
		return nil
	}
	// the record is of the pinned rulebook's rules alone
	from.book.Rules = slices.DeleteFunc(slices.Clone(from.book.Rules), func(r model.Rule) bool { return r.Own })
	places, err := filledPlaces(from.book, l.Pin.Places, from.mask)
	if err != nil {
		return nil
	}
	skips := project.LineSkips(project.TakeOf(l.Pin, from.book.Rules), l.Pin.Skips, from.book.Rules)
	applies := func(r model.Rule) bool {
		if leftOutForGood(skips, r.ID) {
			return false
		}
		return slices.ContainsFunc(from.units, func(u unit) bool {
			return u.scope.Applies(r).Verdict == project.InScope
		})
	}
	sum := project.SumHolds(from.book.Rules, applies, notHeldIn(from))
	out := &model.HoldsRecord{
		Format: model.FormatVersion, Rulebook: l.Pin.Rulebook, Version: l.Pin.Version,
		Held: sum.Held, Half: sum.Half, Reader: sum.Reader,
		Open: []model.OpenRuleRecord{}, Waivers: liveWaivers(l, from),
		LeftOut:    withReplaced(leftForGood(skips, from), from),
		Places:     places,
		Suppressed: from.suppressed,
		Required:   requiredHolds(from, applies),
		ReaderBy:   &model.ReaderSplit{NoTool: sum.NoTool, NoCheckYet: sum.Reader - sum.NoTool},
	}
	if from.counted {
		n := 0
		for _, e := range from.own {
			if e.Word == model.OwnAdded {
				n++
			}
		}
		out.OwnUnexplained = &n
	}
	for _, o := range sum.Open {
		out.Open = append(out.Open, model.OpenRuleRecord{Rule: o.Rule, Why: o.Why})
	}
	return out
}

// notHeldIn says why a rule's tool binding does not hold, "" where every read
// of it found it held. A binding nothing judged was not compared, and a key
// gragas computes itself is held where its check ran (computedHeld).
func notHeldIn(from holdsFrom) func(model.RuleID, model.Binding) string {
	type at struct{ rule, tool, key string }
	found := map[at]string{}
	for _, j := range from.judged {
		k := at{j.Rule, j.Tool, j.Key}
		if why, seen := found[k]; !seen || why == "" {
			found[k] = j.Why
		}
	}
	return func(rule model.RuleID, b model.Binding) string {
		why, judged := found[at{string(rule), b.Tool, b.Key}]
		switch {
		case from.unchecked[rule]:
			return whyUncompared
		case slices.Contains(from.unlinted[rule], b.Tool):
			return whyNoEnding
		case slices.ContainsFunc(from.held, func(h model.HeldRow) bool { return h.Rule == string(rule) && h.State == model.HeldIsMissing }):
			return whyNoCheckHere
		case b.Tool == "" || b.Key == "":
			return whyNoTool
		case proof.IsRecorded(b):
			return recordedHeld(from, string(rule))
		case b.Tool == audit.Program && audit.Computed(b.Key):
			return computedHeld(from.repo, rule, b.Key)
		case b.Tool == audit.Program && b.Key == audit.KeyTiers:
			if !from.contract(string(rule)) {
				return whyUncompared
			}
			return ""
		case slices.Contains(from.unread, rule) || slices.Contains(from.outside, b.Tool) || !judged:
			return whyUncompared
		}
		return why
	}
}

// recordedHeld is "" where the project asks for rule's recorded run and every
// run it was held to shows it, with nothing left uncompared.
func recordedHeld(from holdsFrom, rule string) string {
	shown := false
	for _, r := range from.recorded {
		if r.Rule != rule {
			continue
		}
		if !r.Asked || r.State != model.RecordedIsShown {
			return whyNoRunShows
		}
		shown = true
	}
	if !shown || slices.Contains(from.partly, rule) {
		return whyNoRunShows
	}
	return ""
}

// filledPlaces are the places the pin fills, each with what it names there: a
// group of a set as the place's id, a dot and the group's name.
func filledPlaces(book model.Book, pinned map[string]any, mask func(string) string) ([]model.FilledPlace, error) {
	_, groups := examples(book.Vocabulary.Places)
	places, err := namedPlaces(pinned, book.Vocabulary.Places, groups)
	if err != nil {
		return nil, fmt.Errorf("the pin's places: %w", err)
	}
	out := []model.FilledPlace{}
	add := func(place string, values []string) {
		if len(values) > 0 {
			out = append(out, model.FilledPlace{Place: mask(place), Values: maskedEach(values, mask)})
		}
	}
	for _, id := range canon.SortedKeys(pinned) {
		add(id, places[id].Values)
		for _, group := range canon.SortedKeys(places[id].Groups) {
			add(id+"."+group, places[id].Groups[group])
		}
	}
	return out, nil
}

// computedHeld is "" where this run judged the computed key for rule, also
// where the check found nothing to ask. A layout rule needs a set of its own.
func computedHeld(repo RepoFindings, rule model.RuleID, key string) string {
	switch {
	case !slices.Contains(repoKeys(), key), slices.Contains(repo.Open, key):
		return whyUncompared
	case key == audit.KeyLayout && !slices.ContainsFunc(repo.FileSets, func(s model.FileSetRow) bool { return s.Rule == string(rule) }):
		return whyUncompared
	}
	return ""
}

// keepHolds writes what a whole check found of how far the project holds its
// rules, over the files read, and is the row to say when there is no such file
// of this check. The run's verdict is the same either way.
func keepHolds(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, h *model.HoldsRecord) string {
	namesFile, files, read := ask.NamesFile, ask.Files, ask.read
	name := files.Holds
	switch {
	case name == "":
		return ""
	case h == nil:
		why := "not every tool's plugin could be asked"
		if read != nil && read.noRecord != "" {
			why = read.noRecord
		}
		return name + " was not written: " + why + ", so status has no count of this check"
	}
	file := path.Join(l.Folder, name)
	if _, err := p.Tree.ReadWithin(l.Root, file, maxHolds, port.SoleName); !errors.Is(err, fs.ErrNotExist) {
		// Nothing decides by this file, so it is left only where git says it
		// tracks it: where that is not known, a record left unwritten would
		// read as old on every later run.
		if tracked, err := trackedAt(ctx, l.Root, file, ask.OpenHistory); err == nil && tracked {
			return name + " was not written: git tracks " + file + ", so status has no count of this check; git rm --cached takes it out of the index"
		}
	}
	err := writeHolds(p, l, files, *h, read)
	switch {
	case errors.Is(err, errJudgedMoved):
		return name + " was not written: " + err.Error() + ", so status has no count of this check"
	case err != nil:
		return name + " could not be written, so status has no count of this check: " + maskedRefusal(p.Owned, namesFile, err).Error()
	}
	return ""
}

// writeHolds puts h in the project, with the digests of what it was judged by:
// those of read, held to the files as they are now, or with no read the fixed
// files as they are now. The same bytes are not written again.
func writeHolds(p port.Ports, l project.Loaded, files ProjectNames, h model.HoldsRecord, read *heldInputs) error {
	err := read.unsummed()
	if err != nil {
		return err
	}
	if h.MadeOver, h.LockDigest, err = judgedByFiles(p, l, files, read.paths()); err != nil {
		return err
	}
	if !read.stands(h.MadeOver, h.LockDigest) {
		return errJudgedMoved
	}
	if len(h.MadeOver) > maxJudgedFiles {
		return fmt.Errorf("%s: %d files judged by is over the %d that status reads", files.Holds, len(h.MadeOver), maxJudgedFiles)
	}
	data, err := contract.EncodeHolds(h)
	if err != nil {
		return fmt.Errorf("%s: %w", files.Holds, err)
	}
	if len(data) > maxHolds {
		return fmt.Errorf("%s: %d bytes is over the %d that status reads", files.Holds, len(data), maxHolds)
	}
	file := path.Join(l.Folder, files.Holds)
	if old, err := p.Tree.ReadWithin(l.Root, file, maxHolds, port.SoleName); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := p.Writer.Replace(l.Root, file, data); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}
	return nil
}
