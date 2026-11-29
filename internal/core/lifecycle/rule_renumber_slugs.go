package lifecycle

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// slugMoves are what a renumber of the later of two rules that took an id
// changes beyond the id: the slugs rule new made from the id, which both
// branches made alike. Each change in Entries goes to the sources or
// decisions file, each in Rule to the rule, by the id it has until the id
// changes; Lines say each in the plan's words, and Written where it lands.
type slugMoves struct {
	Entries, Rule  []model.Change
	Lines, Written []string
}

// moveSlugs plans, for the later rule that took id and becomes newID, the
// slugs rule new made from id:
//
//   - its decision decide-<id>, where the book holds that slug twice: the
//     later entry, the one the merge took from the later rule's branch,
//     becomes decide-<newID>, and the rule names it. Held once, the decision
//     is one both rules stand on, and it stays.
//   - its source own-<id>: held twice, the later entry becomes own-<newID>,
//     with its title and its locator; held once, the two branches wrote it
//     alike, and own-<newID> is added beside it. The rule cites the new slug.
//
// A slug of the rule that the book holds twice and rule new did not make is
// the person's: the renumber is refused naming it.
func moveSlugs(b model.Book, rule model.Rule, id, newID string, files model.PlanFiles) (slugMoves, error) {
	var out slugMoves
	from, to := strings.ReplaceAll(id, ".", "-"), strings.ReplaceAll(newID, ".", "-")
	entity := "rule:" + id
	decision := ""
	if rule.Reasoning != nil {
		decision = rule.Reasoning.Decision
	}
	locator := decision
	switch n := decisionsHeld(b, decision); {
	case decision == "" || n < 2:
	case decision != "decide-"+from:
		return out, refuse("give the later rule a decision of its own with gragas decision supersede "+decision+", then run the renumber again",
			"the decision %s is written twice, and %s names it; rule new did not make the slug from the id, so the renumber leaves it to you", decision, id)
	default:
		want := "decide-" + to
		if hasDecision(b, want) {
			return out, refuse("remove or rename the decision "+want, "the decision %s is in the book already", want)
		}
		later := lastBySlug(b.Decisions, decision, func(d model.Decision) string { return d.Slug })
		out.Entries = append(out.Entries, model.Change{Entity: "decision:" + decision, Field: "slug", Before: decision, After: want})
		out.Rule = append(out.Rule, model.Change{Entity: entity, Field: "reasoning.decision", Before: decision, After: want})
		out.Lines = append(out.Lines, fmt.Sprintf("the later decision %s (%s) becomes %s, and the rule names it", decision, later.Title, want))
		out.Written = append(out.Written, files.Decisions+": sets the slug of the later decision "+decision+" to "+want)
		locator = want
	}
	for _, c := range rule.Sources {
		n := sourcesHeld(b, c.Ref)
		if c.Ref != "own-"+from {
			if n > 1 {
				return out, refuse("give the later of the two sources "+c.Ref+" a slug of its own, cite it from the rule in place of "+c.Ref+", and run the renumber again",
					"the source %s is written twice, and %s cites it; rule new did not make the slug from the id, so the renumber leaves it to you", c.Ref, id)
			}
			continue
		}
		want := "own-" + to
		if hasSource(b, want) {
			return out, refuse("remove or rename the source "+want, "the source %s is in the book already", want)
		}
		title := "Own decision on " + newID
		if n > 1 {
			later := lastBySlug(b.Sources, c.Ref, func(s model.Source) string { return s.Slug })
			source := "source:" + c.Ref
			out.Entries = append(out.Entries, model.Change{Entity: source, Field: "title", Before: later.Title, After: title})
			if later.Locator != locator {
				out.Entries = append(out.Entries, model.Change{Entity: source, Field: "locator", Before: later.Locator, After: locator})
			}
			out.Entries = append(out.Entries, model.Change{Entity: source, Field: "slug", Before: c.Ref, After: want})
			out.Lines = append(out.Lines, fmt.Sprintf("the later source %s becomes %s, on %s", c.Ref, want, locator))
			out.Written = append(out.Written, files.Sources+": sets the slug of the later source "+c.Ref+" to "+want+", with its title and locator")
		} else {
			out.Entries = append(out.Entries, model.Change{Entity: "source:" + want, After: fmt.Sprintf(
				"slug: %s\nkind: %s\ntitle: %s\nlocator: %s\n", want, model.SourceOwnDecision, scalar(title), locator)})
			out.Lines = append(out.Lines, fmt.Sprintf("add source %s (own decision, on %s): %s stays the other rule's", want, locator, c.Ref))
			out.Written = append(out.Written, files.Sources+": adds source "+want)
		}
		moved := c
		moved.Ref = want
		out.Rule = append(out.Rule,
			model.Change{Entity: entity, Field: "sources{}", Before: citationRecord(c)},
			model.Change{Entity: entity, Field: "sources{}", After: citationRecord(moved)})
	}
	return out, nil
}

func decisionsHeld(b model.Book, slug string) int {
	n := 0
	for _, d := range b.Decisions {
		if d.Slug == slug {
			n++
		}
	}
	return n
}

func sourcesHeld(b model.Book, slug string) int {
	n := 0
	for _, s := range b.Sources {
		if s.Slug == slug {
			n++
		}
	}
	return n
}

// lastBySlug is the last entry of xs whose slug is slug: of two a merge kept,
// the one the later rule's branch wrote.
func lastBySlug[T any](xs []T, slug string, slugOf func(T) string) T {
	var out T
	for _, x := range xs {
		if slugOf(x) == slug {
			out = x
		}
	}
	return out
}
