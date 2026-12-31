package coreapi

// The example pairs a review file shows (S17).

import (
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// pairsFunc reads the example pair n of a rule, nil where there is none to show.
type pairsFunc = func(model.RuleID, int) (*model.RulePair, error)

// lockPairs reads the pairs of the release l was loaded at, from the copy the
// project was read at.
func lockPairs(p port.Ports, l project.Loaded) pairsFunc {
	all := &projectRead{p: p, l: l}
	return func(id model.RuleID, n int) (*model.RulePair, error) {
		// a later rulebook's rule is in that rulebook's release
		r, local := all.releaseWriting(id)
		return reviewPairs(p, pairPlace{root: r.l.Rulebook, names: port.AnyName}, r.pairFiles)(local, n)
	}
}

// releasePairs reads the pairs of the release got, which an upgrade moves to. A
// join holds no pair, so each is read from the release of the rulebook its
// rule's id names.
func releasePairs(p port.Ports, got pinnedRelease) pairsFunc {
	if got.entries != nil {
		return func(id model.RuleID, n int) (*model.RulePair, error) {
			if book, local, later := id.Booked(); later {
				if i := slices.IndexFunc(got.entries, func(e pinnedRelease) bool { return e.pin.rulebook == book }); i > 0 {
					return releasePairs(p, got.entries[i])(local, n)
				}
			}
			return releasePairs(p, got.entries[0])(id, n)
		}
	}
	return reviewPairs(p, pairPlace{root: got.held.Root, names: port.AnyName}, func(id model.RuleID) ([]model.LockFile, error) {
		var out []model.LockFile
		for _, f := range got.held.List.Files {
			if of, _, _, ok := proof.PairFile(f.Path); ok && of == id {
				out = append(out, model.LockFile{Path: f.Path, Digest: digest.Prefix + f.Digest})
			}
		}
		return out, nil
	})
}

// errPairNotListed is a file of a copy whose bytes are not those listed.
var errPairNotListed = errors.New("not the file the release lists")

// listedRead is a Tree that reads a listed file only as it was listed.
type listedRead struct {
	port.Tree
	digests map[string]string
}

func (t listedRead) ReadWithin(root model.Root, name string, max int64, names port.Names) ([]byte, error) {
	data, err := t.Tree.ReadWithin(root, name, max, names)
	if want := t.digests[name]; err == nil && want != "" && digest.Prefixed(data) != want {
		return nil, errPairNotListed
	}
	return data, err
}

// reviewPairs reads pair n of a rule among the files of it, at the place at. A
// pair the release does not hold whole is none. A read that failed here is an
// error, since the next one may not fail, and so is a file whose bytes are not
// those listed, a fault of this copy.
func reviewPairs(p port.Ports, at pairPlace, filesOf func(model.RuleID) ([]model.LockFile, error)) pairsFunc {
	return func(id model.RuleID, n int) (*model.RulePair, error) {
		files, err := filesOf(id)
		if err != nil {
			return nil, err
		}
		digests := map[string]string{}
		for _, f := range files {
			digests[path.Join(at.dir, f.Path)] = f.Digest
		}
		read := &failedRead{Tree: listedRead{Tree: p.Tree, digests: digests}}
		r := &projectRead{p: p}
		r.p.Tree = read
		pair := model.RulePair{Number: n}
		var why string
		if pair.Good, why = r.example(at, files, n, "good"); why == "" {
			pair.Bad, why = r.example(at, files, n, "bad")
		}
		switch {
		case errors.Is(read.err, errPairNotListed):
			return nil, fmt.Errorf("pair %d: %s is %w", n, read.path, read.err)
		case read.err != nil && !errors.Is(read.err, pluginbundle.ErrOverBound):
			return nil, fmt.Errorf("pair %d: %s could not be read", n, read.path)
		case why != "":
			return nil, nil
		}
		return &pair, nil
	}
}
