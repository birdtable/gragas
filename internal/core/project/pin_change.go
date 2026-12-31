package project

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// changeMember is the pin's member that gives rules other values.
const changeMember = "change"

// changes is the pin's change member, read from the ordered tree so that each
// refusal names the line it means: a list of at least one object. What a line
// says of a release is Changes' to judge. nil when the pin has none.
func (r pinReader) changes(top *ordered.Map) ([]model.PinChange, error) {
	raw, ok := top.Get(changeMember)
	if !ok {
		return nil, nil
	}
	at := top.KeyLine(changeMember)
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(at, "change must be a list, at least one object that holds rule, value and reason: take it out to leave each value as the release has it")
	}
	out := make([]model.PinChange, len(list))
	for i, v := range list {
		m, ok := v.(*ordered.Map)
		if !ok {
			return nil, r.refuse(at, "change %d must be an object that holds rule, value and reason, and it is %s", i+1, kindOf(plainPin(v)))
		}
		k, err := r.change(m)
		if err != nil {
			return nil, err
		}
		out[i] = k
	}
	return out, nil
}

// change is one line of change.
func (r pinReader) change(m *ordered.Map) (model.PinChange, error) {
	entry := pinReader{file: r.file, names: r.names, doc: map[string]any{}, lines: map[string]int{}}
	if _, has := m.Get("until"); has {
		return model.PinChange{}, r.refuse(m.KeyLine("until"), "a line of change has no until, as it holds for good: a rule left out until a day is a line of skip")
	}
	if err := entry.members(m, "a line of change", []string{"rule", "reason"}, []string{"value", "by", "files", "try", "tool", "key", "in", "owner", "approved_by", "review_by"}); err != nil {
		return model.PinChange{}, err
	}
	k := model.PinChange{Line: m.Line}
	words := []lineWord{{"rule", &k.Rule}, {"reason", &k.Reason}, {"tool", &k.Tool}, {"key", &k.Key}, {"owner", &k.Owner}, {"approved_by", &k.ApprovedBy}, {"review_by", &k.ReviewBy}}
	if err := r.lineWords(entry, "change", words); err != nil {
		return model.PinChange{}, err
	}
	if err := r.claim(m, entry, &k); err != nil {
		return model.PinChange{}, err
	}
	raw, valued := m.Get("value")
	k.Value = changeValue(raw)
	switch {
	case valued && k.By != nil:
		return model.PinChange{}, r.refuse(entry.lines["by"], "a line of change holds value or by, not both: value gives the rule another value, by claims it for another tool")
	case k.By != nil && (k.Tool != "" || k.Key != ""):
		return model.PinChange{}, r.refuse(entry.lines["by"], "a line with by names no tool or key of its own: by names the tool and its rule")
	case !valued && k.By == nil:
		return model.PinChange{}, r.refuse(max(m.Line, 1), "a line of change holds no value member, nor by: value gives the rule another value, by claims it for another tool")
	case valued && k.Value == nil:
		return model.PinChange{}, r.refuse(entry.lines["value"], "a change's value is null, which is no value: write one, or leave the rule out with a line of skip")
	case (k.Tool == "") != (k.Key == ""):
		return model.PinChange{}, r.refuse(max(m.Line, 1), "a line of change names a setting by tool and key, both or neither")
	case k.ReviewBy != "" && !isDate(k.ReviewBy):
		return model.PinChange{}, r.refuse(entry.lines["review_by"], "a change's review_by must be a day, as YYYY-MM-DD")
	}
	if v, has := entry.doc["in"]; has {
		in, err := entry.on("in").folders("change", v)
		if err != nil {
			return model.PinChange{}, err
		}
		k.In = in
	}
	return k, nil
}

// changeValue is v of the ordered tree as the model holds it: an object is a
// map, and a whole number stays one.
func changeValue(v any) any {
	switch x := v.(type) {
	case *ordered.Map:
		out := make(map[string]any, x.Len())
		for _, k := range x.Keys() {
			out[k] = changeValue(x.Val(k))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, el := range x {
			out[i] = changeValue(el)
		}
		return out
	}
	return v
}

// changeTree is the change member as the pin holds it, a member left empty left
// out.
func changeTree(changes []model.PinChange) []any {
	out := make([]any, len(changes))
	for i, k := range changes {
		m := ordered.NewMap(0)
		m.Set("rule", k.Rule, 0)
		for _, f := range []struct{ key, text string }{{"tool", k.Tool}, {"key", k.Key}} {
			if f.text != "" {
				m.Set(f.key, f.text, 0)
			}
		}
		if k.By != nil {
			claimTree(m, k)
		} else {
			m.Set("value", orderedValue(k.Value), 0)
		}
		if len(k.In) > 0 {
			m.Set("in", texts(k.In), 0)
		}
		for _, f := range []struct{ key, text string }{{"reason", k.Reason}, {"owner", k.Owner}, {"approved_by", k.ApprovedBy}, {"review_by", k.ReviewBy}} {
			if f.text != "" {
				m.Set(f.key, f.text, 0)
			}
		}
		out[i] = m
	}
	return out
}
