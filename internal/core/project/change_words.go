package project

import "github.com/birdtable/gragas/internal/model"

// Worded is the line of pin's changes that gives each rule of rules the project's own
// words, by rule, or the *PinError of the first that can't stand: two lines
// that word one rule, a rule the pin leaves out, or a sentence fault finds a
// fault in. A line of a rule the release lacks or has retired counts for
// nothing. file is the pin's path, and day is what a skip with an until is
// judged on.
func Worded(file string, pin model.Pin, rules []model.Rule, day string, fault func(string) string) (map[model.RuleID]model.PinChange, error) {
	out := map[model.RuleID]model.PinChange{}
	take := TakeOf(pin, rules)
	left := LineSkips(take, pin.Skips, rules)
	for _, k := range pin.Changes {
		if k.Sentence == "" && k.ReasonText == "" && k.Examples == nil {
			continue
		}
		refuse := func(format string, args ...any) (map[model.RuleID]model.PinChange, error) {
			return nil, &PinError{finding(file, k.Line, format, args...)}
		}
		r, ok := ruleNamed(rules, k.Rule)
		if !ok || r.Status == model.Retired {
			continue
		}
		name := model.Shown(k.Rule)
		if first, has := out[r.ID]; has {
			return refuse("this line and line %d give %s other words: keep one", first.Line, name)
		}
		if _, gone := leftOutOf(r, nil, take, left, day); gone {
			return refuse("%s is left out of the project by the pin, so no words of it are shown: take the line out, or the one that leaves it out", name)
		}
		if k.Sentence != "" {
			if why := fault(k.Sentence); why != "" {
				return refuse("the sentence of %s is no rule's statement: %s", name, why)
			}
		}
		out[r.ID] = k
	}
	return out, nil
}
