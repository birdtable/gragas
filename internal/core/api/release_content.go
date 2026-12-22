package coreapi

import (
	"context"
	"fmt"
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
}

// bundleContent is the content a release's bundle says.
func bundleContent(doc mc.BundleDocument) releaseContent {
	return releaseContent{book: bundleBook(doc), code: doc.CheckerCode, maps: contract.RuleMapsOf(doc)}
}

// tableContent is the content of a release read from its table files, each
// held, as it is read, to the digest the release's list gives it. The tables
// hold no record of checker code and no rule map, so a release that holds
// either and no bundle is refused: read as having none, it would hide them.
func tableContent(ctx context.Context, p port.Ports, got release.Fetched) (releaseContent, error) {
	listed := map[string]string{}
	for _, e := range got.List.Files {
		listed[e.Path] = e.Digest
		if strings.HasPrefix(e.Path, folderCheckers+"/") || strings.HasPrefix(e.Path, release.RuleMapDir+"/") {
			return releaseContent{}, &release.Refused{Cause: release.FileMissing,
				Msg: fmt.Sprintf("the release holds %s and no %s: its tables say nothing of checker code or of a rule map, so it is not used", e.Path, BundlePath)}
		}
	}
	load := storeLoad(p)
	held := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		for _, f := range files {
			if digest.Hex(f.Data) != listed[f.Name] {
				return nil, &release.Refused{Cause: release.FileChanged, Msg: f.Name + " changed after the release was held to its fingerprint, and it is not read"}
			}
		}
		return load(ctx, files)
	}
	l, err := format.LoadTables(ctx, p.Tree, got.Root, "", format.TableStore{Load: held, Value: jsonValue}, contract.MaxDocument)
	if err != nil {
		return releaseContent{}, fmt.Errorf("read the release's tables: %w", err)
	}
	return releaseContent{book: l.Book}, nil
}
