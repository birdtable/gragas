package project

// What an upgrade makes of the lines of change that word a rule, and of those
// that share a setting with one (spec S39, S71): a rule's value, sentence and
// examples hang together, so one that moved asks about all the line has of
// them, and the reasoning is asked about only where it moved.

import (
	"cmp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// ruleState is what one release says of a rule, of what a line can replace.
type ruleState struct {
	sentence string
	// reason and examples are digests, and values each setting's value as
	// JSON, by its tool and key
	reason, examples string
	values           map[string]string
}

// ruleStateOf is what rules say of the rule id, whose example pairs have the
// digest examples.
func ruleStateOf(rules []model.Rule, id, examples string) (ruleState, bool) {
	r, ok := ruleNamed(rules, id)
	if !ok || r.Status == model.Retired {
		return ruleState{}, false
	}
	why := map[string]any{}
	if re := r.Reasoning; re != nil {
		why = map[string]any{"definition": re.Definition, "pros": anys(re.Pros), "cons": anys(re.Cons), "decision": re.Decision}
	}
	out := ruleState{sentence: r.Statement, reason: digest.Prefixed([]byte(ordered.JSON(orderedValue(why), -1))), examples: examples, values: map[string]string{}}
	for _, s := range settingsOf(r) {
		out.values[s.tool+" "+s.key] = ordered.JSON(orderedValue(s.value), -1)
	}
	return out, true
}

func anys(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

// row is s as the lock holds it while its question is open.
func (s ruleState) row() string {
	values := map[string]any{}
	for k, v := range s.values {
		values[k] = v
	}
	return ordered.JSON(orderedValue(map[string]any{"sentence": s.sentence, "reason_text": s.reason, "examples": s.examples, "values": values}), -1)
}

// stateRead is the state a row of the lock holds.
func ruleStateRead(row string) (ruleState, bool) {
	read, err := ordered.ParseJSON([]byte(row))
	m, ok := read.(*ordered.Map)
	if err != nil || !ok {
		return ruleState{}, false
	}
	text := func(m *ordered.Map, key string) string {
		v, _ := m.Get(key)
		if s, ok := v.(string); ok {
			return s
		}
		return ""
	}
	out := ruleState{sentence: text(m, "sentence"), reason: text(m, "reason_text"), examples: text(m, "examples"), values: map[string]string{}}
	if v, _ := m.Get("values"); v != nil {
		if values, ok := v.(*ordered.Map); ok {
			for _, k := range values.Keys() {
				out.values[k] = text(values, k)
			}
		}
	}
	return out, true
}

// words is what of s the line k replaces, in the form of was_words; nil where
// it words nothing.
func (s ruleState) words(k model.PinChange) *model.PinWords {
	var out model.PinWords
	if k.Sentence != "" {
		out.Sentence = s.sentence
	}
	if k.ReasonText != "" {
		out.ReasonText = s.reason
	}
	if k.Examples != nil {
		out.Examples = s.examples
	}
	if out == (model.PinWords{}) {
		return nil
	}
	return &out
}

// value is the value of the setting the line k gives one, nil where s has
// none.
func (s ruleState) value(k model.PinChange) any {
	var found []string
	for setting, v := range s.values {
		if k.Tool == "" || setting == k.Tool+" "+k.Key {
			found = append(found, v)
		}
	}
	if k.Value == nil || len(found) != 1 {
		return nil
	}
	read, err := ordered.ParseJSON([]byte(found[0]))
	if err != nil {
		return nil
	}
	return changeValue(read)
}

// LineWas is what a line of change is to say it replaced.
type LineWas struct {
	Was   any
	Words *model.PinWords
}

// WordsLine is one line of a question about words.
type WordsLine struct {
	// At is the line's place in the pin's change, from 0.
	At   int
	Line model.PinChange
	// Drop are the members follow takes out of the line, none where it keeps
	// them all.
	Drop []string
	// Kept is what the line says it replaced once answered, and Left while the
	// question is open.
	Kept, Left LineWas
}

// RuleMoved is a rule and what of it the release moved.
type RuleMoved struct {
	Rule   string
	Fields []string
}

// WordsQuestion is the one question about the lines of a rule, or of rules that
// share a setting.
type WordsQuestion struct {
	Lines []WordsLine
	Moved []RuleMoved
	// Open are the rows of the lock while the question is open.
	Open   []model.LockAsked
	Answer string
}

// WordsMove is what a move is judged from.
type WordsMove struct {
	// Was are the lines as the pin holds them, and Now the same lines with the
	// ids their rules have in New.
	Was, Now []model.PinChange
	Old, New []model.Rule
	// OldExamples and NewExamples are a digest of each rule's example pairs.
	OldExamples, NewExamples map[model.RuleID]string
	Asked                    []model.LockAsked
}

// Questions are the questions of m, and Grouped the places of the lines that are
// asked about here, and so never alone about their value.
func (m WordsMove) Questions() (questions []WordsQuestion, grouped map[int]bool) {
	grouped = map[int]bool{}
	for _, group := range m.groups() {
		if !slices.ContainsFunc(group, func(i int) bool { return HasWords(m.Now[i]) }) {
			continue
		}
		for _, i := range group {
			grouped[i] = true
		}
		if q, asks := m.question(group); asks {
			questions = append(questions, q)
		}
	}
	return questions, grouped
}

// groups are the places of the lines of rules New holds, those of one rule or
// of rules that share a setting together, in the order of their first lines.
func (m WordsMove) groups() [][]int {
	var groups [][]int
	// holds are each group's rules and settings
	var holds [][]string
	for i, k := range m.Now {
		r, ok := ruleNamed(m.New, k.Rule)
		if !ok || r.Status == model.Retired {
			continue
		}
		mine := []string{string(r.ID)}
		for _, s := range settingsOf(r) {
			mine = append(mine, s.tool+" "+s.key)
		}
		members := []int{i}
		for g := range slices.Backward(groups) {
			if !slices.ContainsFunc(mine, func(x string) bool { return slices.Contains(holds[g], x) }) {
				continue
			}
			mine = append(mine, holds[g]...)
			members = append(members, groups[g]...)
			groups, holds = slices.Delete(groups, g, g+1), slices.Delete(holds, g, g+1)
		}
		slices.Sort(members)
		groups, holds = append(groups, members), append(holds, mine)
	}
	slices.SortFunc(groups, func(a, b []int) int { return cmp.Compare(a[0], b[0]) })
	return groups
}

// question is the question of the lines at group, false where follow would take
// nothing out. A sentence and a setting may not disagree, so a value, sentence
// or examples that moved for any rule of the group takes those of every line.
func (m WordsMove) question(group []int) (WordsQuestion, bool) {
	var lines []judged
	three := false
	for _, i := range group {
		now := m.Now[i]
		id := idOf(m.New, now.Rule)
		is, ok := ruleStateOf(m.New, now.Rule, m.NewExamples[id])
		if !ok {
			continue
		}
		j := judged{at: i, id: string(id), is: is}
		j.before, j.open = m.before(m.Was[i], j.id, is)
		j.valueMoved = !sameSettings(j.before.values, is.values)
		three = three || j.valueMoved || j.before.sentence != is.sentence || j.before.examples != is.examples
		lines = append(lines, j)
	}
	var out WordsQuestion
	asks := false
	seen := map[string]bool{}
	for _, j := range lines {
		was, now := m.Was[j.at], m.Now[j.at]
		reasonMoved := j.before.reason != j.is.reason
		line := WordsLine{At: j.at, Line: was, Kept: LineWas{Was: j.is.value(now), Words: j.is.words(now)}, Left: LineWas{Was: j.before.value(now), Words: j.before.words(now)}}
		line.Drop = dropped(now, three, reasonMoved)
		out.Lines = append(out.Lines, line)
		asks = asks || len(line.Drop) > 0
		moved := RuleMoved{Rule: now.Rule, Fields: j.moved(reasonMoved)}
		if seen[j.id] || len(moved.Fields) == 0 && !j.open {
			continue
		}
		seen[j.id] = true
		if len(moved.Fields) > 0 {
			out.Moved = append(out.Moved, moved)
		}
		out.Open = append(out.Open, model.LockAsked{Rule: j.id, Was: j.before.row()})
	}
	return out, asks
}

// judged is a line of a question as it is judged: the rule's id in New, what
// the line replaced and what New says.
type judged struct {
	at               int
	id               string
	before, is       ruleState
	open, valueMoved bool
}

// moved are what of the rule moved, reasoning as given.
func (j judged) moved(reason bool) []string {
	var out []string
	for _, f := range []struct {
		name  string
		moved bool
	}{{"value", j.valueMoved}, {"sentence", j.before.sentence != j.is.sentence}, {"examples", j.before.examples != j.is.examples}, {"reasoning", reason}} {
		if f.moved {
			out = append(out, f.name)
		}
	}
	return out
}

// before is what the line replaced: what the lock holds of an open question
// about its rule, else what Old says, else is, where Old has no such rule. The
// lock holds the rule's id as the release that asked had it, so a rule
// renumbered since is looked up by the id it had in Old too.
func (m WordsMove) before(was model.PinChange, id string, is ruleState) (ruleState, bool) {
	old := string(idOf(m.Old, was.Rule))
	for _, a := range m.Asked {
		// at a switch, the lock may hold id for another rule of the release left
		if a.Rule != "" && (a.Rule == old || a.Rule == id && !holdsAnother(m.Old, id, old)) {
			if s, ok := ruleStateRead(a.Was); ok {
				return s, true
			}
		}
	}
	if s, ok := ruleStateOf(m.Old, was.Rule, m.OldExamples[model.RuleID(old)]); ok {
		return s, false
	}
	return is, false
}

// holdsAnother says whether rules have, under the id id, a rule other than the
// one of the id old.
func holdsAnother(rules []model.Rule, id, old string) bool {
	return id != old && slices.ContainsFunc(rules, func(r model.Rule) bool { return string(r.ID) == id })
}

// sameSettings says whether a and b give the same settings the same values.
func sameSettings(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if other, ok := b[k]; !ok || other != v {
			return false
		}
	}
	return true
}

// idOf is the id of the rule named name, "" where rules have none.
func idOf(rules []model.Rule, name string) model.RuleID {
	r, _ := ruleNamed(rules, name)
	return r.ID
}

// dropped are the members of k follow takes out: its value, sentence and
// examples where one of the three moved, and its reasoning where that did.
func dropped(k model.PinChange, three, reason bool) []string {
	var out []string
	if three && k.Value != nil {
		out = append(out, "value")
	}
	if three && k.Sentence != "" {
		out = append(out, "sentence")
	}
	if three && k.Examples != nil {
		out = append(out, "examples")
	}
	if reason && k.ReasonText != "" {
		out = append(out, "reason_text")
	}
	return out
}

// Followed is k, the line once follow has taken its members out, and whether
// it keeps any.
func (l WordsLine) Followed(k model.PinChange) (model.PinChange, bool) {
	for _, member := range l.Drop {
		switch member {
		case "value":
			k.Value, k.Tool, k.Key, k.Was = nil, "", "", nil
		case "sentence":
			k.Sentence = ""
		case "examples":
			k.Examples = nil
		case "reason_text":
			k.ReasonText = ""
		}
	}
	return k, k.Value != nil || HasWords(k)
}

// edit writes into e what the answer makes of the line.
func (l WordsLine) edit(e *ChangeEdit, answer string) {
	k, keeps := l.Line, true
	if answer == model.ValueFollow {
		k, keeps = l.Followed(k)
	}
	if !keeps {
		e.Remove = true
		return
	}
	says := l.Kept
	if answer == "" {
		says = l.Left
	}
	if answer == model.ValueFollow {
		e.Unset = slices.Clone(l.Drop)
		if slices.Contains(l.Drop, "value") {
			e.Unset = append(e.Unset, "tool", "key", "was")
		}
	}
	if k.Value != nil && says.Was != nil && !SameValue(k.Was, says.Was) {
		e.Was = says.Was
	}
	var words model.PinWords
	if says.Words != nil {
		words = *says.Words
	}
	if k.Sentence == "" {
		words.Sentence = ""
	}
	if k.ReasonText == "" {
		words.ReasonText = ""
	}
	if k.Examples == nil {
		words.Examples = ""
	}
	switch {
	case words == (model.PinWords{}):
		if l.Line.WasWords != nil {
			e.Unset = append(e.Unset, "was_words")
		}
	case l.Line.WasWords == nil || *l.Line.WasWords != words:
		e.Words = &words
	}
}

// said is the question and what became of it.
func (q WordsQuestion) said(say func(string) string) string {
	var moved, goes []string
	for _, m := range q.Moved {
		moved = append(moved, say(m.Rule)+"'s "+strings.Join(m.Fields, " and "))
	}
	for _, l := range q.Lines {
		if len(l.Drop) > 0 {
			goes = append(goes, say(l.Line.Rule)+"'s "+strings.Join(l.Drop, " and "))
		}
	}
	out := "change: the rulebook moved " + strings.Join(moved, ", ") + "; follow takes out " + strings.Join(goes, ", ")
	switch q.Answer {
	case model.ValueKeep:
		return out + ": kept"
	case model.ValueFollow:
		return out + ": followed"
	}
	return out + ": the question is open, and the project's words and values hold"
}

// Row is the question as it is asked.
func (q WordsQuestion) Row(say func(string) string) string {
	return strings.TrimSuffix(q.said(say), ": the question is open, and the project's words and values hold")
}

// AskedState is what the lock holds a line of change of rule to have replaced
// while a question about the rule is open: its value and its words.
func AskedState(asked []model.LockAsked, rule model.RuleID, k model.PinChange) (LineWas, bool) {
	for _, a := range asked {
		if a.Rule != string(rule) {
			continue
		}
		if s, ok := ruleStateRead(a.Was); ok {
			return LineWas{Was: s.value(k), Words: s.words(k)}, true
		}
	}
	return LineWas{}, false
}

// ReleaseWords is what rules, whose example pairs have the digest examples,
// say of what the line k words; nil where it words nothing or they have no
// such rule.
func ReleaseWords(rules []model.Rule, k model.PinChange, examples string) *model.PinWords {
	s, ok := ruleStateOf(rules, k.Rule, examples)
	if !ok {
		return nil
	}
	return s.words(k)
}

// HasWords says whether the line k replaces any of a rule's words.
func HasWords(k model.PinChange) bool {
	return k.Sentence != "" || k.ReasonText != "" || k.Examples != nil
}
