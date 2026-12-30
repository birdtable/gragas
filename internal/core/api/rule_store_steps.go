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
// active once a release has shipped it on trial, however long ago: a trial past
// its window is promoted on its decision too. A may goes straight to active. A rule with no
// source, or with no example pair where it needs one, is refused, and what is
// missing is named.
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
	return b.rewrite(ctx, p, target, func(r *ruleLine) error {
		switch r.Status {
		case model.Retired:
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is retired, and a retired rule is not promoted", r.ID), Hint: "write a new rule with gragas rule new"}
		case model.Active:
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is active already", r.ID), Hint: "nothing to do"}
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
	return b.rewrite(ctx, p, ruleTarget{id: req.ID, kind: "demote", argv: argv}, func(r *ruleLine) error {
		switch r.Status {
		case model.Retired:
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is retired, and a retired rule is not demoted", r.ID), Hint: "write a new rule with gragas rule new"}
		case model.Proposed:
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is proposed already", r.ID), Hint: "nothing to do"}
		case model.Active, model.Trial:
		}
		r.Status = model.Proposed
		return nil
	})
}

// holdsDecision says decisions.jsonl has a row of the decision of slug.
func (b *ruleStoreBook) holdsDecision(slug string) (bool, error) {
	r := jsonl.NewReader(bytes.NewReader(b.file("decisions.jsonl")))
	for {
		row := map[string]any{}
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("decisions.jsonl: %w", err)
		}
		if row["decision_id"] == slug {
			return true, nil
		}
	}
}

// holdsWhatAStepNeeds refuses a rule with no source, with no example pair
// where it needs one (a must or a should before trial, a may once it is
// bound), or a step with no decision of the rulebook. Every missing thing of
// the rule is named at once.
func (b *ruleStoreBook) holdsWhatAStepNeeds(r ruleLine, decision string) error {
	cited, paired, bound := len(r.Sources) > 0, len(r.Pairs) > 0, len(r.Bindings) > 0
	var missing, hints []string
	if !cited {
		missing = append(missing, "source")
		hints = append(hints, "record a source with "+newSource("<slug>")+", then cite it with gragas rule edit "+string(r.ID)+" --source <slug> --apply")
	}
	if !paired && (r.Strength != model.May || bound) {
		missing = append(missing, "example pair")
		hints = append(hints, "make its pair with gragas bind "+string(r.ID)+" <tool> <entry> --rung <rung> --run-point <point> --bad <path> --good <path> --apply")
	}
	if len(missing) > 0 {
		return &model.RuleRefused{Msg: fmt.Sprintf("%s has no %s, and a rule is not promoted without it", r.ID, strings.Join(missing, ", no ")), Hint: strings.Join(hints, "; ")}
	}
	if decision == "" {
		return &model.RuleRefused{Msg: fmt.Sprintf("%s is promoted on a decision, and none is given", r.ID), Hint: "record one with " + newDecision + ", then give its slug as --decision"}
	}
	held, err := b.holdsDecision(decision)
	if err != nil || held {
		return err
	}
	return &model.RuleRefused{Msg: "there is no decision " + decision, Hint: "record it with " + newDecision + ", then run this again"}
}

// nextStatus is the one step up the rule takes.
func (b *ruleStoreBook) nextStatus(ctx context.Context, p port.Ports, r ruleLine) (model.Status, error) {
	switch {
	case r.Strength == model.May:
		return model.Active, nil
	case r.Status == model.Proposed:
		return model.Trial, nil
	}
	chain, tagged, err := b.releasedHistory(ctx, p, r.ID)
	if err != nil {
		return r.Status, err
	}
	rule := model.Rule{ID: r.ID}
	if len(release.TrialShipped(chain, rule, tagged)) == 0 {
		return r.Status, &model.RuleRefused{Msg: fmt.Sprintf("%s is in trial and no release holds it on trial yet", r.ID), Hint: "release the rulebook, then promote it again"}
	}
	return model.Active, nil
}

// releasedHistory is the history and the release tags a trial is judged by, as
// the gate judges it (release.TrialPassed). With no release tag, or in a clone
// cut short, nothing can be counted, and that is refused as not ready: it is
// not a count of none.
func (b *ruleStoreBook) releasedHistory(ctx context.Context, p port.Ports, id model.RuleID) (release.Chain, []release.Release, error) {
	var none release.Chain
	if _, err := p.History.Base(ctx, b.root, "HEAD", "HEAD"); err != nil {
		return none, nil, fmt.Errorf("read the repository's history: %w", err)
	}
	tagged, read, err := releases(ctx, p, b.root, below(b.dir, ruleStoreHistory))
	if err != nil {
		return none, nil, fmt.Errorf("read the release tags: %w", err)
	}
	if read == 0 {
		return none, nil, &model.RuleRefused{Msg: "there is no release tag here to count the trial of " + string(id) + " by", Hint: "git fetch --tags, or release the rulebook first", NotReady: true}
	}
	return release.ReadFile(b.history), tagged, nil
}
