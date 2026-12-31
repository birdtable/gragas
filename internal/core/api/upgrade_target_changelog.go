package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// changelog is the changelog of the release to, nil when it ships none, which
// its plan says. One in a newer contract than this build reads is not ready, and
// one that is no changelog is refused: a plan made without it would leave out
// what the move asks of the project.
func (r upgradeRead) changelog(to pinnedRelease) (*model.Changelog, error) {
	if listedDigest(to.held, FolderChangelog) == "" {
		return nil, nil
	}
	data, err := listedFile(r.p.Tree, to.held, FolderChangelog, "what it asks of a project is not known")
	if err != nil {
		return nil, refusedOver(err, toType("gragas upgrade"), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	log, err := contract.ReadChangelog(data, contract.Schemas{Check: r.ask.Releases.Contracts, Files: r.p.Assets})
	if _, newer := errors.AsType[*contract.NotReady](err); newer {
		return nil, notReadyUpgrade(advise("install a gragas that reads this release "+againLine), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	if err != nil {
		return nil, refusedUpgrade(advise(r.maintainer("to mend release "+to.pin.version)), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	return &log, nil
}
