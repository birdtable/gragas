package coreapi

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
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

// heldToList refuses the table files read unless they are the ones list
// names, each with its digest: the store takes a table with no file as an
// empty one, so a file that is gone is looked for too.
func heldToList(list release.List, files []model.StoreFile) error {
	read := map[string]string{}
	for _, f := range files {
		read[f.Name] = digest.Hex(f.Data)
	}
	for _, e := range list.Files {
		if strings.Contains(e.Path, "/") || path.Ext(e.Path) != ".jsonl" || e.Path == format.HistoryFile {
			continue
		}
		sum, ok := read[e.Path]
		if !ok {
			return &release.Refused{Cause: release.FileMissing, Msg: e.Path + " is gone since the release was held to its fingerprint, and the release is not read"}
		}
		if sum != e.Digest {
			return &release.Refused{Cause: release.FileChanged, Msg: e.Path + " changed after the release was held to its fingerprint, and it is not read"}
		}
		delete(read, e.Path)
	}
	for name := range read {
		return &release.Refused{Cause: release.FileChanged, Msg: name + " was put in the release after it was held to its fingerprint, and it is not read"}
	}
	return nil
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
	load := storeLoad(p)
	held := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		if err := heldToList(got.List, files); err != nil {
			return nil, err
		}
		return load(ctx, files)
	}
	l, err := format.LoadTables(ctx, p.Tree, got.Root, "", format.TableStore{Load: held, Value: jsonValue}, contract.MaxDocument)
	if err != nil {
		return releaseContent{}, fmt.Errorf("read the release's tables: %w", err)
	}
	return releaseContent{book: l.Book, fromTables: true}, nil
}
