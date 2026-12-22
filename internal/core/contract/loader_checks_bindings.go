package contract

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bindingChecks are the rules of a rule's id and of the bindings it writes. A
// reason at a severity other than off needs no check here: the column's own
// refuses it.
func bindingChecks() []port.TableCheck {
	return []port.TableCheck{
		{
			Name:    "a rule's id does not start with " + model.EnginePart,
			Comment: "It is the first word of the engine's own check ids, such as " + model.ValidateCheck + ", so a rule with it could not be told from the engine's check.",
			Query:   `SELECT rule_id FROM rules WHERE split_part(rule_id, '.', 1) = '` + model.EnginePart + `' ORDER BY rule_id;`,
		},
		{
			Name:    "a binding that is off gives a reason",
			Comment: "A check switched off with nothing said is one nobody can judge or turn on again; a reason of blanks says nothing.",
			Query: `SELECT rule_id, n FROM bindings WHERE severity = 'off' ` +
				`AND (reason IS NULL OR regexp_full_match(reason, '[\s\p{Z}\x0b\x85]*')) ORDER BY rule_id, n;`,
		},
		{
			Name:    "a binding's reason is one line of text",
			Comment: "A reason is printed in one line, so it holds no control character.",
			Query:   `SELECT rule_id, n FROM bindings WHERE regexp_matches(reason, '[\x00-\x1f\x7f]') ORDER BY rule_id, n;`,
		},
	}
}
