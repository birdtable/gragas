package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releaseTables are the files the Store loads the held release's tables from,
// each read again and held to the digest the release's list gives it.
func releaseTables(tree port.Tree, held release.Fetched, pin model.Pin) ([]model.StoreFile, error) {
	if held.Owner != nil {
		return nil, &queryNotReady{msg: "a release of several rulebooks is read one rulebook at a time"}
	}
	if listedDigest(held, format.RulebookFile) == "" {
		return nil, &queryNotReady{msg: fmt.Sprintf("the release %s of %s holds no %s, and a query reads a rulebook kept as tables", pin.Version, pin.Rulebook, format.RulebookFile)}
	}
	read := map[string]bool{}
	files, err := format.ReleaseStoreFiles(listedTree{Tree: tree, held: held, read: read}, held.Root, standingTables(), contract.MaxDocument)
	if err == nil {
		err = everyListedRead(held, read)
	}
	if refused, ok := errors.AsType[*release.Refused](err); ok {
		return nil, &ParentError{Msg: fmt.Sprintf("%s (the release %s of %s)", refused.Msg, pin.Version, pin.Rulebook), Err: err}
	}
	if err != nil {
		return nil, fmt.Errorf("read the tables of the release %s of %s: %w", pin.Version, pin.Rulebook, err)
	}
	return files, nil
}

// listedTree reads a held release's files only at the digest its list gives.
type listedTree struct {
	port.Tree
	held release.Fetched
	// read are the paths read so far.
	read map[string]bool
}
