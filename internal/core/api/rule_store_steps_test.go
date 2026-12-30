package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// stepSources and stepPairs are what a step needs of a rule's line.
const (
	stepSources = `,"sources":[{"ref":"go-blog"}]`
	stepPairs   = `,"pairs":[{"number":1}]`
)

// stepRule is one rule's line with the given strength and status, a source and
// a pair.
func stepRule(strength model.Strength, status model.Status) string {
	return `{"id":"go.style.1","statement":"Wrap errors.","strength":"` + string(strength) + `","status":"` + string(status) + `","origin":"authored","tags":["go","lang"]` + stepSources + stepPairs + "}\n"
}

// stepBook is a rulebook with one rule, the decision a step stands on and the
// row of one tool.
func stepBook(rule string) map[string]string {
	return map[string]string{
		"history.jsonl": "", "rulebook.json": `{"trial_releases":2}` + "\n", rulesAt: rule,
		"decisions.jsonl": `{"decision_id":"wrap"}` + "\n",
		"tools.jsonl":     `{"tool_id":"golangci-lint","description":"Lints Go source.","hand_written_presets":false}` + "\n",
	}
}

func stepWorld(t *testing.T, files map[string]string, tags map[string]porttesting.Rev) (*porttesting.World, port.Ports, model.Root) {
	t.Helper()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{})
	w.Instant(ruleStoreAt())
	root := w.Seed("/book", files)
	w.SeedRepo(root, porttesting.Repo{Tags: tags, Bases: map[[2]string]string{{"HEAD", "HEAD"}: strings.Repeat("a", 40)}})
	return w, w.Ports(), root
}

func tagOf(commit, history string) porttesting.Rev {
	return porttesting.Rev{Commit: strings.Repeat(commit, 40), Files: map[string]string{"history.jsonl": history}}
}

func promote(t *testing.T, p port.Ports, root model.Root) (*model.RuleStorePlan, error) {
	t.Helper()
	return coreapi.PlanRulePromote(context.Background(), p, model.ChangeAsk{Root: root}, "me", barred, model.PromoteStoredRule{ID: "go.style.1", Decision: "wrap"})
}

// TestAPromoteNamesWhatTheRuleLacks: a rule with no source or no example pair,
// and a step with no decision of the rulebook, is refused by name; a may that
// no binding holds needs no pair and goes straight to active.
// Risk: a rule reaches trial with nothing to show for it.
func TestAPromoteNamesWhatTheRuleLacks(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		drop, decision, want string
	}{
		"no source or pair":   {drop: "both", decision: "wrap", want: "go.style.1 has no source, no example pair,"},
		"no decision":         {want: "none is given"},
		"an unknown decision": {decision: "other", want: "there is no decision other"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := stepBook(stepRule(model.Must, model.Proposed))
			if tc.drop == "both" {
				files[rulesAt] = strings.Replace(files[rulesAt], stepSources+stepPairs, "", 1)
			}
			_, p, root := stepWorld(t, files, nil)
			_, err := coreapi.PlanRulePromote(context.Background(), p, model.ChangeAsk{Root: root}, "me", barred, model.PromoteStoredRule{ID: "go.style.1", Decision: tc.decision})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
			var r *model.RuleRefused
			if tc.drop == "both" && (!errors.As(err, &r) || !strings.Contains(r.Hint, "gragas rule edit go.style.1 --source <slug> --apply")) {
				t.Fatalf("the refusal does not say what command cites a source: %+v", r)
			}
			if tc.decision == "other" && (!errors.As(err, &r) || !strings.Contains(r.Hint, "gragas decision new --slug <slug>")) {
				t.Fatalf("the refusal does not say what command records it: %+v", r)
			}
		})
	}
	t.Run("a may with no binding", func(t *testing.T) {
		t.Parallel()
		files := stepBook(stepRule(model.May, model.Proposed))
		files[rulesAt] = strings.Replace(files[rulesAt], stepPairs, "", 1)
		_, p, root := stepWorld(t, files, nil)
		plan, err := promote(t, p, root)
		if err != nil || plan.Rule.Status != model.Active || plan.Entry.Decision != "wrap" {
			t.Fatalf("got %+v, %v", plan, err)
		}
	})
}

// TestATrialEndsOnlyAfterAReleaseThatHoldsIt: a must goes to trial, and on to
// active only once a release tag holds the entry that put it on trial, however
// many have since: past its window the step is still taken, on its decision. A
// tag made before the trial opens no way, and with no tag at all the step is
// not ready rather than refused.
// Risk: a rule is active with no release ever having warned of it.
func TestATrialEndsOnlyAfterAReleaseThatHoldsIt(t *testing.T) {
	t.Parallel()
	w, p, root := stepWorld(t, stepBook(stepRule(model.Must, model.Proposed)), nil)
	plan, err := promote(t, p, root)
	ruleApplied(t, p, root, plan, err)
	if plan.Rule.Status != model.Trial {
		t.Fatalf("the first step leaves %q", plan.Rule.Status)
	}
	trial, _ := w.File(root, "history.jsonl")
	rules, _ := w.File(root, rulesAt)

	for name, tc := range map[string]struct {
		tags     map[string]porttesting.Rev
		want     string
		notReady bool
		later    time.Duration // since the trial began
	}{
		"no tag":            {want: "no release tag", notReady: true},
		"a tag from before": {tags: map[string]porttesting.Rev{"v1.0.0": tagOf("b", "")}, want: "no release holds it on trial"},
		"past the window": {tags: map[string]porttesting.Rev{"v1.0.0": tagOf("b", trial), "v1.1.0": tagOf("c", trial), "v1.2.0": tagOf("d", trial)},
			later: 31 * 24 * time.Hour},
		"releases days apart": {tags: map[string]porttesting.Rev{"v1.0.0": tagOf("b", trial), "v1.1.0": tagOf("c", trial), "v1.2.0": tagOf("d", trial)},
			later: 4 * 24 * time.Hour},
		"one release": {tags: map[string]porttesting.Rev{"v1.0.0": tagOf("b", ""), "v1.1.0": tagOf("c", trial)}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := stepBook(rules)
			files["history.jsonl"] = trial
			w, p, root := stepWorld(t, files, tc.tags)
			w.Instant(ruleStoreAt().Add(tc.later))
			plan, err := promote(t, p, root)
			if tc.want == "" {
				if err != nil || plan.Rule.Status != model.Active {
					t.Fatalf("got %+v, %v, want active", plan, err)
				}
				return
			}
			var r *model.RuleRefused
			if !errors.As(err, &r) || !strings.Contains(r.Msg, tc.want) || r.NotReady != tc.notReady {
				t.Fatalf("got %v, want %q, not ready %v", err, tc.want, tc.notReady)
			}
			// A hint with the id in a command is a false line once the id is masked.
			if strings.Contains(r.Hint, "go.style.1") || strings.Contains(r.Hint, "gragas rule retire") {
				t.Errorf("the hint names the rule: %q", r.Hint)
			}
		})
	}
}

// TestALatePromotionStandsOnADecision: a trial past its window, three releases
// of two and 30 days old, is promoted on a decision the rulebook holds, and
// refused with none or with one it does not hold.
// Risk: a late trial can only be retired, or is promoted with nothing decided.
func TestALatePromotionStandsOnADecision(t *testing.T) {
	t.Parallel()
	w, p, root := stepWorld(t, stepBook(stepRule(model.Must, model.Proposed)), nil)
	plan, err := promote(t, p, root)
	ruleApplied(t, p, root, plan, err)
	trial, _ := w.File(root, "history.jsonl")
	rules, _ := w.File(root, rulesAt)
	for name, tc := range map[string]struct{ decision, want string }{
		"a held decision":     {decision: "wrap"},
		"no decision":         {want: "none is given"},
		"an unknown decision": {decision: "other", want: "there is no decision other"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := stepBook(rules)
			files["history.jsonl"] = trial
			w, p, root := stepWorld(t, files, map[string]porttesting.Rev{"v1.0.0": tagOf("b", trial), "v1.1.0": tagOf("c", trial), "v1.2.0": tagOf("d", trial)})
			w.Instant(ruleStoreAt().Add(31 * 24 * time.Hour))
			plan, err := coreapi.PlanRulePromote(context.Background(), p, model.ChangeAsk{Root: root}, "me", barred, model.PromoteStoredRule{ID: "go.style.1", Decision: tc.decision})
			if tc.want == "" {
				if err != nil || plan.Rule.Status != model.Active || plan.Entry.Decision != "wrap" {
					t.Fatalf("got %+v, %v, want active on wrap", plan, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

// TestATrialShippedByTheOldFormStillCounts: a release made while the rulebook
// was kept as YAML holds the entry as that form wrote it, in history.jsonl at
// the same path; the same line in a rulebook of tables has the same digest, so
// the release counts.
// Risk: every running trial starts again at the conversion.
func TestATrialShippedByTheOldFormStillCounts(t *testing.T) {
	t.Parallel()
	const old = `{"after":{"status":"trial"},"before":{"status":"proposed"},"decision":"wrap","entity":"rule:go.style.1","format":3,"kind":"promote","number":1,"plan":"sha256:0000000000000000000000000000000000000000000000000000000000000000","when":"2026-11-01T10:00:00Z","who":"me"}` + "\n"
	if n := len(release.ReadFile([]byte(old)).Entries); n != 1 {
		t.Fatalf("the old line reads as %d entries", n)
	}
	files := stepBook(stepRule(model.Must, model.Trial))
	files["history.jsonl"] = old
	_, p, root := stepWorld(t, files, map[string]porttesting.Rev{"v0.1.0": tagOf("b", old)})
	plan, err := promote(t, p, root)
	if err != nil || plan.Rule.Status != model.Active {
		t.Fatalf("got %+v, %v, want active", plan, err)
	}
}

// TestARetirementsReasonIsOneLine: a reason of spaces or of two lines is
// refused, as a demote's is, and nothing is planned.
// Risk: a history line holds a reason no one can read as one.
func TestARetirementsReasonIsOneLine(t *testing.T) {
	t.Parallel()
	_, p, root := stepWorld(t, stepBook(stepRule(model.Must, model.Active)), nil)
	for _, reason := range []string{" ", "two\nlines"} {
		req := model.RetireStoredRule{ID: "go.style.1", Reason: reason}
		if _, err := coreapi.PlanRuleRetire(context.Background(), p, model.ChangeAsk{Root: root}, "me", barred, req); err == nil || !strings.Contains(err.Error(), "one line") {
			t.Errorf("%q: %v, want it refused", reason, err)
		}
	}
}

// TestADemoteKeepsItsReason: an active or trial rule goes back to proposed with
// the reason in the entry's command; with no reason, or for a proposed rule,
// nothing is planned.
// Risk: a rule loses its standing and nobody can tell why.
func TestADemoteKeepsItsReason(t *testing.T) {
	t.Parallel()
	_, p, root := stepWorld(t, stepBook(stepRule(model.Must, model.Active)), nil)
	demote := func(reason string) (*model.RuleStorePlan, error) {
		return coreapi.PlanRuleDemote(context.Background(), p, model.ChangeAsk{Root: root}, "me", barred, model.DemoteStoredRule{ID: "go.style.1", Reason: reason})
	}
	if _, err := demote(" "); err == nil || !strings.Contains(err.Error(), "needs a reason") {
		t.Errorf("a blank reason: %v", err)
	}
	plan, err := demote("no source holds")
	ruleApplied(t, p, root, plan, err)
	if plan.Rule.Status != model.Proposed || plan.Entry.Command != "gragas|rule|demote|go.style.1|--reason|no source holds" {
		t.Errorf("got %q, %q", plan.Rule.Status, plan.Entry.Command)
	}
	if _, err := demote("again"); err == nil || !strings.Contains(err.Error(), "proposed already") {
		t.Errorf("a proposed rule: %v", err)
	}
}
