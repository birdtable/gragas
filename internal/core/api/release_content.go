package coreapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// releaseContent is what a release says, in whichever form it is read by
// (release.Form).
type releaseContent struct {
	// book holds each rule with its released bindings.
	book model.Book
	code []mc.CheckerCode
	maps []model.BundleRuleMap
	// trials and history are what the bundle holds of each rule's releases on
	// trial and of the rulebook's history. The tables hold neither.
	trials  map[model.RuleID][]string
	history []historyRow
	// fromTables says the release has no bundle.
	fromTables bool
}

// bundleContent is the content a release's bundle says.
func bundleContent(doc mc.BundleDocument) releaseContent {
	return releaseContent{book: bundleBook(doc), code: doc.CheckerCode, maps: contract.RuleMapsOf(doc),
		trials: contract.TrialShippedOf(doc), history: bundleHistory(doc.History)}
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

// tableContent is the content of a release read from its table files, each
// held, as it is read, to the digest the release's list gives it. The tables
// hold no record of checker code and no rule map, so a release that holds
// either and no bundle is refused: read as having none, it would hide them.
func tableContent(ctx context.Context, p port.Ports, got release.Fetched) (releaseContent, error) {
	for _, e := range got.List.Files {
		if strings.HasPrefix(e.Path, folderCheckers+"/") || strings.HasPrefix(e.Path, release.RuleMapDir+"/") {
			return releaseContent{}, &release.Refused{Cause: release.FileMissing,
				Msg: fmt.Sprintf("the release holds %s and no %s: its tables say nothing of checker code or of a rule map, so it is not used", e.Path, BundlePath)}
		}
	}
	sum := map[string]string{}
	for _, e := range got.List.Files {
		sum[e.Path] = e.Digest
	}
	tree := &heldTree{Tree: keptTable{Tree: p.Tree, root: got.Root, data: got.List.FormBytes}, root: got.Root, sum: sum}
	l, err := format.LoadTables(ctx, tree, got.Root, "", format.TableStore{Load: storeLoad(p), Value: jsonValue}, contract.MaxDocument)
	if err == nil && tree.refused != nil {
		// the load answered the refused read with a finding, which is not read here
		err = tree.refused
	}
	if err != nil {
		return releaseContent{}, fmt.Errorf("read the release's tables: %w", err)
	}
	return releaseContent{book: l.Book, fromTables: true}, nil
}
