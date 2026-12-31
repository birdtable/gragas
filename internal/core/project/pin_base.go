package project

// The lines a rulebook writes on the rules of its base: take, skip, level and
// change, in the forms a project's pin writes them, read by the same reader
// and applied by the same code (S3).

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// BaseLines are the lines of a rulebook.json on the rules of its base.
type BaseLines struct {
	Take    []model.Take
	Skips   []model.Skip
	Levels  []model.PinLevel
	Changes []model.PinChange
}

// ParseBaseLines reads the lines of data, the rulebook.json at file: take from
// its base member, and skip, level and change beside it. The file's other
// members are its own readers' to judge. What a line says of a project alone,
// a folder, a last day or a rulebook it follows, is refused.
func ParseBaseLines(names port.FileNames, file string, data []byte) (BaseLines, error) {
	r := pinReader{file: file, names: names, data: data}
	var out BaseLines
	top, err := r.object(data)
	if err != nil {
		return out, err
	}
	raw, _ := top.Get("base")
	base, hasBase := raw.(*ordered.Map)
	if !hasBase {
		for _, k := range []string{"skip", "level", "change"} {
			if _, ok := top.Get(k); ok {
				return out, r.refuse(top.KeyLine(k), "%s is a line on a base's rules, and the rulebook names no base", k)
			}
		}
		return out, nil
	}
	if out.Take, err = r.takes(base); err != nil {
		return out, err
	}
	if out.Skips, err = r.skips(top); err != nil {
		return out, err
	}
	if out.Levels, err = r.levels(top); err != nil {
		return out, err
	}
	if err = r.noOver(top); err != nil {
		return out, err
	}
	if out.Changes, err = r.changes(top, nil); err != nil {
		return out, err
	}
	return out, r.ofAProject(out)
}

// forTheRulebook refuses what of a line only a project's line can say.
func (r pinReader) forTheRulebook(line int, what string) error {
	return r.refuse(line, "a rulebook's line on its base holds for the whole rulebook and for good: take %s out", what)
}

// noOver refuses a line of change with over, which answers what a project's
// rulebooks say, before the reader asks it for a list of them.
func (r pinReader) noOver(top *ordered.Map) error {
	raw, _ := top.Get(changeMember)
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	for _, v := range list {
		if m, ok := v.(*ordered.Map); ok {
			if _, has := m.Get(overMember); has {
				return r.forTheRulebook(m.KeyLine(overMember), overMember)
			}
		}
	}
	return nil
}

// BaseNamed is the name of the rulebook.json data, at file, and the base it
// names, nil where it has no key base. Each key is taken as written, as the
// store takes it: a key in another letter case is another key. A base that is
// there is read whole or is an error that names the key.
func BaseNamed(names port.FileNames, file string, data []byte) (string, *model.Base, error) {
	r := pinReader{file: file, names: names, data: data}
	top, err := r.object(data)
	if err != nil {
		return "", nil, err
	}
	name := top.Str("name")
	raw, has := top.Get("base")
	if !has {
		return name, nil, nil
	}
	refuse := func(format string, args ...any) (string, *model.Base, error) {
		return "", nil, r.refuse(top.KeyLine("base"), format, args...)
	}
	if v, ok := top.Get("name"); ok {
		if _, text := v.(string); !text {
			return refuse("name is not text")
		}
	}
	m, ok := raw.(*ordered.Map)
	if !ok {
		return refuse("base is not an object")
	}
	base, fault := baseMembers(m)
	if fault != "" {
		return refuse("%s", fault)
	}
	return name, base, nil
}

// baseMembers is the base m holds, or what keeps it from being read whole. take
// is read as a line, by ParseBaseLines.
func baseMembers(m *ordered.Map) (*model.Base, string) {
	base := &model.Base{}
	texts := map[string]func(string){
		"name":        func(s string) { base.Name = s },
		"version":     func(s string) { base.Version = s },
		"source":      func(s string) { base.Source = s },
		"fingerprint": func(s string) { base.Fingerprint = model.Digest(s) },
	}
	for _, key := range m.Keys() {
		v, _ := m.Get(key)
		switch set := texts[key]; {
		case set != nil:
			s, text := v.(string)
			if !text {
				return nil, "base." + key + " is not text"
			}
			set(s)
		case key == "publishers":
			var listed bool
			if base.Publishers, listed = textList(v); !listed {
				return nil, "base.publishers is not a list of text"
			}
		case key != "take":
			return nil, fmt.Sprintf("base holds name, version, source, fingerprint, publishers and take, and no %q", key)
		}
	}
	return base, ""
}

// textList is v as a list of text, and whether it is one.
func textList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	var out []string
	for _, one := range list {
		s, text := one.(string)
		if !text {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// ofAProject refuses the first line that says what only a project's line can.
func (r pinReader) ofAProject(l BaseLines) error {
	refuse := r.forTheRulebook
	for _, k := range l.Take {
		if len(k.In) > 0 {
			return refuse(k.Line, "in")
		}
	}
	for _, k := range l.Skips {
		switch {
		case len(k.In) > 0:
			return refuse(k.Line, "in")
		case k.Until != "":
			return refuse(k.Line, "until")
		case k.Tag != "":
			return r.refuse(k.Line, "a skip of a tag answers for a project's manifest: a rulebook leaves out a rule or a subject")
		}
	}
	for _, k := range l.Levels {
		switch {
		case len(k.In) > 0:
			return refuse(k.Line, "in")
		case k.Until != "":
			return refuse(k.Line, "until")
		case k.For == model.LevelForNew || strings.HasPrefix(k.For, model.LevelForBook):
			return r.refuse(k.Line, "a rulebook's level is for all, subject:<name> or rule:<id>")
		}
	}
	for _, k := range l.Changes {
		if len(k.In) > 0 {
			return refuse(k.Line, "in")
		}
	}
	return nil
}

// BaseDifference is one difference a rulebook's lines make to a rule of its
// base.
type BaseDifference struct {
	Rule model.RuleID
	// Kind is left_out, not_taken, level or value.
	Kind string
	// Tool and Key are the setting of a value.
	Tool, Key string
	// Was and Is are the base's level or value and the rulebook's.
	Was, Is any
	Reason  string
}

// The kinds of a BaseDifference.
const (
	DiffLeftOut  = "left_out"
	DiffNotTaken = "not_taken"
	DiffLevel    = "level"
	DiffValue    = "value"
)

// OverBase is rules, those of a rulebook's base, as l, the lines of the
// rulebook.json at file, leave them, and each difference they make. A line
// that names no rule of the base, a change of a rule the lines leave out, and
// a quieter level with no reason are refused.
func OverBase(file string, l BaseLines, rules []model.Rule) ([]model.Rule, []BaseDifference, error) {
	if err := namesBase(file, l, rules); err != nil {
		return nil, nil, err
	}
	kept, diffs := takenOfBase(l, rules)
	for _, k := range l.Changes {
		gone := slices.IndexFunc(diffs, func(d BaseDifference) bool {
			r, ok := ruleNamed(rules, k.Rule)
			return ok && r.ID == d.Rule
		})
		if gone >= 0 {
			return nil, nil, &PinError{finding(file, k.Line, "the rulebook leaves %s out, so it has no value to change: take one of the lines out", model.Shown(k.Rule))}
		}
	}
	changes, err := Changes(file, l.Changes, kept, nil, nil, "")
	if err != nil {
		return nil, nil, err
	}
	of := ChangedRules(changes, kept)
	for i, r := range kept {
		diffs = append(diffs, changeBindings(&kept[i], of[r.ID])...)
		k, ok := LevelAt(l.Levels, r, "", "")
		if !ok || k.Is == r.Level {
			continue
		}
		if k.Reason == "" && k.Is != model.LoudError && k.Is.Rank() < r.Level.Rank() {
			return nil, nil, &PinError{finding(file, k.Line, "%s is quieter at %s than in the base, so the line of level holds reason", model.Shown(string(r.ID)), string(k.Is))}
		}
		diffs = append(diffs, BaseDifference{Rule: r.ID, Kind: DiffLevel, Was: r.Level, Is: k.Is, Reason: k.Reason})
		kept[i].Level = k.Is
	}
	return kept, diffs, nil
}

// namesBase refuses the first line of take, skip, level or change that names no
// rule of rules, the base's. A line of change that names a rule by another form
// of its id is left to Changes, which says the form.
func namesBase(file string, l BaseLines, rules []model.Rule) error {
	refuse := func(line int, of, name string) error {
		return &PinError{finding(file, line, "a line of %s names %s, and the base holds no such rule: take the line out", of, model.Shown(name))}
	}
	named := func(rule, subject string) bool {
		return slices.ContainsFunc(rules, func(r model.Rule) bool { return LineNames(r, rule, subject) })
	}
	for _, k := range l.Take {
		if !named(k.Rule, k.Subject) {
			return refuse(k.Line, "take", cmp.Or(k.Rule, k.Subject))
		}
	}
	for _, k := range l.Skips {
		if !named(k.Rule, k.Subject) {
			return refuse(k.Line, "skip", cmp.Or(k.Rule, k.Subject))
		}
	}
	for _, k := range l.Levels {
		if k.For != model.LevelForAll && !slices.ContainsFunc(rules, func(r model.Rule) bool { _, ok := levelNames(k, r); return ok }) {
			return refuse(k.Line, "level", k.For)
		}
	}
	for _, k := range l.Changes {
		if _, ok := ruleNamed(rules, k.Rule); !ok && OtherForm(rules, k.Rule) == "" {
			return refuse(k.Line, "change", k.Rule)
		}
	}
	return nil
}

// takenOfBase is the rules of the base that l's lines of take and skip keep,
// and a difference for each other one.
func takenOfBase(l BaseLines, rules []model.Rule) ([]model.Rule, []BaseDifference) {
	scope := Scope{Take: l.Take, Skips: l.Skips}
	var kept []model.Rule
	var diffs []BaseDifference
	for _, r := range rules {
		switch v, why := scope.linesOf(r).at(""); v {
		case LeftOut:
			diffs = append(diffs, BaseDifference{Rule: r.ID, Kind: DiffLeftOut, Reason: why})
		case NotTaken:
			diffs = append(diffs, BaseDifference{Rule: r.ID, Kind: DiffNotTaken})
		default:
			kept = append(kept, r)
		}
	}
	return kept, diffs
}

// changeBindings gives the entries of r the values of changes, in a list of
// its own, and is a difference for each setting.
func changeBindings(r *model.Rule, changes []Changed) []BaseDifference {
	if len(changes) == 0 {
		return nil
	}
	r.Bindings = slices.Clone(r.Bindings)
	var out []BaseDifference
	for _, c := range changes {
		d := BaseDifference{Rule: r.ID, Kind: DiffValue, Tool: c.Tool, Key: c.Key, Is: c.Line.Value, Reason: c.Line.Reason}
		for i, b := range r.Bindings {
			if b.Tool != c.Tool || b.Key != c.Key || b.Severity == model.SeverityOff || b.Rung == model.MaxRung {
				continue
			}
			switch options, isObject := c.Line.Value.(map[string]any); {
			case b.Value != nil:
				d.Was, r.Bindings[i].Value = b.Value, c.Line.Value
			case isObject && len(b.Options) > 0:
				d.Was, r.Bindings[i].Options = b.Options, options
			}
		}
		out = append(out, d)
	}
	return out
}
