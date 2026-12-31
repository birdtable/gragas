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

// releaseContent is what a release says.
type releaseContent struct {
	// whole holds each rule with its released bindings and every text: what
	// writes or prints takes it shown (model.WholeBook.Shown).
	whole model.WholeBook
	code  []model.ListedChecker
	maps  []model.BundleRuleMap
	// trials and history are each rule's releases on trial, as the changelog
	// lists them, and the rulebook's history, which a release does not hold.
	trials  map[model.RuleID][]string
	history []historyRow
	// fromTables says the history is not held.
	fromTables bool
}

// keptTable is a release's tree that answers the read of its rulebook table
// with the bytes the release's check held to its walk, so that file is read
// once; without them, or over the limit, the tree reads it.
type keptTable struct {
	port.Tree
	root model.Root
	data []byte
}

func (k keptTable) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	if k.data != nil && root == k.root && p == release.RulebookTable && int64(len(k.data)) <= limit {
		return k.data, nil
	}
	return k.Tree.ReadWithin(root, p, limit, names)
}

// tableContent is the content of a release read from its files, each held, as
// it is read, to the digest the release's list gives it: the book from the
// rulebook's files, the checker code from the table that lists it, held to the
// folders under checkers/ (release.HeldCheckers), the trials from changelog.json
// and the rule maps from rulemap/.
func tableContent(ctx context.Context, p port.Ports, rs Releases, got release.Fetched) (releaseContent, error) {
	sum := map[string]string{}
	for _, e := range got.List.Files {
		sum[e.Path] = e.Digest
	}
	tree := &heldTree{Tree: keptTable{Tree: p.Tree, root: got.Root, data: got.List.FormBytes}, root: got.Root, sum: sum}
	l, err := format.LoadTables(ctx, tree, got.Root, "", format.TableStore{Load: storeLoad(p), OfRelease: standingTables(), Value: jsonValue}, contract.MaxDocument)
	if err == nil && tree.refused != nil {
		// the load answered the refused read with a finding, which is not read here
		err = tree.refused
	}
	if err != nil {
		return releaseContent{}, fmt.Errorf("read the release's tables: %w", err)
	}
	if err := release.HeldCheckers(l.Checkers, got.List.Files); err != nil {
		return releaseContent{}, fmt.Errorf("read the release's checks: %w", err)
	}
	out := releaseContent{whole: model.Whole(l.Book), code: listedCheckers(l.Checkers), fromTables: true}
	if _, listed := sum[FolderChangelog]; listed {
		data, err := tree.ReadWithin(got.Root, FolderChangelog, contract.MaxDocument, port.AnyName)
		if err != nil {
			return releaseContent{}, fmt.Errorf("read the release's %s: %w", FolderChangelog, err)
		}
		log, err := contract.ReadChangelog(data, contract.Schemas{Check: rs.Contracts, Files: p.Assets})
		if _, newer := errors.AsType[*contract.NotReady](err); newer {
			return releaseContent{}, fmt.Errorf("read the release's %s: %w", FolderChangelog, err)
		}
		if err != nil {
			// a changelog that is none is the release's fault: a run that called
			// it unreadable would send a person to their own disk
			return releaseContent{}, &release.Refused{Cause: release.FileNotPlain,
				Msg: fmt.Sprintf("read the release's %s: %v", FolderChangelog, err)}
		}
		out.trials = trialsListed(log)
	}
	for _, e := range got.List.Files {
		if !strings.HasPrefix(e.Path, release.RuleMapDir+"/") {
			continue
		}
		data, err := tree.ReadWithin(got.Root, e.Path, contract.MaxDocument, port.AnyName)
		if err != nil {
			return releaseContent{}, fmt.Errorf("read the release's %s: %w", e.Path, err)
		}
		m, err := release.ReadRuleMap(data)
		if err != nil {
			return releaseContent{}, fmt.Errorf("read the release's %s: %w", e.Path, err)
		}
		out.maps = append(out.maps, m)
	}
	return out, nil
}
