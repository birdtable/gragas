package coreapi

import (
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releaseTrials are the releases that shipped each rule of rules now on trial,
// as the pinned release got lists them in its changelog.json. A release with
// none lists none, which is said where a rule is on trial.
func releaseTrials(p port.Ports, got *pinnedRelease, contracts port.Schema, rules []model.Rule) (model.Trials, error) {
	if got.entries != nil {
		return joinedTrials(p, got, contracts)
	}
	out := model.Trials{}
	if listedDigest(got.held, FolderChangelog) == "" {
		if anyOnTrial(rules) {
			out.NotCounted = trialsUncounted("the pinned release holds no changelog.json, which is where they are counted")
		}
		return out, nil
	}
	data, err := listedFile(p.Tree, got.held, FolderChangelog, "its rules on trial are not counted")
	if err != nil {
		return model.Trials{}, err
	}
	log, err := contract.ReadChangelog(data, contract.Schemas{Check: contracts, Files: p.Assets})
	if err != nil {
		return model.Trials{}, fmt.Errorf("read the release's %s: %w", FolderChangelog, err)
	}
	all := trialsListed(log)
	out.Releases = map[model.RuleID][]string{}
	for _, r := range rules {
		if names := shippedUnder(all, r); r.Status == model.Trial && len(names) > 0 {
			out.Releases[r.ID] = names
		}
	}
	return out, nil
}

// withListed is rel with what the release of b lists of itself: the rules it
// ships on trial and its checker code.
func withListed(rel model.ChangelogRelease, b model.Bundle) model.ChangelogRelease {
	rel.OnTrial = nil
	for _, id := range slices.Sorted(maps.Keys(b.TrialShipped)) {
		if slices.Contains(b.TrialShipped[id], rel.Version) {
			rel.OnTrial = append(rel.OnTrial, id)
		}
	}
	rel.Code = nil
	for _, c := range b.Code {
		rel.Code = append(rel.Code, model.ListedChecker{
			Name: c.Name, Publisher: c.Publisher, Tool: c.Tool, Licence: c.Licence,
			Digest: c.Digest, TestsPresent: c.TestsPresent, ByReference: c.From != "",
		})
	}
	return rel
}

// trialsListed is the releases of log that shipped each rule on trial, by the
// id the rule had in that release, oldest release first.
func trialsListed(log model.Changelog) map[model.RuleID][]string {
	out := map[model.RuleID][]string{}
	for _, r := range slices.Backward(log.Releases) {
		for _, id := range r.OnTrial {
			out[id] = append(out[id], r.Version)
		}
	}
	return out
}
