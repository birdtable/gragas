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
func (r pinReader) changes(top *ordered.Map, listed []string) ([]model.PinChange, error) {
	raw, ok := top.Get(changeMember)
	if !ok {
		return nil, nil
	}
	at := top.KeyLine(changeMember)
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(at, "change must be a list, at least one object that holds rule, reason and what it changes: take it out to leave each rule as the release has it")
	}
	out := make([]model.PinChange, len(list))
	for i, v := range list {
		m, ok := v.(*ordered.Map)
		if !ok {
			return nil, r.refuse(at, "change %d must be an object that holds rule, reason and what it changes, and it is %s", i+1, kindOf(plainPin(v)))
		}
		k, err := r.change(m, listed)
		if err != nil {
			return nil, err
		}
		out[i] = k
	}
	return out, nil
}

// change is one line of change.
func (r pinReader) change(m *ordered.Map, listed []string) (model.PinChange, error) {
	entry := pinReader{file: r.file, names: r.names, doc: map[string]any{}, lines: map[string]int{}}
	if _, has := m.Get("until"); has {
		return model.PinChange{}, r.refuse(m.KeyLine("until"), "a line of change has no until, as it holds for good: a rule left out until a day is a line of skip")
	}
	optional := []string{"value", "by", "files", "try", "sentence", "reason_text", "examples", "tool", "key", "was", "was_words", "in", overMember, "owner", "approved_by", "review_by"}
	if err := entry.members(m, "a line of change", []string{"rule", "reason"}, optional); err != nil {
		return model.PinChange{}, err
	}
	k := model.PinChange{Line: m.Line}
	words := []lineWord{{"rule", &k.Rule}, {"reason", &k.Reason}, {"sentence", &k.Sentence}, {"reason_text", &k.ReasonText}, {"tool", &k.Tool}, {"key", &k.Key}, {"owner", &k.Owner}, {"approved_by", &k.ApprovedBy}, {"review_by", &k.ReviewBy}}
	if err := r.lineWords(entry, "change", words); err != nil {
		return model.PinChange{}, err
	}
	if err := r.claim(m, entry, &k); err != nil {
		return model.PinChange{}, err
	}
	var err error
	if k.Examples, err = r.examples(entry, m); err != nil {
		return model.PinChange{}, err
	}
	if k.WasWords, err = r.wasWords(entry, m); err != nil {
		return model.PinChange{}, err
	}
	worded := k.Sentence != "" || k.ReasonText != "" || k.Examples != nil
	raw, valued := m.Get("value")
	k.Value = changeValue(raw)
	_, was := m.Get("was")
	if err := r.changeGives(m, entry, k, lineGives{valued: valued, was: was, worded: worded}); err != nil {
		return model.PinChange{}, err
	}
	if raw, has := m.Get("was"); has {
		if k.Was = changeValue(raw); k.Was == nil {
			return model.PinChange{}, r.refuse(entry.lines["was"], "a change's was is null, which is no value: take it out, and gragas writes it")
		}
	}
	if v, has := entry.doc["in"]; has {
		if worded {
			return model.PinChange{}, r.refuse(entry.lines["in"], "a rule has one wording in the whole project: give sentence, reason_text and examples on a line with no in")
		}
		if k.In, err = entry.on("in").folders("change", v); err != nil {
			return model.PinChange{}, err
		}
	}
	over, err := r.over(m, listed)
	if err != nil {
		return model.PinChange{}, err
	}
	if k.Over = over; over != nil && k.In != nil {
		return model.PinChange{}, r.refuse(entry.lines["in"], "a line of change with over has no in: it answers what rulebooks say of the whole project")
	}
	return k, nil
}

// lineGives says which members of a line of change are written.
type lineGives struct{ valued, was, worded bool }

// changeGives refuses a line of change whose members do not go together.
func (r pinReader) changeGives(m *ordered.Map, entry pinReader, k model.PinChange, g lineGives) error {
	switch {
	case g.valued && k.By != nil:
		return r.refuse(entry.lines["by"], "a line of change holds value or by, not both: value gives the rule another value, by claims it for another tool")
	case k.By != nil && (k.Tool != "" || k.Key != ""):
		return r.refuse(entry.lines["by"], "a line with by names no tool or key of its own: by names the tool and its rule")
	case !g.valued && k.By == nil && !g.worded:
		return r.refuse(max(m.Line, 1), "a line of change holds no value member, nor by, nor words: it holds at least one of value, sentence, reason_text, examples and by")
	case g.valued && k.Value == nil:
		return r.refuse(entry.lines["value"], "a change's value is null, which is no value: write one, or leave the rule out with a line of skip")
	case (k.Tool == "") != (k.Key == ""):
		return r.refuse(max(m.Line, 1), "a line of change names a setting by tool and key, both or neither")
	case !g.valued && (k.Tool != "" || g.was):
		return r.refuse(max(m.Line, 1), "tool, key and was belong to a value, and the line gives none")
	case k.ReviewBy != "" && !isDate(k.ReviewBy):
		return r.refuse(entry.lines["review_by"], "a change's review_by must be a day, as YYYY-MM-DD")
	}
	return nil
}

// examples are the two files of a line's examples, nil where it has none.
func (r pinReader) examples(line pinReader, m *ordered.Map) (*model.PinExamples, error) {
	raw, ok := m.Get("examples")
	if !ok {
		return nil, nil
	}
	at := line.lines["examples"]
	const form = "a change's examples hold good and bad, each the path of a file of the project"
	given, ok := raw.(*ordered.Map)
	if !ok || given.Len() != 2 {
		return nil, r.refuse(at, form)
	}
	var out model.PinExamples
	for _, f := range []lineWord{{"good", &out.Good}, {"bad", &out.Bad}} {
		v, _ := given.Get(f.key)
		file, ok := v.(string)
		if !ok {
			return nil, r.refuse(at, form)
		}
		if !skipIn(file) {
			return nil, r.refuse(at, "a change's %s example is not a path of the project: it is relative and slash-separated, with no . or .. step, no pattern and no control character", f.key)
		}
		*f.into = file
	}
	if model.ExampleLanguage(out.Good) != model.ExampleLanguage(out.Bad) {
		return nil, r.refuse(at, "a change's good and bad examples are of one language: give both files one extension")
	}
	return &out, nil
}

// wasWords is a line's was_words, nil where it has none.
func (r pinReader) wasWords(line pinReader, m *ordered.Map) (*model.PinWords, error) {
	raw, ok := m.Get("was_words")
	if !ok {
		return nil, nil
	}
	at := line.lines["was_words"]
	const form = "a change's was_words holds what gragas writes, sentence, reason_text and examples, each a string: take it out, and gragas writes it"
	given, ok := raw.(*ordered.Map)
	if !ok || given.Len() == 0 {
		return nil, r.refuse(at, form)
	}
	var out model.PinWords
	into := map[string]*string{"sentence": &out.Sentence, "reason_text": &out.ReasonText, "examples": &out.Examples}
	for _, k := range given.Keys() {
		text, ok := given.Val(k).(string)
		if !ok || into[k] == nil || text == "" || hasControl(text) {
			return nil, r.refuse(at, form)
		}
		*into[k] = text
	}
	return &out, nil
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
		} else if k.Value != nil {
			m.Set("value", orderedValue(k.Value), 0)
		}
		if k.Was != nil {
			m.Set("was", orderedValue(k.Was), 0)
		}
		setWords(m, k)
		if len(k.In) > 0 {
			m.Set("in", texts(k.In), 0)
		}
		if len(k.Over) > 0 {
			m.Set(overMember, overTree(k.Over), 0)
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

// setWords puts on m the words k gives a rule, and those they replaced.
func setWords(m *ordered.Map, k model.PinChange) {
	put := func(into *ordered.Map, key, text string) {
		if text != "" {
			into.Set(key, text, 0)
		}
	}
	put(m, "sentence", k.Sentence)
	put(m, "reason_text", k.ReasonText)
	if k.Examples != nil {
		e := ordered.NewMap(0)
		put(e, "good", k.Examples.Good)
		put(e, "bad", k.Examples.Bad)
		m.Set("examples", e, 0)
	}
	if k.WasWords != nil {
		w := ordered.NewMap(0)
		put(w, "sentence", k.WasWords.Sentence)
		put(w, "reason_text", k.WasWords.ReasonText)
		put(w, "examples", k.WasWords.Examples)
		m.Set("was_words", w, 0)
	}
}
