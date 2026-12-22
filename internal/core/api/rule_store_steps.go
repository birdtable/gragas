package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A rule moves one step of its life: proposed, trial, active, and back to
// proposed.

// PlanRulePromote plans the step up of a rule, on a decision the rulebook
// holds: a must or a should goes from proposed to trial, and from trial to
// active once a release has shipped it on trial and no more releases than
// trial_releases have; a may goes straight to active. A rule with no source,
// or with no example pair where it needs one, is refused, and what is missing
// is named.
func PlanRulePromote(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.PromoteStoredRule) (*model.RuleStorePlan, error) {
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	argv := []string{"gragas", "rule", "promote", string(req.ID)}
	if req.Decision != "" {
		argv = append(argv, "--decision", req.Decision)
	}
	target := ruleTarget{id: req.ID, kind: "promote", argv: argv, decision: req.Decision}
	return b.rewrite(ctx, p, target, func(r *model.StoredRule) error {
		switch r.Status {
		case model.Retired:
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is retired, and a retired rule is not promoted", r.RuleID), Hint: "write a new rule with gragas rule new"}
		case model.Active:
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is active already", r.RuleID), Hint: "nothing to do"}
		case model.Proposed, model.Trial:
		}
		if err := b.holdsWhatAStepNeeds(*r, req.Decision); err != nil {
			return err
		}
		next, err := b.nextStatus(ctx, p, *r)
		r.Status = next
		return err
	})
}

// PlanRuleDemote plans an active or trial rule back to proposed, for a reason
// on one line that the entry's command keeps.
func PlanRuleDemote(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.DemoteStoredRule) (*model.RuleStorePlan, error) {
	if strings.TrimSpace(req.Reason) == "" || strings.ContainsAny(req.Reason, "\r\n") {
		return nil, &model.RuleRefused{Msg: "a demote needs a reason, on one line", Hint: "give it as --reason"}
	}
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	argv := []string{"gragas", "rule", "demote", string(req.ID), "--reason", req.Reason}
	return b.rewrite(ctx, p, ruleTarget{id: req.ID, kind: "demote", argv: argv}, func(r *model.StoredRule) error {
		switch r.Status {
		case model.Retired:
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is retired, and a retired rule is not demoted", r.RuleID), Hint: "write a new rule with gragas rule new"}
		case model.Proposed:
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is proposed already", r.RuleID), Hint: "nothing to do"}
		case model.Active, model.Trial:
		}
		r.Status = model.Proposed
		return nil
	})
}

// stepRow is what a step reads of the rows of the tables beside the rules.
type stepRow struct {
	RuleID        model.RuleID `json:"rule_id"`
	DecisionID    string       `json:"decision_id"`
	TrialReleases int          `json:"trial_releases"`
}

// tableRows are the rows of the table file name.
func (b *ruleStoreBook) tableRows(name string) ([]stepRow, error) {
	var out []stepRow
	r := jsonl.NewReader(bytes.NewReader(b.files[name]))
	for {
		row := map[string]any{}
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		var s stepRow
		if id, ok := row["rule_id"].(string); ok {
			s.RuleID = model.RuleID(id)
		}
		if d, ok := row["decision_id"].(string); ok {
			s.DecisionID = d
		}
		if n, ok := row["trial_releases"].(float64); ok {
			s.TrialReleases = int(n)
		}
		out = append(out, s)
	}
}

// hasRow is whether the table file name has a row of the rule.
func (b *ruleStoreBook) hasRow(name string, id model.RuleID) (bool, error) {
	rows, err := b.tableRows(name)
	for _, r := range rows {
		if r.RuleID == id {
			return true, nil
		}
	}
	return false, err
}

// holdsWhatAStepNeeds refuses a rule with no source, with no example pair
// where it needs one (a must or a should before trial, a may once it is
// bound), or a step with no decision of the rulebook. Every missing thing of
// the rule is named at once.
func (b *ruleStoreBook) holdsWhatAStepNeeds(r model.StoredRule, decision string) error {
	cited, err := b.hasRow("rule_sources.jsonl", r.RuleID)
	if err != nil {
		return err
	}
	paired, err := b.hasRow("example_pairs.jsonl", r.RuleID)
	if err != nil {
		return err
	}
	bound, err := b.hasRow("bindings.jsonl", r.RuleID)
	if err != nil {
		return err
	}
	var missing, hints []string
	if !cited {
		missing = append(missing, "source")
		hints = append(hints, "add its line to rule_sources.jsonl")
	}
	if !paired && (r.Strength != model.May || bound) {
		missing = append(missing, "example pair")
		hints = append(hints, "add its line to example_pairs.jsonl")
	}
	if len(missing) > 0 {
		return &model.RuleRefused{Msg: fmt.Sprintf("%s has no %s, and a rule is not promoted without it", r.RuleID, strings.Join(missing, ", no ")), Hint: strings.Join(hints, "; ")}
	}
	if decision == "" {
		return &model.RuleRefused{Msg: fmt.Sprintf("%s is promoted on a decision, and none is given", r.RuleID), Hint: "give --decision with the decision_id of a line of decisions.jsonl"}
	}
	rows, err := b.tableRows("decisions.jsonl")
	if err != nil {
		return err
	}
	for _, d := range rows {
		if d.DecisionID == decision {
			return nil
		}
	}
	return &model.RuleRefused{Msg: "there is no decision " + decision, Hint: "add a line to decisions.jsonl with decision_id, title, text, rejected, cited_sources, cited_rules, cited_bindings (each a list, [] when none), who and decided_on (YYYY-MM-DD), then run this again"}
}

// nextStatus is the one step up the rule takes.
func (b *ruleStoreBook) nextStatus(ctx context.Context, p port.Ports, r model.StoredRule) (model.Status, error) {
	switch {
	case r.Strength == model.May:
		return model.Active, nil
	case r.Status == model.Proposed:
		return model.Trial, nil
	}
	shipped, err := b.shippedOnTrial(ctx, p, r.RuleID)
	if err != nil {
		return r.Status, err
	}
	if shipped == 0 {
		return r.Status, &model.RuleRefused{Msg: fmt.Sprintf("%s is in trial and no release holds it on trial yet", r.RuleID), Hint: "release the rulebook, then promote it again"}
	}
	rows, err := b.tableRows("rulebook.jsonl")
	if err != nil {
		return r.Status, err
	}
	for _, row := range rows {
		if row.TrialReleases > 0 && shipped > row.TrialReleases {
			return r.Status, &model.RuleRefused{
				Msg:  fmt.Sprintf("the trial of %s is past its window of %d releases: %d have shipped it", r.RuleID, row.TrialReleases, shipped),
				Hint: "retire it with gragas rule retire " + string(r.RuleID) + ", or raise trial_releases in rulebook.jsonl",
			}
		}
	}
	return model.Active, nil
}

// shippedOnTrial counts the release tags whose history holds an entry that
// left the rule on trial, as the gate's trial window counts them. With no
// release tag, or in a clone cut short, nothing can be counted, and that is
// refused as not ready: it is not a count of none.
func (b *ruleStoreBook) shippedOnTrial(ctx context.Context, p port.Ports, id model.RuleID) (int, error) {
	if _, err := p.History.Base(ctx, b.root, "HEAD", "HEAD"); err != nil {
		return 0, fmt.Errorf("read the repository's history: %w", err)
	}
	tagged, read, err := releases(ctx, p, b.root, below(b.dir, ruleStoreHistory))
	if err != nil {
		return 0, fmt.Errorf("read the release tags: %w", err)
	}
	if read == 0 {
		return 0, &model.RuleRefused{Msg: "there is no release tag here to count the trial of " + string(id) + " by", Hint: "git fetch --tags, or release the rulebook first", NotReady: true}
	}
	return len(release.TrialShipped(release.ReadFile(b.history), model.Rule{ID: id}, tagged)), nil
}
