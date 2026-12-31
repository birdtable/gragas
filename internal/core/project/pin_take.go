package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// takes is the take member of the rulebook's entry, read from the ordered tree
// so that each refusal names the line it means: a list of at least one object,
// each a rule or a subject, and it may hold in. Two lines that name
// the same rule or subject in the same place are refused: neither wins over the
// other. nil when the entry has none.
func (r pinReader) takes(entry *ordered.Map) ([]model.Take, error) {
	raw, ok := entry.Get("take")
	if !ok {
		return nil, nil
	}
	at := entry.KeyLine("take")
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(at, "take must be a list, at least one object that holds rule or subject: take it out to take every rule that fits")
	}
	var out []model.Take
	for i, v := range list {
		m, ok := v.(*ordered.Map)
		if !ok {
			return nil, r.refuse(at, "take %d must be an object that holds rule or subject, and it is %s", i+1, kindOf(plainPin(v)))
		}
		k, err := r.take(m)
		if err != nil {
			return nil, err
		}
		for _, was := range out {
			if was.Rule == k.Rule && was.Subject == k.Subject && sharePlace(was.In, k.In) {
				return nil, r.refuse(k.Line, "which of two lines of take holds? this one and line %d name the same %s in the same place: keep one", was.Line, namesWhat(k.Rule))
			}
		}
		out = append(out, k)
	}
	return out, nil
}

// namesWhat is the word for what a line names, given its rule.
func namesWhat(rule string) string {
	if rule != "" {
		return "rule"
	}
	return "subject"
}

// sharePlace says whether two lines with these in cover one place in the same
// way: both the whole project, or a folder both name.
func sharePlace(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	return slices.ContainsFunc(a, func(in string) bool { return slices.Contains(b, in) })
}

// lineWord is a member of a line of the pin that is a word, and where it is
// kept.
type lineWord struct {
	key  string
	into *string
}

// lineWords reads each of words that entry, a line of of, holds: one line of
// text, not empty.
func (r pinReader) lineWords(entry pinReader, of string, words []lineWord) error {
	for _, f := range words {
		v, has := entry.doc[f.key]
		if !has {
			continue
		}
		text, ok := v.(string)
		switch line := entry.lines[f.key]; {
		case !ok:
			return r.refuse(line, "a %s's %s must be a string, and it is %s", of, f.key, kindOf(v))
		case strings.TrimSpace(text) == "":
			return r.refuse(line, "a %s's %s is empty: write it, or take it out", of, f.key)
		case hasControl(text):
			return r.refuse(line, "a %s's %s is one line, with no line break or control character", of, f.key)
		}
		*f.into = text
	}
	return nil
}

// take is one line of take.
func (r pinReader) take(m *ordered.Map) (model.Take, error) {
	entry := pinReader{file: r.file, names: r.names, doc: map[string]any{}, lines: map[string]int{}}
	_, ofRule := m.Get("rule")
	_, ofSubject := m.Get("subject")
	if ofRule == ofSubject {
		return model.Take{}, r.refuse(max(m.Line, 1), "a line of take holds rule or subject, one of the two")
	}
	must := []string{"rule"}
	if ofSubject {
		must = []string{"subject"}
	}
	if err := entry.members(m, "a line of take", must, []string{"in"}); err != nil {
		return model.Take{}, err
	}
	k := model.Take{Line: m.Line}
	if err := r.lineWords(entry, "take", []lineWord{{"rule", &k.Rule}, {"subject", &k.Subject}}); err != nil {
		return model.Take{}, err
	}
	// a package lists no rulebooks: it names a rule as the project writes it
	if i := strings.LastIndexByte(k.Rule, ':'); i >= 0 && !r.ofPackage {
		return model.Take{}, r.refuse(max(m.Line, 1), "a line of take names a rule of its own rulebook: write %s", k.Rule[i+1:])
	}
	if v, has := entry.doc["in"]; has {
		in, err := entry.on("in").folders("take", v)
		if err != nil {
			return model.Take{}, err
		}
		k.In = in
	}
	return k, nil
}
