package project

// gragas upgrade's plan (spec 15.3, S43, S71): what moving a project's lock
// from the release it holds to the release chosen changes, and the pin with it
// where the pin names another. What a release's changelog and its checker code
// say is display only, so the plan shows them and they decide nothing; a
// changelog's versions decide which of its entries are shown (ActionLines), and
// that alone. What decides is the two releases' own rules: a skip is redundant
// only when the rule it waives is retired, replaced or gone in the release
// moved to.

import (
	"fmt"
	"strconv"

	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pinedit"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// The sections of an upgrade's plan, in the order of spec 15.3. A section
// with nothing in it is left out.
const (
	UpgradeChanges = "What changes"
	UpgradeActions = "Consumer actions"
	UpgradeWritten = "What is written where"
	UpgradeRekeyed = "Re-keyed or orphaned"
	UpgradeValues  = "Values the rulebook moved"
	UpgradePlaced  = "Files the release places"
	UpgradeInstall = "What to install"
	UpgradeCode    = "Checker-code changes"
)

// GragasMove is the gragas release the lock's row names, before and after;
// From is "" where the lock had no row.
type GragasMove struct{ From, To string }

// UpgradeInput is what an upgrade's plan is made of: the rulebook, the
// lock's release From and the release To it moves to, a newer one; how To was
// chosen, and what else moves with it; each release's rules and checker code;
// the pin's skip lines; and what the source's withdrawn list says of To.
type UpgradeInput struct {
	Rulebook, From, To string
	// Several is what a pin of several rulebooks adds: that one of them moves,
	// and what the move does to the rules they share.
	Several []string
	// Gragas is the move of the lock's gragas row, nil when it stays.
	Gragas   *GragasMove
	Old, New []model.Rule
	// OldScopes and NewScopes are the scopes of the project's packages by each
	// release's own vocabulary, none where the packages cannot be read. Decides:
	// a rule out of scope in all of them is counted, not listed (elsewhere).
	OldScopes, NewScopes []Scope
	// OtherTools are the tools both releases give to other parts than the
	// project's. Decides: a setting of one is counted, not listed (settingChanges).
	OtherTools       []string
	OldCode, NewCode []CheckerCode
	Skips            []model.Skip
	// Lines are the other lines of the pins that name a rule by an old id, and
	// the comments in the code that do; CommentsUnread is why those could not
	// be read, "" where they were.
	Lines          []LineMove
	CommentsUnread string
	// Moved are the lines of change whose rule To holds otherwise (ChangeMoves),
	// and Values those whose setting To gives another value.
	Moved  []ChangeMove
	Values []ChangeValue
	// Words are the questions about the lines that word a rule.
	Words []WordsQuestion
	// Changelog is the changelog of release To, nil when it ships none.
	Changelog *model.Changelog
	// Withdrawn is what the withdrawn list says of To, in the plan's words.
	Withdrawn string
	// Engine is the line on To's engine minimum, where this build could not be
	// held to it.
	Engine []string
	// Chosen is how To was chosen, in the plan's words after "release <To>
	// is the target: ".
	Chosen string
	// ChosenSaid makes Chosen from its words, nil to say it as one word.
	ChosenSaid Said
	// Fingerprint is the one the lock takes for To, and Behind what stands
	// behind it, in the words init's plan uses.
	Fingerprint, Behind string
	// Pin is the pin's own move, nil when the pin names To already.
	Pin *PinMove
	// Publishers is what the yes adds to the publishers the pin names, nil when
	// it adds none.
	Publishers *PublishersMove
	// Taken is how many checks the yes takes by the publishers it names.
	Taken int
	// Newer is the newest release the source lists that is not withdrawn,
	// when it is newer than To, "" when none is.
	Newer string
	// Placed is what becomes of the files the releases place in the project.
	Placed Placing
	// Files are the project's files the yes writes, beside the pin's.
	Files UpgradeFiles
	// Install are the lines on the linters' packages the move changes: each
	// install line and under it what differs, none where nothing does.
	Install []string
	// Own are the changes that write the files gragas keeps for git in its
	// folder, none when both are there.
	Own []model.Change
	// Say is a word as a screen may show it, by the names list. Nil gives the
	// plan's sections no shown form.
	Say func(string) string
	// NoLogin is a word with each login in it hidden, which the plan holds and
	// shows in its place. Nil hides none.
	NoLogin func(string) string
}

// UpgradeFiles are the paths of the project's files an upgrade writes: the
// pin, whose skip lines it re-keys, the state file,
// "" when it is left as it is, the lock, and the history the yes is a line of.
type UpgradeFiles struct{ Pin, State, Lock, History string }

// PinMove is the pin's move with an upgrade to a release it does not name yet:
// the pin's file and the release it names.
type PinMove struct{ File, From string }

// PublishersMove is the change of the publishers the pin at File names.
type PublishersMove struct {
	File     string
	From, To []string
}

// Change is the move as a plan's change.
func (m PublishersMove) Change() model.Change {
	return model.Change{Entity: "pin", Field: "publishers", Before: strings.Join(m.From, ", "), After: strings.Join(m.To, ", ")}
}

// CheckerCode is one checker-code artifact a release ships.
type CheckerCode struct {
	// Name is its name. Decides: a check of one name is the same one in the
	// next release.
	Name string
	// Publisher is who publishes it. Decides: a project takes it by this name
	// (AnswerCode).
	Publisher string
	// Digest is the digest of its files. Display only.
	Digest string
	// From is the rulebook the release took it from, "" for its own. Display
	// only.
	From string
}

// PlanUpgrade is the plan of in: the lock moving from From to To, how To was
// chosen and the pin's own move, a newer release the source lists, the rules
// that change between them, the consumer actions To's changelog names for
// the releases after From, what becomes of each file the releases place in the
// project, the skip lines the move makes redundant or re-keys, and the checker
// code that changes. What is written where names each file in the order it is
// written, the line of the yes last.
//
// Each section holds its lines as they are, and with in.Say its shown form
// beside them, a line for a line.
func PlanUpgrade(in UpgradeInput) (model.Delta, []model.Section) {
	moves := SkipMoves(in)
	delta := model.Delta{Changes: []model.Change{{Entity: "lock", Field: "release", Before: in.From, After: in.To}}}
	if m := in.Gragas; m != nil {
		delta.Changes = append(delta.Changes, model.Change{Entity: "lock", Field: "gragas", Before: m.From, After: m.To})
	}
	if m := in.Pin; m != nil {
		delta.Changes = append(delta.Changes, model.Change{Entity: "pin", Field: "version", Before: m.From, After: in.To})
	}
	if in.Publishers != nil {
		delta.Changes = append(delta.Changes, in.Publishers.Change())
	}
	// a redundant line stays as it is, so it is said and is no change
	for _, m := range Rekeys(moves) {
		delta.Changes = append(delta.Changes, m.change())
	}
	for _, m := range in.Lines {
		if m.What != "comment" {
			delta.Changes = append(delta.Changes, model.Change{Entity: m.What + ":" + m.Was, Field: "rule", Before: m.Was, After: string(m.To)})
		}
	}
	if len(in.Placed.Lines) > 0 {
		delta.Changes = append(delta.Changes, in.Placed.Changes...)
	}
	delta.Changes = append(delta.Changes, changeLines(in.Moved, in.Values, in.Words)...)
	delta.Changes = append(delta.Changes, in.Own...)
	out := in.sections(moves, asHeld)
	if in.Say != nil {
		for i, shown := range in.sections(moves, in.Say) {
			out[i].Shown = &shown
		}
	}
	return delta, out
}

// sections are the plan's sections with each word they hold as say has it. What
// say does to a word decides nothing: the sections and their lines are the
// same ones, in the same order, under every say. A login is hidden before say has
// the word, since a name hidden inside one would leave the rest of it.
func (in UpgradeInput) sections(moves []SkipMove, names func(string) string) []model.Section {
	say := func(text string) string { return names(in.noLogin(text)) }
	changes, left := in.changes(say)
	out := []model.Section{{Title: UpgradeChanges, Lines: changes}}
	if lines := in.actions(left, say); len(lines) > 0 {
		out = append(out, model.Section{Title: UpgradeActions, Lines: lines})
	}
	out = append(out, model.Section{Title: UpgradeWritten, Lines: writtenLines(in, moves, say)})
	if len(in.Values)+len(in.Words) > 0 {
		lines := valueLines(in.Values, say)
		for _, q := range in.Words {
			lines = append(lines, q.said(say))
		}
		out = append(out, model.Section{Title: UpgradeValues, Lines: lines})
	}
	if len(moves)+len(in.Moved)+len(in.Lines) > 0 || in.CommentsUnread != "" {
		lines := make([]string, 0, len(moves)+len(in.Moved)+len(in.Lines)+1)
		for _, m := range moves {
			lines = append(lines, m.line(say))
		}
		for _, m := range in.Moved {
			lines = append(lines, m.line(say))
		}
		for _, m := range in.Lines {
			lines = append(lines, m.said(in.To, say))
		}
		if in.CommentsUnread != "" {
			lines = append(lines, "whether a skip comment in the code names a rule by an old id cannot be told: "+say(in.CommentsUnread))
		}
		out = append(out, model.Section{Title: UpgradeRekeyed, Lines: lines})
	}
	if len(in.Placed.Lines) > 0 {
		out = append(out, model.Section{Title: UpgradePlaced, Lines: saidLines(in.Placed.Lines, in.Placed.Said, say)})
	}
	if lines := codeChanges(in.OldCode, in.NewCode, say); len(lines) > 0 {
		out = append(out, model.Section{Title: UpgradeCode, Lines: lines})
	}
	if len(in.Install) > 0 {
		lines := make([]string, len(in.Install))
		for i, l := range in.Install {
			lines[i] = say(l)
		}
		out = append(out, model.Section{Title: UpgradeInstall, Lines: lines})
	}
	return out
}

// noLogin is text as NoLogin has it.
func (in UpgradeInput) noLogin(text string) string {
	if in.NoLogin == nil {
		return text
	}
	return in.NoLogin(text)
}

// changes are the lock's and the pin's moves, how To was chosen, what the
// source says of it, and the rules that change, beside the ids of the ones left
// out (ruleChanges).
func (in UpgradeInput) changes(say func(string) string) ([]string, unlistedRules) {
	to := say(in.To)
	out := []string{in.lockLine(say)}
	for _, line := range in.Several {
		out = append(out, say(line))
	}
	if in.Chosen != "" {
		chosen := in.ChosenSaid
		if chosen == nil {
			chosen = func(say func(string) string) string { return say(in.Chosen) }
		}
		out = append(out, "release "+to+" is the target: "+chosen(say))
	}
	if in.Fingerprint != "" {
		out = append(out, "release "+to+" is held to fingerprint "+say(in.Fingerprint)+", "+in.Behind)
	}
	if m := in.Pin; m != nil {
		out = append(out, SaidBy("/", m.File, say)+" moves from release "+say(m.From)+" to "+to)
	}
	if in.Withdrawn != "" {
		out = append(out, say(in.Withdrawn))
	}
	for _, line := range in.Engine {
		out = append(out, say(line))
	}
	if in.Newer != "" {
		out = append(out, NewerLine(say(in.Newer), to))
	}
	rules, left := ruleChanges(in, say)
	return append(out, rules...), left
}

// lockLine is the plan's first line: the release the lock moves between, or,
// where the rulebook's release stays, that it does.
func (in UpgradeInput) lockLine(say func(string) string) string {
	if in.From != in.To {
		return "the lock moves from release " + say(in.From) + " to " + say(in.To) + " of " + say(in.Rulebook) + ": " + step(in.From, in.To)
	}
	line := "the lock keeps release " + say(in.To) + " of " + say(in.Rulebook)
	m := in.Gragas
	switch {
	case m == nil:
		return line
	case m.From == "":
		return line + ", and takes a gragas row, for gragas " + say(m.To)
	}
	return line + ", and its gragas row moves from gragas " + say(m.From) + " to " + say(m.To)
}

// writtenLines are the files the move writes, in the order they are written,
// and what each holds then.
func writtenLines(in UpgradeInput, moves []SkipMove, say func(string) string) []string {
	var out []string
	for _, c := range in.Own {
		out = append(out, SaidBy("/", strings.TrimPrefix(c.Entity, "file:"), say)+": "+say(c.After))
	}
	if n := len(Rekeys(moves)); n > 0 {
		out = append(out, SaidBy("/", in.Files.Pin, say)+": "+model.Plural(n, "skip")+" re-keyed")
	}
	var pins []string
	count := map[string]int{}
	for _, m := range in.Lines {
		if m.What == "comment" {
			continue
		}
		if count[m.File] == 0 {
			pins = append(pins, m.File)
		}
		count[m.File]++
	}
	for _, p := range pins {
		out = append(out, SaidBy("/", p, say)+": "+model.Plural(count[p], "line")+" re-keyed")
	}
	if n := len(in.ChangeEdits()); n > 0 {
		out = append(out, SaidBy("/", in.Files.Pin, say)+": "+model.Plural(n, "line")+" of change rewritten")
	}
	if in.Files.State != "" {
		out = append(out, SaidBy("/", in.Files.State, say)+": what the source withdraws, as read today")
	}
	if in.Pin != nil {
		out = append(out, SaidBy("/", in.Pin.File, say)+": release "+say(in.To))
	}
	if m := in.Publishers; m != nil {
		out = append(out, SaidBy("/", m.File, say)+": the publishers this yes takes")
	}
	if n := len(in.Placed.Targets); n > 0 {
		named := ", each named below"
		if n == 1 {
			named = ", named below"
		}
		out = append(out, model.Plural(n, "placed file")+named)
	}
	return append(out, SaidBy("/", in.Files.Lock, say)+": release "+say(in.To)+", its commit, its fingerprint and the digest of each of its files",
		SaidBy("/", in.Files.History, say)+": one line for this yes"+takenLines(in.Taken))
}

// takenLines is what the history gets beside the yes's own line, "" where the
// yes takes no check: it may take one with no publisher new to the pin.
func takenLines(checks int) string {
	if checks == 0 {
		return ""
	}
	return ", and one for each check --publisher takes"
}

// NewerLine says the source lists release newer, newer than to, the one an
// upgrade moves to or finds the project at.
func NewerLine(newer, to string) string {
	return "the source lists release " + newer + ", newer than " + to
}

// step names the release a move from one version to a newer one crosses: a
// major, a minor or a patch release.
func step(from, to string) string {
	f, t := strings.SplitN(from, ".", 3), strings.SplitN(to, ".", 3)
	switch {
	case len(f) < 2 || len(t) < 2 || f[0] != t[0]:
		return "a major release"
	case f[1] != t[1]:
		return "a minor release"
	}
	return "a patch release"
}

// ruleIndex finds a release's rules by id, and by an alias a rule keeps
// from before it was renumbered.
type ruleIndex struct {
	byID, byAlias map[model.RuleID]*model.Rule
}

func indexRules(rules []model.Rule) ruleIndex {
	ix := ruleIndex{byID: map[model.RuleID]*model.Rule{}, byAlias: map[model.RuleID]*model.Rule{}}
	for i := range rules {
		r := &rules[i]
		ix.byID[r.ID] = r
		for _, a := range r.Aliases {
			ix.byAlias[a] = r
		}
	}
	return ix
}

// find is the rule id names, by its id first and then by an alias; nil when
// the release holds neither.
func (ix ruleIndex) find(id model.RuleID) *model.Rule {
	if r, ok := ix.byID[id]; ok {
		return r
	}
	return ix.byAlias[id]
}

// before is the rule of an older release that r was, nil for none, and the alias
// of r it was held by, "" where it has r's own id.
func (ix ruleIndex) before(r model.Rule) (was *model.Rule, alias model.RuleID) {
	if was := ix.byID[r.ID]; was != nil {
		return was, ""
	}
	for _, a := range r.Aliases {
		if was := ix.byID[a]; was != nil {
			return was, a
		}
	}
	return nil, ""
}

// ruleChanges are the rules the move changes, read from the two releases'
// own rules: each rule of To added, re-keyed, retired, replaced or with a new
// status, strength or setting (settingChanges), in To's order, then each rule of
// From that To holds by no id and no alias. The ones that are none of the
// project's (elsewhere) are one line with their number, and their ids are the
// second answer; the settings of other parts' tools are one more, the last.
func ruleChanges(in UpgradeInput, say func(string) string) ([]string, unlistedRules) {
	old, now := indexRules(in.Old), indexRules(in.New)
	var out []string
	left, settings, ids := 0, 0, unlistedRules{}
	add := func(was, is *model.Rule, lines []string, others int) {
		switch {
		case len(lines)+others == 0:
		case in.elsewhere(old, now, was, is):
			left++
			ids.add(now, was, is)
		default:
			settings += others
			out = append(out, lines...)
		}
	}
	for i := range in.New {
		was, lines := ruleChange(old, in.New[i], say)
		others := 0
		if was != nil {
			var set []string
			set, others = in.settingChanges(*was, in.New[i], say)
			lines = append(lines, set...)
		}
		add(was, &in.New[i], lines, others)
	}
	for i, r := range in.Old {
		if now.find(r.ID) == nil {
			add(&in.Old[i], nil, []string{"rule " + say(string(r.ID)) + ": gone from " + say(in.To)}, 0)
		}
	}
	if left > 0 {
		out = append(out, elsewhereLine(left))
	}
	if settings > 0 {
		out = append(out, otherToolsLine(settings))
	}
	return out, ids
}

// ruleChange is the rule of old that r was, nil for none, and the lines on what
// changed in it but its settings, none where nothing did.
func ruleChange(old ruleIndex, r model.Rule, say func(string) string) (*model.Rule, []string) {
	var out []string
	was, alias := old.before(r)
	if alias != "" {
		out = append(out, "rule "+say(string(alias))+": re-keyed as "+say(string(r.ID)))
	}
	switch {
	case was == nil:
		return nil, append(out, "rule "+say(string(r.ID))+": added")
	case was.Status != model.Retired && r.Status == model.Retired && r.ReplacedBy != "":
		out = append(out, "rule "+say(string(r.ID))+": replaced by "+say(string(r.ReplacedBy)))
	case was.Status != r.Status:
		out = append(out, "rule "+say(string(r.ID))+": "+string(was.Status)+" to "+string(r.Status))
	}
	if was.Strength != r.Strength {
		out = append(out, "rule "+say(string(r.ID))+": "+string(was.Strength)+" to "+string(r.Strength))
	}
	return was, out
}

// SkipMove is what an upgrade makes of one skip line: re-keyed to the id To its
// rule has in the release moved to, or, when To is "", redundant, since that
// release holds no such rule to leave out. A redundant line stays. Why says it
// in the plan's words.
type SkipMove struct {
	// At is the line's place in the pin's skip, from 0.
	At   int
	Skip model.Skip
	To   model.RuleID
	Why  Said
}

// line is m as the plan says it, its words as say has them.
func (m SkipMove) line(say func(string) string) string {
	what := "re-keyed: "
	if m.To == "" {
		what = "redundant, and kept: "
	}
	in := "the whole project"
	if len(m.Skip.In) > 0 {
		in = SaidBy("/", strings.Join(m.Skip.In, ", "), say)
	}
	return "skip of " + say(m.Skip.Rule) + " for " + in + ": " + what + m.Why(say)
}

// change is m in the plan's delta.
func (m SkipMove) change() model.Change {
	return model.Change{Entity: "skip:" + m.Skip.Rule, Field: "rule", Before: m.Skip.Rule, After: string(m.To)}
}

// SkipMoves are the skip lines the move makes redundant or re-keys (S71): the
// rule a line names, by id or alias, live in From and retired, replaced or gone
// in To makes it redundant; one To holds under another id re-keys it. A line of
// a rule From does not hold or holds retired is not the move's to judge.
func SkipMoves(in UpgradeInput) []SkipMove {
	old, now := indexRules(in.Old), indexRules(in.New)
	var out []SkipMove
	for i, s := range in.Skips {
		if to, why, moved := ruleMove(old, now, s.Rule, in.To); moved {
			out = append(out, SkipMove{At: i, Skip: s, To: to, Why: why})
		}
	}
	return out
}

// ruleMove is what the move to release version does with the rule a line of the
// pin names, by id or alias (S71): why, and the id to holds it under where the
// line is re-keyed. moved is false where the line stays as it is and there is
// nothing to say of it.
func ruleMove(old, now ruleIndex, name, version string) (to model.RuleID, why Said, moved bool) {
	was := old.find(model.RuleID(name))
	if was == nil || was.Status == model.Retired {
		return "", nil, false
	}
	switch r := now.find(was.ID); {
	case r == nil:
		why = whyMoved(was.ID, " is gone from ", "", version)
	case r.Status == model.Retired && r.ReplacedBy != "":
		why = whyMoved(was.ID, " is replaced by ", r.ReplacedBy, version)
	case r.Status == model.Retired:
		why = whyMoved(was.ID, " is retired in ", "", version)
	case string(r.ID) != name:
		// an old id is written over also where this move leaves the id
		to, why = r.ID, whyMoved(model.RuleID(name), " is ", r.ID, version)
	default:
		return "", nil, false
	}
	return to, why, true
}

// Rekeys are the moves that change the pin.
func Rekeys(moves []SkipMove) []SkipMove {
	return slices.DeleteFunc(slices.Clone(moves), func(m SkipMove) bool { return m.To == "" })
}

// RekeySkips is the pin was with the rule of each re-keyed line changed, and
// every other byte as it was. A line that no longer holds the rule its move is
// of is a *FileError: the pin changed since the moves were made.
func RekeySkips(was []byte, moves []SkipMove) ([]byte, error) {
	for _, m := range Rekeys(moves) {
		out, err := rekey(was, "skip", m.At, m.Skip.Rule, m.To)
		if err != nil {
			return nil, err
		}
		was = out
	}
	return pinFits(was)
}

// rekey is the pin was with the rule of the line at place at of list, which
// names rule, changed to to.
func rekey(was []byte, list string, at int, rule string, to model.RuleID) ([]byte, error) {
	if !lineHolds(was, list, at, "rule", rule) {
		return nil, &FileError{finding(".gragas/pin.json", ordered.ElementLine(was, list, at),
			"%s %d no longer holds the rule %s, so it is not re-keyed: run the command again", list, at+1, rule)}
	}
	out, err := pinedit.Set(was, "/"+list+"/"+strconv.Itoa(at), "rule", []byte(ordered.JSON(string(to), -1)), readsAsJSON)
	if err != nil {
		return nil, fmt.Errorf("re-key a %s: %w", list, err)
	}
	return out, nil
}

// whyMoved says what became of the rule id in release to: what, and the rule by
// it became, "" for none.
func whyMoved(id model.RuleID, what string, by model.RuleID, to string) Said {
	return func(say func(string) string) string {
		out := say(string(id)) + what
		if by != "" {
			out += say(string(by)) + " in "
		}
		return out + say(to)
	}
}

// codeChanges are the checker code added, changed or removed between the
// two releases, by name: a new digest or publisher is a change. Display only.
func codeChanges(old, now []CheckerCode, say func(string) string) []string {
	had := map[string]CheckerCode{}
	for _, c := range old {
		had[c.Name] = c
	}
	var out []string
	for _, c := range now {
		w, ok := had[c.Name]
		delete(had, c.Name)
		switch {
		case !ok:
			out = append(out, "checker code "+say(c.Name)+": added, by "+say(c.Publisher)+", digest "+say(c.Digest))
		case w.Publisher != c.Publisher:
			out = append(out, "checker code "+say(c.Name)+": publisher "+say(w.Publisher)+" to "+say(c.Publisher)+", digest "+say(w.Digest)+" to "+say(c.Digest))
		case w.Digest != c.Digest:
			out = append(out, "checker code "+say(c.Name)+" by "+say(c.Publisher)+": digest "+say(w.Digest)+" to "+say(c.Digest))
		}
	}
	for _, c := range old {
		if _, ok := had[c.Name]; ok {
			out = append(out, "checker code "+say(c.Name)+" by "+say(c.Publisher)+": removed")
		}
	}
	return out
}
