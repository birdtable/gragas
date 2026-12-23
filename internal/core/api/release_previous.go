package coreapi

// The release before the one being made, read from its folder (docs/spec.md
// S11): the folder gragas release wrote, given by the person. No tag and no
// history is read: the folder is the release, and the version the next one is
// bumped from is the one its bundle.json says.

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// previousRelease is what the next release is made from, read from the
// folder of the release before it.
type previousRelease struct {
	// bundle is the part of the bundle the next release is compared with.
	bundle *model.Bundle
	// trial is the versions that shipped each rule on trial, by its id, those
	// of a rule whose trial is over included where the folder lists them.
	trial map[model.RuleID][]string
	// changelog is every release so far, newest first.
	changelog model.Changelog
}

// readPrevious reads the release folder at dir: its bundle.json, through the
// one read of the last release's bundle (bundleDerivationOf), and its
// changelog.json, which the next release's changelog carries forward whole.
// A folder that holds neither file is no release folder, and is refused
// naming what to give instead. The folder is held to no fingerprint: it is
// the one the person names.
func readPrevious(p port.Ports, dir string, contracts port.Schema) (previousRelease, error) {
	root, name, err := openTyped(p.Tree, "previous release", dir)
	if err != nil {
		return previousRelease{}, err
	}
	p.Tree, dir = typedTree{Tree: p.Tree, dir: dir}, name
	data, err := previousFile(p, root, dir, FolderBundle)
	if err != nil {
		return previousRelease{}, err
	}
	last, err := bundleDerivationOf(p, BundleAsk{Previous: data, Contracts: contracts})
	if err != nil {
		return previousRelease{}, fmt.Errorf("the previous release %s: %w", dir, err)
	}
	out := previousRelease{bundle: last.Previous}
	if out.trial, err = previousTrials(p, root, contracts, last.Previous.TrialShipped); err != nil {
		return previousRelease{}, fmt.Errorf("the previous release %s: %w", dir, err)
	}
	if data, err = previousFile(p, root, dir, FolderChangelog); err != nil {
		return previousRelease{}, err
	}
	if out.changelog, err = contract.ReadChangelog(data, contract.Schemas{Check: contracts, Files: p.Assets}); err != nil {
		return previousRelease{}, fmt.Errorf("read the previous release's %s: %w", FolderChangelog, err)
	}
	return out, nil
}

// previousFile is the file name of the release folder at root, refused when
// the folder does not hold it.
func previousFile(p port.Ports, root model.Root, dir, name string) ([]byte, error) {
	data, err := p.Tree.Read(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &release.Refusal{
			Msg:  fmt.Sprintf("the previous release %s holds no %s, so it is not a release folder", dir, name),
			Hint: "give --previous the folder gragas release wrote for the last release, or leave it out for a first release", Advice: true,
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read the previous release's %s: %w", name, err)
	}
	return data, nil
}
