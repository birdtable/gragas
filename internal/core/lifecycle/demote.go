package lifecycle

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// PlanDemote plans taking an active or trial rule back to proposed, its id
// kept. The reason is required, on one line: the history line keeps it in the
// command that made it, and explain prints it while the rule stays proposed. A
// rule that is proposed already plans nothing; a retired one is refused, since
// restore is what brings it back. Once proposed, the rule may lose its last
// source with rule edit --uncite.
func PlanDemote(b model.Book, r model.DemoteRule, m Moment) (Plan, error) {
	rule, err := ruleOf(b, r.ID)
	if err != nil {
		return Plan{}, err
	}
	switch {
	case strings.TrimSpace(r.Reason) == "":
		return Plan{}, refuse("say why it goes back with --reason, on one line", "a demote needs a reason, and none was given")
	case !clean(r.Reason):
		return Plan{}, refuse("write the reason on one line", "the reason runs over more than one line")
	case rule.Status == model.Retired:
		return Plan{}, refuse("bring it back with gragas rule restore "+r.ID, "%s is retired, and a retired rule is not demoted", r.ID)
	case rule.Status == model.Proposed:
		return nothing("demote", rule, fmt.Sprintf("%s is proposed already", r.ID)), nil
	}
	before := lifecycleOf(rule)
	after := before
	after.Status = model.Proposed
	entity := "rule:" + r.ID
	d := model.Delta{Changes: []model.Change{{Entity: entity, Field: "status", Before: string(rule.Status), After: string(model.Proposed)}}}
	changes := []string{fmt.Sprintf("%s: %s, then proposed, the id kept. Reason: %s", r.ID, rule.Status, r.Reason)}
	written := []string{r.Files.Rules + ": sets status of " + r.ID, r.Files.History + ": appends one entry (demote), with the reason"}
	consumer := fmt.Sprintf("none: %s has no bindings", r.ID)
	if len(rule.Bindings) > 0 {
		consumer = fmt.Sprintf("projects lose %s of %s from their presets while it is proposed", model.Plural(len(rule.Bindings), "binding"), r.ID)
	}
	return Plan{Delta: d, Record: Record{Kind: "demote", Entity: entity, Before: &before, After: after}, Sections: sections(changes, written, consumer)}, nil
}
