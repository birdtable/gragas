package coreapi

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// previousTrials is the releases that shipped each rule on trial up to the
// release folder at root: what its trials.json lists, or, for a release made
// before there was one, what its bundle lists.
func previousTrials(p port.Ports, root model.Root, contracts port.Schema, bundled map[model.RuleID][]string) (map[model.RuleID][]string, error) {
	data, err := p.Tree.Read(root, FolderTrials)
	if errors.Is(err, fs.ErrNotExist) {
		return bundled, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the previous release's %s: %w", FolderTrials, err)
	}
	out, err := contract.ReadTrials(data, contract.Schemas{Check: contracts, Files: p.Assets})
	if err != nil {
		return nil, fmt.Errorf("read the previous release's %s: %w", FolderTrials, err)
	}
	return out, nil
}

// releaseTrials are the releases that shipped each rule of rules now on trial,
// as the pinned release got lists them: in its trials.json where it has one,
// else in its bundle. A release with neither lists none, which is said where a
// rule is on trial.
func releaseTrials(p port.Ports, got *pinnedRelease, contracts port.Schema, rules []model.Rule) (model.Trials, error) {
	out := model.Trials{Releases: got.trials}
	if listedDigest(got.held, FolderTrials) == "" {
		if got.fromTables && anyOnTrial(rules) {
			out.NotCounted = trialsUncounted("the pinned release holds no bundle and no trials.json, which is where they are counted")
		}
		return out, nil
	}
	data, err := listedFile(p.Tree, got.held, FolderTrials, "its rules on trial are not counted")
	if err != nil {
		return model.Trials{}, err
	}
	all, err := contract.ReadTrials(data, contract.Schemas{Check: contracts, Files: p.Assets})
	if err != nil {
		return model.Trials{}, fmt.Errorf("read the release's %s: %w", FolderTrials, err)
	}
	out.Releases = map[model.RuleID][]string{}
	for _, r := range rules {
		if r.Status == model.Trial && len(all[r.ID]) > 0 {
			out.Releases[r.ID] = all[r.ID]
		}
	}
	return out, nil
}
