package project

// What a line of the pin's change means under one release: the rule it names,
// and the one setting of that rule it gives another value.

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Changed is one line of change with the rule and the setting it names.
type Changed struct {
	Line model.PinChange
	// At is the line's place among the lines given, from 0.
	At   int
	Rule model.RuleID
	// Tool and Key are the setting, which rules may share.
	Tool, Key string
}

// setting is a tool's entry that a rule holds with a value to change.
type setting struct {
	tool, key string
	value     any
	// mixed says its targets give it values of different kinds
	mixed bool
}

// Changes is each line of changes with a value under rules, or the *PinError of
// the first that says nothing of this release: a setting that is not named or not
// there, a value of another kind than the entry's, a rule the pin leaves out in a
// place of the line, or two lines that give one setting a value in one folder.
// A line of a rule the release lacks or has retired counts for nothing, as a
// skip of one does. file is the pin's path, and day is what a skip with an
// until is judged on.
func Changes(file string, changes []model.PinChange, rules []model.Rule, take []model.Take, skips []model.Skip, day string) ([]Changed, error) {
	out := make([]Changed, 0, len(changes))
	left := LineSkips(take, skips, rules)
	// by setting, so a line is held only to the lines that give the same one
	given := map[[2]string]*givenTo{}
	for at, k := range changes {
		refuse := func(format string, args ...any) ([]Changed, error) {
			return nil, &PinError{finding(file, k.Line, format, args...)}
		}
		name := model.Shown(k.Rule)
		r, ok := ruleNamed(rules, k.Rule)
		if !ok {
			if other := OtherForm(rules, k.Rule); other != "" {
				return refuse("change of %s says nothing: this project writes that rule %s", name, other)
			}
		}
		if !ok || r.Status == model.Retired || k.Value == nil {
			continue // the line stays, and changes nothing: check says so (S71)
		}
		named, why := namedSetting(r, name, k)
		if why != "" {
			return refuse("%s", why)
		}
		if where, out := leftOutOf(r, k.In, take, left, day); out {
			return refuse("%s is left out of %s by the pin, so it has no value to change there: take the folder or the line out", name, where)
		}
		c := Changed{Line: k, At: at, Rule: r.ID, Tool: named.tool, Key: named.key}
		to := given[[2]string{c.Tool, c.Key}]
		if to == nil {
			to = &givenTo{at: map[string]int{}, above: map[string]int{}}
			given[[2]string{c.Tool, c.Key}] = to
		}
		if was := to.meets(k.In); was > 0 {
			return refuse("this line and line %d give %s %s a value in the same folder: keep one", was, model.Shown(c.Tool), model.Shown(c.Key))
		}
		to.take(k.In, k.Line)
		out = append(out, c)
	}
	return out, nil
}

// namedSetting is the setting of r, said as name, that the line k gives a
// value, or why it gives none.
func namedSetting(r model.Rule, name string, k model.PinChange) (setting, string) {
	refuse := func(format string, args ...any) (setting, string) { return setting{}, fmt.Sprintf(format, args...) }
	settings := settingsOf(r)
	at := settingsNamed(settings, k)
	switch {
	case len(settings) == 0:
		return refuse("%s has no value to change, as the release gives it neither a value nor options: leave it out with a line of skip, or take the line out", name)
	case len(at) == 0:
		return refuse("%s has no setting %s %s with a value: it has %s", name, model.Shown(k.Tool), model.Shown(k.Key), settingNames(settings))
	case len(at) > 1:
		return refuse("%s has several settings with a value, so the line names tool and key too: %s", name, settingNames(settings))
	}
	if at[0].mixed {
		return refuse("%s gives %s %s values of different kinds for its targets, so no one value fits: leave it out with a line of skip, or take the line out", name, model.Shown(at[0].tool), model.Shown(at[0].key))
	}
	if want, got := valueKind(at[0].value), valueKind(k.Value); want != got {
		return refuse("the value of %s for %s is %s, and the line gives %s", model.Shown(at[0].key), name, want, got)
	}
	return at[0], ""
}

// settingsNamed are those of settings that line names: all of them where it
// names none.
func settingsNamed(settings []setting, line model.PinChange) []setting {
	var out []setting
	for _, s := range settings {
		if line.Tool == "" || s.tool == line.Tool && s.key == line.Key {
			out = append(out, s)
		}
	}
	return out
}

// ChangedRules are the lines of changes on each rule of rules they count for:
// every rule that holds the setting a line names, which rules may share.
func ChangedRules(changes []Changed, rules []model.Rule) map[model.RuleID][]Changed {
	of := map[[2]string][]Changed{}
	for _, c := range changes {
		of[[2]string{c.Tool, c.Key}] = append(of[[2]string{c.Tool, c.Key}], c)
	}
	out := map[model.RuleID][]Changed{}
	for _, r := range rules {
		for _, s := range settingsOf(r) {
			out[r.ID] = append(out[r.ID], of[[2]string{s.tool, s.key}]...)
		}
		if len(out[r.ID]) == 0 {
			delete(out, r.ID)
		}
	}
	return out
}

// settingsOf are the entries of r that have a value, or else options, to
// change: each tool and key once, in order. A review question is no setting.
func settingsOf(r model.Rule) []setting {
	var out []setting
	for _, b := range r.Bindings {
		value := b.Value
		if value == nil && len(b.Options) > 0 {
			value = b.Options
		}
		if value == nil || b.Severity == model.SeverityOff || b.Rung == model.MaxRung {
			continue
		}
		out = append(out, setting{tool: b.Tool, key: b.Key, value: value})
	}
	order := func(a, b setting) int { return cmp.Or(cmp.Compare(a.tool, b.tool), cmp.Compare(a.key, b.key)) }
	slices.SortStableFunc(out, order)
	one := out[:0]
	for _, s := range out {
		if n := len(one); n > 0 && order(one[n-1], s) == 0 {
			one[n-1].mixed = one[n-1].mixed || valueKind(one[n-1].value) != valueKind(s.value)
			continue
		}
		one = append(one, s)
	}
	return one
}

func settingNames(settings []setting) string {
	names := make([]string, len(settings))
	for i, s := range settings {
		names[i] = model.Shown(s.tool) + " " + model.Shown(s.key)
	}
	return strings.Join(names, ", ")
}

// valueKind is the kind of JSON value v is, a whole number a number too.
func valueKind(v any) string {
	switch v.(type) {
	case int, int64:
		return "a number"
	}
	return kindOf(v)
}

// leftOutOf is the first place of a line of change, in folders or the whole
// project, where the pin leaves r out.
func leftOutOf(r model.Rule, folders []string, take []model.Take, skips []model.Skip, day string) (string, bool) {
	places := folders
	if len(places) == 0 {
		places = []string{""}
	}
	for _, p := range places {
		taken := len(take) == 0 || slices.ContainsFunc(take, func(k model.Take) bool {
			return LineNames(r, k.Rule, k.Subject) && (p == "" || inFolders(k.In, p))
		})
		skipped := slices.ContainsFunc(skips, func(s model.Skip) bool { return SkipMisses(s, r.ID, p, day) == "" })
		if !taken || skipped {
			return cmp.Or(model.Shown(p), "the project"), true
		}
	}
	return "", false
}

// inFolders says whether folder is one of folders or below one; none of them
// is the whole project.
func inFolders(folders []string, folder string) bool {
	_, ok := line{in: folders}.depth(folder)
	return ok
}

// givenTo are the folders the lines read so far give one setting a value in,
// held by folder so that a line is not compared with each of them in turn.
type givenTo struct {
	// any is a line of them, and whole the one that names the whole project,
	// each 0 for none
	any, whole int
	// at are the lines by the folders they name, and above by each folder over
	// one they name
	at, above map[string]int
}

// meets is a line that gives the setting a value in some folder of in, none
// naming the whole project, and 0 for none.
func (g *givenTo) meets(in []string) int {
	switch {
	case g.whole > 0:
		return g.whole
	case len(in) == 0:
		return g.any
	}
	for _, folder := range in {
		if line := g.above[folder]; line > 0 {
			return line
		}
		for over := folder; over != "."; over = path.Dir(over) {
			if line := g.at[over]; line > 0 {
				return line
			}
		}
	}
	return 0
}

// take puts in the folders of the line numbered line.
func (g *givenTo) take(in []string, line int) {
	g.any = line
	if len(in) == 0 {
		g.whole = line
	}
	for _, folder := range in {
		g.at[folder] = line
		for over := path.Dir(folder); over != "."; over = path.Dir(over) {
			g.above[over] = line
		}
	}
}

// ChangeMove is one line of change whose rule the release moved to holds under
// another id, retired, replaced or not at all.
type ChangeMove struct {
	// At is the line's place in the pin's change, from 0.
	At   int
	Line model.PinChange
	// To is the id the line is re-keyed to, "" for a line that stays.
	To model.RuleID
	// Why says what became of the rule.
	Why Said
}

// ChangeMoves are what the move from the rules of old to those of now does with
// the lines of change: what it does with a skip of the same rule (S71).
func ChangeMoves(changes []model.PinChange, old, now []model.Rule, version string) []ChangeMove {
	was, is := indexRules(old), indexRules(now)
	var out []ChangeMove
	for i, k := range changes {
		if to, why, moved := ruleMove(was, is, k.Rule, version); moved {
			out = append(out, ChangeMove{At: i, Line: k, To: to, Why: why})
		}
	}
	return out
}

// ReleaseValue is the value rules give the setting that line names, with its
// tool and key, and false where the line names no one setting of them or gives
// no value, as a claim and a line of words alone do.
func ReleaseValue(rules []model.Rule, line model.PinChange) (tool, key string, value any, ok bool) {
	r, held := ruleNamed(rules, line.Rule)
	if !held || r.Status == model.Retired || line.Value == nil {
		return "", "", nil, false
	}
	var at []setting
	for _, s := range settingsOf(r) {
		if line.Tool == "" || s.tool == line.Tool && s.key == line.Key {
			at = append(at, s)
		}
	}
	if len(at) != 1 || at[0].mixed {
		return "", "", nil, false
	}
	return at[0].tool, at[0].key, at[0].value, true
}

// FillWas is lines with each that has no was given the value it replaces, the
// one rules hold, and says whether one was.
func FillWas(lines []model.PinChange, rules []model.Rule) ([]model.PinChange, bool) {
	out, filled := slices.Clone(lines), false
	for i, k := range out {
		if _, _, value, ok := ReleaseValue(rules, k); ok && k.Was == nil {
			out[i].Was, filled = value, true
		}
	}
	return out, filled
}
