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
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// previousRelease is what the next release is made from, read from the
// folder of the release before it.
type previousRelease struct {
	// bundle is the part of the bundle the next release is compared with.
	bundle *model.Bundle
	// trial is the versions that shipped each rule on trial, by its id.
	trial map[model.RuleID][]string
	// changelog is every release so far, newest first.
	changelog model.Changelog
}

// readPrevious reads the release folder at dir: its bundle.json, through the
// contract's reader, and its changelog.json, which the next release's
// changelog carries forward whole. A folder that holds neither file is no
// release folder, and is refused naming what to give instead.
func readPrevious(p port.Ports, dir string, contracts port.Schema) (previousRelease, error) {
	root, err := p.Tree.Open(dir)
	if err != nil {
		return previousRelease{}, fmt.Errorf("open the previous release %s: %w", dir, err)
	}
	s := contract.Schemas{Check: contracts, Files: p.Assets}
	data, err := previousFile(p, root, dir, FolderBundle)
	if err != nil {
		return previousRelease{}, err
	}
	doc, err := contract.ReadBundle(data, s)
	if err != nil {
		return previousRelease{}, fmt.Errorf("read the previous release's %s: %w", FolderBundle, err)
	}
	prev := previousOf(doc)
	out := previousRelease{bundle: &prev, trial: map[model.RuleID][]string{}}
	for _, r := range doc.Rules {
		if len(r.TrialShipped) > 0 {
			for _, v := range r.TrialShipped {
				out.trial[model.RuleID(r.ID)] = append(out.trial[model.RuleID(r.ID)], string(v))
			}
		}
	}
	if data, err = previousFile(p, root, dir, FolderChangelog); err != nil {
		return previousRelease{}, err
	}
	if out.changelog, err = contract.ReadChangelog(data, s); err != nil {
		return previousRelease{}, fmt.Errorf("read the previous release's %s: %w", FolderChangelog, err)
	}
	return out, nil
}

// previousFile is the file name of the release folder at root, refused when
// the folder does not hold it.
func previousFile(p port.Ports, root model.Root, dir, name string) ([]byte, error) {
	data, err := p.Tree.Read(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &lifecycle.Refusal{
			Msg:  fmt.Sprintf("the previous release %s holds no %s, so it is not a release folder", dir, name),
			Hint: "give --previous the folder gragas release wrote for the last release, or leave it out for a first release",
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read the previous release's %s: %w", name, err)
	}
	return data, nil
}
