package project

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pinedit"
)

// KeptValue is the change that keeps theirs, the JSON of the value a line of
// the project's own gives, for the setting of rule in tool that isOurs
// answers for. It is none unless one setting alone has that value, and theirs
// is another value of its kind, and neither switches the rule off: the word
// off, or a boolean, whose weaker one is the check switched off. of and key are
// that setting's tool and key, which the line names only where the rule has
// more than one.
func KeptValue(rules []model.Rule, rule model.RuleID, tool, theirs string, isOurs func(any) bool) (line model.PinChange, of, key string, ok bool) {
	r, ok := ruleNamed(rules, string(rule))
	if !ok {
		return line, "", "", false
	}
	settings := settingsOf(r)
	var found []setting
	for _, s := range settings {
		if s.tool == tool && !s.mixed && isOurs(s.value) {
			found = append(found, s)
		}
	}
	read, err := ordered.ParseJSON([]byte(theirs))
	if len(found) != 1 || err != nil {
		return line, "", "", false
	}
	value, was := changeValue(read), found[0].value
	if _, boolean := value.(bool); boolean || value == "off" || valueKind(value) != valueKind(was) || SameValue(value, was) {
		return line, "", "", false
	}
	line = model.PinChange{Rule: string(rule), Value: value, Was: was}
	of, key = found[0].tool, found[0].key
	if len(settings) > 1 {
		line.Tool, line.Key = of, key
	}
	return line, of, key, true
}

// AddChange is the pin was with c as the last line of change, spliced in: every
// other byte stays. A pin with no change member gets one. It is the one writer
// of a new line.
func AddChange(was []byte, c model.PinChange) ([]byte, error) {
	line := []byte(ChangeLine(c))
	doc, _, err := pinJSON(was)
	if err != nil {
		return nil, fmt.Errorf("read the pin: %w", err)
	}
	if m, ok := doc.(*ordered.Map); ok {
		if _, has := m.Get("change"); has {
			out, err := pinedit.Append(was, "/change", line, readsAsJSON)
			if err != nil {
				return nil, fmt.Errorf("add the change: %w", err)
			}
			return pinFits(out)
		}
	}
	out, err := pinedit.Set(was, "", "change", append(append([]byte("["), line...), ']'), readsAsJSON)
	if err != nil {
		return nil, fmt.Errorf("add the change: %w", err)
	}
	return pinFits(out)
}

// ChangeLine is c as its line of change reads.
func ChangeLine(c model.PinChange) string {
	return ordered.JSON(changeTree([]model.PinChange{c})[0], -1)
}
