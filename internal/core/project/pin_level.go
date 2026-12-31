package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// levelMember is the pin's member that says how loud rules are.
const levelMember = "level"

// levels is the pin's level member, read from the ordered tree so that each
// refusal names the line it means: a list of at least one object. Two lines for
// the same in the same place are refused: neither wins over the other. nil when
// the pin has none.
func (r pinReader) levels(top *ordered.Map) ([]model.PinLevel, error) {
	raw, ok := top.Get(levelMember)
	if !ok {
		return nil, nil
	}
	at := top.KeyLine(levelMember)
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(at, "level must be a list, at least one object that holds for and is: take it out to leave each rule as the release has it")
	}
	var out []model.PinLevel
	for i, v := range list {
		m, ok := v.(*ordered.Map)
		if !ok {
			return nil, r.refuse(at, "level %d must be an object that holds for and is, and it is %s", i+1, kindOf(plainPin(v)))
		}
		k, err := r.level(m)
		if err != nil {
			return nil, err
		}
		for _, was := range out {
			if was.For == k.For && sharePlace(was.In, k.In) {
				return nil, r.refuse(k.Line, "which of two lines of level holds? this one and line %d are for the same in the same place: keep one", was.Line)
			}
		}
		out = append(out, k)
	}
	return out, nil
}

// level is one line of level.
func (r pinReader) level(m *ordered.Map) (model.PinLevel, error) {
	entry := pinReader{file: r.file, names: r.names, doc: map[string]any{}, lines: map[string]int{}}
	if err := entry.members(m, "a line of level", []string{"for", "is"}, []string{"in", "reason", "until", "owner", "approved_by", "review_by"}); err != nil {
		return model.PinLevel{}, err
	}
	k := model.PinLevel{Line: m.Line}
	var is string
	if err := r.lineWords(entry, "level", []lineWord{{"for", &k.For}, {"is", &is}, {"reason", &k.Reason}, {"until", &k.Until}, {"owner", &k.Owner}, {"approved_by", &k.ApprovedBy}, {"review_by", &k.ReviewBy}}); err != nil {
		return model.PinLevel{}, err
	}
	k.Is = model.Loudness(is)
	switch {
	case !levelFor(k.For):
		return model.PinLevel{}, r.refuse(entry.lines["for"], "a level's for takes all, new, book:<name>, subject:<name> or rule:<id>")
	case !slices.Contains([]model.Loudness{model.LoudReport, model.LoudWarn, model.LoudError}, k.Is):
		return model.PinLevel{}, r.refuse(entry.lines["is"], "a level's is takes report, warn or error")
	case k.Until != "" && !isDate(k.Until):
		return model.PinLevel{}, r.refuse(entry.lines["until"], "a level's until must be a day, as YYYY-MM-DD")
	case k.ReviewBy != "" && !isDate(k.ReviewBy):
		return model.PinLevel{}, r.refuse(entry.lines["review_by"], "a level's review_by must be a day, as YYYY-MM-DD")
	}
	if v, has := entry.doc["in"]; has {
		in, err := entry.on("in").folders("level", v)
		if err != nil {
			return model.PinLevel{}, err
		}
		k.In = in
	}
	return k, nil
}

// levelBooks refuses the first line of levels, the file's, that is for a
// rulebook pin, the project's, does not follow.
func (r pinReader) levelBooks(levels []model.PinLevel, pin model.Pin) error {
	var follows []string
	for _, e := range pin.Entries() {
		follows = append(follows, e.Rulebook)
	}
	for _, k := range levels {
		if name, ok := strings.CutPrefix(k.For, model.LevelForBook); ok && !slices.Contains(follows, name) {
			return r.refuse(k.Line, "a level's for names the rulebook %s, which the project does not follow: it follows %s", model.Shown(name), strings.Join(follows, ", "))
		}
	}
	return nil
}

// levelFor says whether text is what a line of level may be for.
func levelFor(text string) bool {
	if text == model.LevelForAll || text == model.LevelForNew {
		return true
	}
	for _, p := range []string{model.LevelForBook, model.LevelForSubject, model.LevelForRule} {
		if name, ok := strings.CutPrefix(text, p); ok {
			return strings.TrimSpace(name) != ""
		}
	}
	return false
}

// levelTree is the level member as the pin holds it, a member left empty left
// out.
func levelTree(levels []model.PinLevel) []any {
	out := make([]any, len(levels))
	for i, k := range levels {
		m := ordered.NewMap(0)
		m.Set("for", k.For, 0)
		m.Set("is", string(k.Is), 0)
		if len(k.In) > 0 {
			m.Set("in", texts(k.In), 0)
		}
		if k.Until != "" {
			m.Set("until", k.Until, 0)
		}
		if k.Reason != "" {
			m.Set("reason", k.Reason, 0)
		}
		for _, f := range []lineWord{{"owner", &k.Owner}, {"approved_by", &k.ApprovedBy}, {"review_by", &k.ReviewBy}} {
			if *f.into != "" {
				m.Set(f.key, *f.into, 0)
			}
		}
		out[i] = m
	}
	return out
}
