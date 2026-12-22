package coreapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// trialRow is a row of rule_trials: a release that shipped a rule on trial.
type trialRow struct {
	Rule    model.RuleID `json:"rule_id"`
	Version string       `json:"version"`
	Number  int          `json:"number"`
}

// trialFiles are the rows of rule_trials, as the file the store reads them
// from: none where no rule was shipped on trial. Each rule's releases are in
// release order.
func trialFiles(trials map[model.RuleID][]string) ([]model.StoreFile, error) {
	ids := make([]model.RuleID, 0, len(trials))
	for id := range trials {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var data []byte
	for _, id := range ids {
		for i, name := range trials[id] {
			line, err := json.Marshal(trialRow{Rule: id, Version: strings.TrimPrefix(name, "v"), Number: i + 1})
			if err != nil {
				return nil, fmt.Errorf("write the rule_trials rows: %w", err)
			}
			data = append(append(data, line...), '\n')
		}
	}
	if data == nil {
		return nil, nil
	}
	return []model.StoreFile{{Name: contract.StandingTableFiles()["rule_trials"], Data: data}}, nil
}

// trialsUncounted is what is said where a rule is on trial and the releases
// that shipped it cannot be counted: why, and the way on where there is one.
func trialsUncounted(why ...string) string {
	return "the releases that shipped a rule on trial: not counted, since " + strings.Join(why, "; ")
}

// anyOnTrial reports whether a rule of rules is on trial.
func anyOnTrial(rules []model.Rule) bool {
	return slices.ContainsFunc(rules, func(r model.Rule) bool { return r.Status == model.Trial })
}

// releaseTrials are the releases that shipped each rule of rules on trial, as
// the bundle of the release c lists them. A release with no bundle lists none,
// which is said where a rule is on trial.
func releaseTrials(c releaseContent, rules []model.Rule) model.Trials {
	out := model.Trials{Releases: c.trials}
	if c.fromTables && anyOnTrial(rules) {
		out.NotCounted = trialsUncounted("the pinned release holds no bundle, which is where they are counted")
	}
	return out
}

// bookTrials are the release tags that shipped each rule of book now on trial,
// in version order, as the gate's trial window counts them
// (release.TrialShipped). dir is the folder of the rulebook at root. With no
// repository of its own, a clone cut short, no git that answers or no release
// tag, nothing is counted and the answer says why: it is not a count of none.
func bookTrials(ctx context.Context, p port.Ports, root model.Root, dir string, book model.Book) (model.Trials, error) {
	var none model.Trials
	if !anyOnTrial(book.Rules) {
		return none, nil
	}
	repo, err := p.Tree.FS(root)
	if err != nil {
		return none, err
	}
	if _, err := fs.Stat(repo, ".git"); errors.Is(err, fs.ErrNotExist) {
		return model.Trials{NotCounted: trialsUncounted("this folder is not the top of a git repository")}, nil
	} else if err != nil {
		return none, fmt.Errorf("look for the repository: %w", err)
	}
	// Asked first, as a promotion asks: on a history cut short it refuses.
	if _, err := p.History.Base(ctx, root, "HEAD", "HEAD"); err != nil {
		return trialsStopped(err)
	}
	hist := join(dir, format.HistoryFile)
	tagged, read, err := releases(ctx, p, root, hist)
	if err != nil {
		return trialsStopped(err)
	}
	if read == 0 {
		return model.Trials{NotCounted: trialsUncounted("there is no release tag here to count them by", "git fetch --tags, or release the rulebook first")}, nil
	}
	slices.SortFunc(tagged, func(a, b release.Release) int {
		return model.CompareVersions(strings.TrimPrefix(a.Name, "v"), strings.TrimPrefix(b.Name, "v"))
	})
	data, err := readOr(p.Tree, root, hist)
	if err != nil {
		return none, err
	}
	chain := release.ReadFile(data)
	out := model.Trials{Releases: map[model.RuleID][]string{}}
	for _, r := range book.Rules {
		if names := release.TrialShipped(chain, r, tagged); r.Status == model.Trial && len(names) > 0 {
			out.Releases[r.ID] = names
		}
	}
	return out, nil
}

// trialsStopped is err, which stopped the count of releases, as why they were
// not counted where git says so, and as the run's failure where it does not.
func trialsStopped(err error) (model.Trials, error) {
	published := trialsUncounted("git did not answer for the repository's history", "gragas query says why")
	if errors.Is(err, port.ErrNoRev) {
		published = trialsUncounted("git holds no such commit here", "gragas query says why")
	}
	if r, ok := AsRefusal(err); ok {
		// A clone cut short lacks its tags' history and may lack the tags.
		way := strings.ReplaceAll(strings.Join(r.Steps(), ", then "), "--unshallow", "--unshallow --tags")
		return model.Trials{NotCounted: trialsUncounted(r.Observed(), way), Published: published}, nil
	}
	if errors.Is(err, port.ErrUnavailable) || errors.Is(err, port.ErrNoRev) {
		return model.Trials{NotCounted: trialsUncounted(err.Error()), Published: published}, nil
	}
	return model.Trials{}, fmt.Errorf("count the releases of the rules on trial: %w", err)
}

// saidIfRead sets on a what of unheld the query reads: the trials' sentence
// where q reads rule_trials, and no history where it reads rule_history.
func saidIfRead(ctx context.Context, s port.Store, q model.QueryAsk, files []string, unheld model.QueryUnheld, a *model.QueryAnswer) error {
	if unheld.Trials != "" {
		reads, err := readsFrom(ctx, s, q, files, "rule_trials", link.Definitions())
		if err != nil {
			return err
		}
		if reads {
			a.TrialsUncounted = unheld.Trials
		}
	}
	if !unheld.History {
		return nil
	}
	var err error
	a.NoHistory, err = readsFrom(ctx, s, q, files, "rule_history", link.Definitions())
	return err
}
