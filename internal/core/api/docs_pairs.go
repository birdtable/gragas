package coreapi

// The example pairs of an export's rules, by the reading gragas explain has of
// a rule's pairs.

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// docsPairs are the pairs of every rule that has any, masked by names. They are
// read from the copy the rules are, which the lock holds to its fingerprint. An
// example that no run could show ends no export: its pair has no files, and
// Good.Text says why, for the page to say in its place. A read that failed for
// any other cause ends it, and no text of the system reaches a page.
func docsPairs(p port.Ports, l project.Loaded, dir string, rules []model.Rule, names *format.Names) (map[string][]model.RulePair, error) {
	// The pairs are below the rulebook's own folder, which may be below the root.
	if dir != "" {
		sub, err := p.Tree.OpenIn(l.Rulebook, dir)
		if err != nil {
			return nil, docsNotReady("the rulebook's folder could not be opened: %w", err)
		}
		l.Rulebook = sub
	}
	r := &projectRead{p: p, l: l}
	held := pairPlace{root: l.Rulebook, names: port.AnyName}
	out := map[string][]model.RulePair{}
	for _, rule := range rules {
		files, err := r.pairFiles(rule.ID)
		if err != nil {
			return nil, docsNotReady("the example pairs of %s could not be listed: %w", rule.ID, err)
		}
		var numbers []int
		for _, f := range files {
			_, n, _, _ := proof.PairFile(f.Path)
			numbers = append(numbers, n)
		}
		slices.Sort(numbers)
		for _, n := range slices.Compact(numbers) {
			pair, err := r.docsPair(held, files, n, names)
			if err != nil {
				return nil, docsNotReady("%s", textSaid(names, string(rule.ID)+": "+err.Error()))
			}
			out[string(rule.ID)] = append(out[string(rule.ID)], pair)
		}
	}
	return out, nil
}

// failedRead is a Tree that keeps what its last failed ReadWithin was of.
type failedRead struct {
	port.Tree
	path string
	err  error
}

func (t *failedRead) ReadWithin(root model.Root, path string, max int64, names port.Names) ([]byte, error) {
	data, err := t.Tree.ReadWithin(root, path, max, names)
	if err != nil {
		t.path, t.err = path, err
	}
	return data, err
}

// docsPair is pair n among files as a page shows it. err names the file of a
// read that failed here and may not fail again.
func (r *projectRead) docsPair(at pairPlace, files []model.LockFile, n int, names *format.Names) (model.RulePair, error) {
	read := &failedRead{Tree: r.p.Tree}
	one := *r
	one.p.Tree = read
	pair := model.RulePair{Number: n}
	var why string
	if pair.Good, why = one.example(at, files, n, "good"); why == "" {
		pair.Bad, why = one.example(at, files, n, "bad")
	}
	switch {
	case errors.Is(read.err, pluginbundle.ErrOverBound):
		why = read.path + " is over the " + strconv.Itoa(proof.MostExample) + " bytes allowed"
	case read.err != nil:
		return model.RulePair{}, fmt.Errorf("pair %d: %s could not be read", n, read.path)
	}
	if why != "" {
		return model.RulePair{Number: n, Good: model.PairText{Text: textSaid(names, "pair "+strconv.Itoa(n)+" is not shown: "+why)}}, nil
	}
	for _, side := range []*model.PairText{&pair.Good, &pair.Bad} {
		// a login is hidden as in the same file beside the page
		shown := loginlessFiles([]model.File{{Path: side.File, Data: []byte(side.Text)}})[0]
		side.File, side.Text = names.Mask(shown.Path), names.Mask(string(shown.Data))
	}
	return pair, nil
}
