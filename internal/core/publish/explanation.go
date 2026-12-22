package publish

// A rule's page is a rendering of its explanation: statement, reasoning,
// examples and sources.

import (
	"context"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ruleReason is why a rule is as it is.
type ruleReason struct {
	definition, decision string
	pros, cons           []string
}

// readReasons are the rows of rule_reasoning by rule.
func readReasons(ctx context.Context, rb port.Rulebook) (map[string]ruleReason, error) {
	out := map[string]ruleReason{}
	rows, err := ask(ctx, rb, "rule_reasoning", "SELECT rule_id, definition, decision FROM rule_reasoning ORDER BY rule_id",
		"rule_id", "definition", "decision")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r[0]] = ruleReason{definition: r[1], decision: r[2]}
	}
	for _, side := range []string{"pro", "con"} {
		rows, err := ask(ctx, rb, "rule_reasoning's "+side+"s", `SELECT rule_id, item FROM (
SELECT rule_id, generate_subscripts(`+side+`s, 1) AS n, unnest(`+side+`s) AS item FROM rule_reasoning) ORDER BY rule_id, n`,
			"rule_id", "item")
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			why := out[r[0]]
			if side == "pro" {
				why.pros = append(why.pros, r[1])
			} else {
				why.cons = append(why.cons, r[1])
			}
			out[r[0]] = why
		}
	}
	return out, nil
}

// explanation is the reasoning and the examples of a rule's page, "" for a rule
// that has neither: no heading stands over nothing.
func explanation(why ruleReason, pairs []model.RulePair) (string, error) {
	var text strings.Builder
	var reasons []string
	if why.definition != "" {
		reasons = append(reasons, docsInline(why.definition)+"\n")
	}
	for _, side := range []struct {
		word  string
		items []string
	}{{"For", why.pros}, {"Against", why.cons}} {
		if len(side.items) == 0 {
			continue
		}
		lines := make([]string, 0, len(side.items))
		for _, item := range side.items {
			lines = append(lines, "- "+docsInline(item)+"\n")
		}
		reasons = append(reasons, side.word+":\n\n"+strings.Join(lines, ""))
	}
	if why.decision != "" {
		to, err := docsPath("decisions", why.decision)
		if err != nil {
			return "", err
		}
		reasons = append(reasons, "Decision: ["+docsInline(why.decision)+"](../"+to+").\n")
	}
	if len(reasons) > 0 {
		text.WriteString("\n## Reasoning\n\n" + strings.Join(reasons, "\n"))
	}
	if len(pairs) > 0 {
		text.WriteString("\n## Examples\n")
	}
	for i, pair := range pairs {
		if len(pairs) > 1 {
			fmt.Fprintf(&text, "\n### Example %d\n", i+1)
		}
		if pair.Good.File == "" {
			text.WriteString("\n" + docsInline(pair.Good.Text) + "\n")
			continue
		}
		text.WriteString("\nBad:\n\n" + exampleBlock(pair.Bad) + "\n\nGood:\n\n" + exampleBlock(pair.Good) + "\n")
	}
	return text.String(), nil
}

// exampleBlock is an example file as fenced code, in the language its name ends
// in. A docs host ends a line at a lone CR, so none is left in it.
func exampleBlock(file model.PairText) string {
	code := strings.ReplaceAll(strings.ReplaceAll(file.Text, "\r\n", "\n"), "\r", "\n")
	return codeBlock(file.File[strings.LastIndexByte(file.File, '.')+1:], code)
}

// reasonRows and pairRows are what an explanation is made from, for the digest
// of the page's source.
func (r ruleReason) reasonRows() []any {
	return []any{r.definition, r.decision, docsValues(r.pros), docsValues(r.cons)}
}

func pairRows(pairs []model.RulePair) []any {
	rows := make([]any, len(pairs))
	for i, p := range pairs {
		rows[i] = []any{p.Bad.File, p.Bad.Text, p.Good.File, p.Good.Text}
	}
	return rows
}
