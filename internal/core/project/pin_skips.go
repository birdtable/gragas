package project

import (
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// skipKeys are the members a line of skip may hold beside what it names.
func skipKeys() []string {
	return []string{"in", "reason", "until", "owner", "approved_by", "review_by"}
}

// skips is the pin's skip member, read from the ordered tree so that each
// refusal names the line of the skip it means: a list of objects, each a rule
// or a tag and what skipKeys name. One with until is a waiver, so it holds reason and
// owner. nil when the pin has none.
func (r pinReader) skips(top *ordered.Map) ([]model.Skip, error) {
	raw, ok := top.Get("skip")
	if !ok {
		return nil, nil
	}
	at := top.KeyLine("skip")
	list, ok := raw.([]any)
	if !ok {
		return nil, r.refuse(at, "skip must be a list, each entry an object that holds rule or tag, and it is %s", kindOf(plainPin(raw)))
	}
	var out []model.Skip
	for i, v := range list {
		m, ok := v.(*ordered.Map)
		if !ok {
			return nil, r.refuse(ordered.ElementLine(r.data, "skip", i), "skip %d must be an object that holds rule or tag, and it is %s", i+1, kindOf(plainPin(v)))
		}
		s, err := r.skip(m)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// skipForm is what the line m is, by the member that says what it leaves out,
// and the members it must and may hold.
func (r pinReader) skipForm(m *ordered.Map) (what string, must, may []string, err error) {
	what, must, may = "a skip", []string{"rule"}, skipKeys()
	_, ofRule := m.Get("rule")
	_, ofSubject := m.Get("subject")
	_, ofLift := m.Get("lift")
	switch _, ofTag := m.Get("tag"); {
	case r.ofPackage && ofTag:
		return "", nil, nil, r.refuse(m.KeyLine("tag"), "a package's skip names a rule or a subject: a tag's line is the project's")
	case r.ofPackage && ofLift:
		what, must, may = "a lift", []string{"rule", "lift", "reason"}, []string{"in"}
	case ofTag && ofRule:
		return "", nil, nil, r.refuse(m.KeyLine("tag"), "a skip holds rule or tag, not both: write a line for each")
	case ofSubject && (ofRule || ofTag):
		return "", nil, nil, r.refuse(m.KeyLine("subject"), "a skip holds one of rule, subject and tag: write a line for each")
	case ofSubject:
		must = []string{"subject"}
	case ofTag:
		// a tag taken out is always answered for
		what, must = "a skip of a tag", []string{"tag", "reason"}
		may = slices.DeleteFunc(may, func(k string) bool { return k == "reason" })
	case !ofRule:
		return "", nil, nil, r.refuse(max(m.Line, 1), "has no rule member and no tag member: a skip holds rule, the rule it leaves out, or tag, a tag that was taken out")
	}
	return what, must, may, nil
}

// lift is whether the line r holds lifts a skip: a lift that is not true says
// nothing, and is refused.
func (r pinReader) lift() (bool, error) {
	v, has := r.doc["lift"]
	if has && v != true {
		return false, r.refuse(r.lines["lift"], "a lift's lift is true: take the line out to lift nothing")
	}
	return has, nil
}

// skip is one line of skip.
func (r pinReader) skip(m *ordered.Map) (model.Skip, error) {
	entry := pinReader{file: r.file, names: r.names, doc: map[string]any{}, lines: map[string]int{}}
	what, must, may, err := r.skipForm(m)
	if err != nil {
		return model.Skip{}, err
	}
	if err := entry.members(m, what, must, may); err != nil {
		return model.Skip{}, err
	}
	s := model.Skip{Line: m.Line}
	if s.Lift, err = entry.lift(); err != nil {
		return model.Skip{}, err
	}
	for _, f := range []struct {
		key  string
		into *string
		date bool
	}{
		{key: "rule", into: &s.Rule},
		{key: "tag", into: &s.Tag},
		{key: "subject", into: &s.Subject},
		{key: "reason", into: &s.Reason},
		{key: "until", into: &s.Until, date: true},
		{key: "owner", into: &s.Owner},
		{key: "approved_by", into: &s.ApprovedBy},
		{key: "review_by", into: &s.ReviewBy, date: true},
	} {
		v, has := entry.doc[f.key]
		if !has {
			continue
		}
		text, ok := v.(string)
		switch line := entry.lines[f.key]; {
		case !ok:
			return model.Skip{}, r.refuse(line, "a skip's %s must be a string, and it is %s", f.key, kindOf(v))
		case strings.TrimSpace(text) == "":
			return model.Skip{}, r.refuse(line, "a skip's %s is empty: write it, or take it out", f.key)
		case hasControl(text):
			return model.Skip{}, r.refuse(line, "a skip's %s is one line, with no line break or control character", f.key)
		case f.date && !isDate(text):
			return model.Skip{}, r.refuse(line, "a skip's %s must be a day, as YYYY-MM-DD", f.key)
		}
		*f.into = text
	}
	if s.Tag != "" && !isTag(s.Tag) {
		return model.Skip{}, r.refuse(entry.lines["tag"], "a skip's tag is not dimension:name, as %s:go", model.PartDimension)
	}
	if s.Until != "" && (s.Reason == "" || s.Owner == "") {
		return model.Skip{}, r.refuse(entry.lines["until"], "a skip with until is a waiver: it holds reason and owner too")
	}
	if v, has := entry.doc["in"]; has {
		in, err := entry.on("in").folders("skip", v)
		if err != nil {
			return model.Skip{}, err
		}
		s.In = in
	}
	if s.Until == "" && s.Reason == "" {
		return model.Skip{}, r.refuse(max(m.Line, 1), "a skip with no until holds reason: say why it is left out")
	}
	return s, nil
}

// skipIn says whether folder can stand in a skip's in: the reader and waive ask
// the same, so that waive writes nothing the reader refuses.
func skipIn(folder string) bool {
	return folder != "." && fs.ValidPath(folder) && !strings.ContainsAny(folder, `:*?\`) && strings.TrimSpace(folder) == folder && !hasControl(folder)
}

// folders is the in of a line of skip or take: folders of the project, at least
// one, none twice.
func (r pinReader) folders(of string, v any) ([]string, error) {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(r.at, "a %s's in must be a list of folders, at least one: take it out for the whole project", of)
	}
	out := make([]string, 0, len(list))
	for i, el := range list {
		folder, ok := el.(string)
		if !ok || !skipIn(folder) {
			return nil, r.refuse(r.at, "entry %d of a %s's in is not a folder or file of the project: in holds folders or files, no patterns, relative and slash-separated, with no . or .. step, no space at either end and no control character", i+1, of)
		}
		if slices.Contains(out, folder) {
			return nil, r.refuse(r.at, "a %s's in names folder %d twice", of, i+1)
		}
		out = append(out, folder)
	}
	return out, nil
}
