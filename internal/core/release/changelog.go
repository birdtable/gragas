// This file is a release's changelog (docs/spec.md S11, S53, S75), computed
// from the diff: one entry for each rule, binding or preset change, and one
// for each checker-code change, each with the consumer action a project takes
// and the remedy where there is one. The actions are a closed table that is
// data, so a phrase is changed in a file and no Go. The release note and each
// entry's plain sentence are proposed here and a person rewrites them before
// the yes (S75); the digest of the words fixes what the yes approved. It is
// pure: it reads no file, port or clock. The package's doc is fetch.go's.

package release

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// Action is the key of one phrase of the closed table of consumer actions.
type Action string

// The actions. The table's keys are exactly these, no fewer and no more.
const (
	ActionNone           Action = "none"
	ActionAdopt          Action = "adopt"
	ActionRecheck        Action = "recheck"
	ActionReview         Action = "review"
	ActionTrial          Action = "trial"
	ActionTrialNoWarning Action = "trial_no_warning"
	ActionTrialUnknown   Action = "trial_unknown"
	ActionTrialShared    Action = "trial_shared_entry"
	ActionRetired        Action = "retired"
	ActionRestored       Action = "restored"
	ActionReplaced       Action = "replaced"
	ActionRenumbered     Action = "renumbered"
	ActionCheckerCode    Action = "checker_code"
	ActionPresetAdded    Action = "preset_added"
	ActionPresetRemoved  Action = "preset_removed"
)

// Actions are the keys of the table, in the order above.
func Actions() []Action {
	return []Action{
		ActionNone, ActionAdopt, ActionRecheck, ActionReview, ActionTrial, ActionTrialNoWarning, ActionTrialUnknown,
		ActionTrialShared, ActionRetired, ActionRestored, ActionReplaced, ActionRenumbered, ActionCheckerCode,
		ActionPresetAdded, ActionPresetRemoved,
	}
}

// ActionTable is the phrase of each action, as the data file holds it.
type ActionTable map[Action]string

// NewActions reads the table, a phrase for each action, as the data file holds
// it once its JSON is decoded by the caller.
// The table is closed: a key that is not an action, an action with no phrase
// and a phrase of more than one line are refused, each named.
func NewActions(raw map[string]string) (ActionTable, error) {
	known := Actions()
	for k := range raw {
		if !slices.Contains(known, Action(k)) {
			return nil, fmt.Errorf("the table of consumer actions names %q, which is not an action", clip(k))
		}
	}
	t := ActionTable{}
	for _, a := range known {
		p, ok := raw[string(a)]
		switch {
		case !ok || strings.TrimSpace(p) == "":
			return nil, fmt.Errorf("the table of consumer actions has no phrase for %q", a)
		case strings.ContainsAny(p, "\r\n") || p != strings.TrimSpace(p):
			return nil, fmt.Errorf("the phrase of the action %q is not one line with no space at either end", a)
		}
		t[a] = p
	}
	return t, nil
}

// Words are the text a person wrote over the proposal, before the yes. A
// field left empty keeps the proposal.
type Words struct {
	// Note is the release note.
	Note string
	// Sentences are each entry's sentence, by the entry's Entity, a newline
	// and its change kind.
	Sentences map[string]string
}

// ChangelogInputs are what a release's changelog is computed from.
type ChangelogInputs struct {
	// Version and Date are the release's, and Bumped its bump.
	Version, Date string
	Bumped        Bumped
	// Delta is the diff from the last tag, empty for a first release.
	Delta Delta
	// Plugins are the steps of the shipped plugins, said in a proposed note.
	Plugins []PluginStep
	// RulesLevel is the size the rules alone ask, before Plugins raised it.
	RulesLevel Level
	// Was and Now are the checker code the old and the new release list.
	Was, Now []model.CheckerRecord
	// Actions is the closed table of phrases.
	Actions ActionTable
	// NoWarning says a tool has no warning level (S53), so a binding of it
	// on trial fails as an error. nil reads every tool as having one.
	NoWarning func(tool string) bool
	// NoPlugin says the release has no plugin for a tool, so how the tool
	// shows a rule on trial is not known. nil says so of none.
	NoPlugin func(tool string) bool
	// Book is the new release's rulebook: a trial binding whose entry a rule
	// in force holds at error is built at that severity, and fails.
	Book model.Book
	// DiffLink is the link to a rule's diff, "" for none. nil gives none.
	DiffLink func(model.RuleID) string
	// Words are the person's rewrite of the proposal.
	Words Words
}

// Changelog is the release's changelog: entries in the order of the diff,
// rules first, then presets, then checker code, each list in canon order, so
// the same inputs are always the same changelog.
func Changelog(in ChangelogInputs) (model.ChangelogRelease, error) {
	for _, a := range Actions() {
		if in.Actions[a] == "" {
			return model.ChangelogRelease{}, fmt.Errorf("computing the changelog: the table of consumer actions has no phrase for %q", a)
		}
	}
	rel := model.ChangelogRelease{Version: in.Version, Date: in.Date, Bump: in.Bumped.Level.String()}
	if in.Bumped.First {
		rel.Bump = ""
		rel.Note = FirstReleaseChangelog
		if in.Words.Note != "" {
			rel.Note = in.Words.Note
		}
		return rel, nil
	}
	b := builder{in: in}
	for _, r := range in.Delta.Rules {
		b.rule(r)
	}
	for _, p := range in.Delta.Presets {
		b.preset(p)
	}
	b.checkers()
	rel.Entries = b.out
	rel.Note = in.Words.Note
	if rel.Note == "" {
		rel.Note = releaseNote(in.Bumped, in.RulesLevel, len(rel.Entries), in.Plugins)
	}
	return rel, nil
}

type builder struct {
	in  ChangelogInputs
	out []model.ChangelogEntry
}

// add appends one entry, its phrase from the table and its sentence the
// person's or the proposal.
func (b *builder) add(entity string, c model.ChangeKind, a Action, remedy, diff, sentence string) {
	if w := b.in.Words.Sentences[entity+"\n"+string(c)]; w != "" {
		sentence = w
	}
	b.out = append(b.out, model.ChangelogEntry{
		Release: b.in.Version, Entity: entity, Change: c, Sentence: sentence,
		ConsumerAction: b.in.Actions[a], Remedy: remedy, Diff: diff,
	})
}

func (b *builder) link(id model.RuleID) string {
	if b.in.DiffLink == nil {
		return ""
	}
	return b.in.DiffLink(id)
}

// rule adds one entry for each change of the rule and one for each of its
// bindings.
func (b *builder) rule(r RuleDiff) {
	id, diff := string(r.ID), b.link(r.ID)
	for _, c := range r.Changes {
		kind, act, remedy, sentence := b.ruleChange(r, c)
		b.add(id, kind, act, remedy, diff, sentence)
	}
	for _, bd := range r.Bindings {
		e := bd.Entry
		entity := fmt.Sprintf("%s: %s %s %s", id, e.Tool, e.Target, e.Key)
		kind, act, sentence := b.bindingChange(r, bd)
		b.add(entity, kind, act, "", diff, sentence)
	}
}

// ruleChange is the kind, action, remedy and sentence of one change of a rule.
func (b *builder) ruleChange(r RuleDiff, c RuleChange) (kind model.ChangeKind, act Action, remedy, sentence string) {
	switch c {
	case RuleAdded:
		// a proposed or retired rule asks nothing of a project
		if r.Status == model.Proposed {
			return model.ChangeAdded, ActionNone, "", "A new rule is proposed and does not apply yet."
		}
		if r.Status == model.Retired {
			return model.ChangeAdded, ActionNone, "", "A rule is added as retired and does not apply."
		}
		if r.Status == model.Trial {
			switch {
			case anyOf(b.in.NoWarning, r.Tools):
				return model.ChangeAdded, ActionTrialNoWarning, "", "A new rule is on trial, and it fails as an error for a tool with no warning."
			case b.trialInAnError(r.ID):
				return model.ChangeAdded, ActionTrialShared, "", sharedTrial
			case anyOf(b.in.NoPlugin, r.Tools):
				return model.ChangeAdded, ActionTrialUnknown, "", "A new rule is on trial, and this release has no plugin for one of its tools."
			}
		}
		return model.ChangeAdded, ActionAdopt, "", "A new rule is added."
	case RuleRemoved:
		return model.ChangeRetired, ActionRetired, string(r.ReplacedBy), "A rule is gone from this release."
	case RuleRenumbered:
		return model.ChangeChanged, ActionRenumbered, string(r.Was), "A rule has a new number; the old one still finds it."
	case RuleRetired:
		return model.ChangeRetired, ActionRetired, string(r.ReplacedBy), "A rule is retired."
	case RuleRestored:
		return model.ChangeRestored, ActionRestored, "", "A retired rule applies again."
	case RuleReplaced:
		return model.ChangeReplaced, ActionReplaced, string(r.ReplacedBy), "A rule is replaced by another."
	case RuleStatus:
		return b.statusChange(r)
	case RuleStrength:
		wasN, _ := rank(r.WasStrength)
		nowN, ok := rank(r.Strength)
		if !ok || nowN < wasN {
			return model.ChangeWeakened, ActionReview, "", "A rule asks for less than it did."
		}
		return model.ChangeTightened, ActionRecheck, "", "A rule asks for more than it did."
	case RuleLevel:
		if r.Level.Rank() < r.WasLevel.Rank() {
			return model.ChangeWeakened, ActionReview, "", "A rule is quieter than it was."
		}
		return model.ChangeTightened, ActionRecheck, "", "A rule is louder than it was."
	case RuleScope:
		return model.ChangeChanged, ActionRecheck, "", "The code a rule applies to has changed."
	case RuleStatement:
		return model.ChangeChanged, ActionRecheck, "", "A rule's statement is reworded."
	case RuleExplanation:
		return model.ChangeChanged, ActionNone, "", "A rule's explanation is reworded."
	case RuleRemedy:
		return model.ChangeChanged, ActionNone, "", "A rule names another fix."
	}
	return model.ChangeChanged, ActionRecheck, "", "A rule has changed."
}

// statusChange is a step among proposed, trial and active. A rule that comes
// to trial ships its binding as a warning, and where the tool has no warning
// level the action says it fails as an error (S53).
func (b *builder) statusChange(r RuleDiff) (model.ChangeKind, Action, string, string) {
	order := []model.Status{model.Proposed, model.Trial, model.Active}
	was, now := slices.Index(order, r.WasStatus), slices.Index(order, r.Status)
	switch {
	case r.Status == model.Trial && anyOf(b.in.NoWarning, r.Tools):
		return model.ChangeChanged, ActionTrialNoWarning, "", "A rule is on trial, and it fails as an error for a tool with no warning."
	case r.Status == model.Trial && b.trialInAnError(r.ID):
		return model.ChangeTightened, ActionTrialShared, "", sharedTrial
	case r.Status == model.Trial:
		kind := model.ChangeTightened
		if was > now {
			kind = model.ChangeWeakened
		}
		if anyOf(b.in.NoPlugin, r.Tools) {
			return kind, ActionTrialUnknown, "", "A rule is on trial, and this release has no plugin for one of its tools."
		}
		return kind, ActionTrial, "", "A rule is on trial and shows as a warning."
	case now < was:
		return model.ChangeWeakened, ActionReview, "", "A rule is enforced less than it was."
	}
	return model.ChangeTightened, ActionRecheck, "", "A rule is enforced more than it was."
}

// anyOf says is holds of one of tools. A nil is holds of none.
func anyOf(is func(tool string) bool, tools []string) bool {
	return is != nil && slices.ContainsFunc(tools, is)
}

const sharedTrial = "A rule is on trial, and it fails as an error: a rule in force holds its entry."

// trialInAnError says a binding of the rule stands in an entry that a rule in
// force holds at error.
func (b *builder) trialInAnError(id model.RuleID) bool {
	for _, r := range b.in.Book.Rules {
		if r.ID != id {
			continue
		}
		for _, bd := range r.Bindings {
			if bd.Rung < model.MaxRung && b.inAnError(BoundEntry{Tool: bd.Tool, Target: bd.Target, Key: bd.Key}) {
				return true
			}
		}
	}
	return false
}

// inAnError says a rule in force of this release holds e at error.
func (b *builder) inAnError(e BoundEntry) bool { return inAnError(b.in.Book, e) }

// inAnError says a rule in force of book holds e at error. The entry of a tool whose
// presets are written by hand is its target's too.
func inAnError(book model.Book, e BoundEntry) bool {
	byTarget := slices.Contains(book.Identity.HandWrittenPresets, e.Tool)
	for _, r := range book.Rules {
		if r.Status != model.Active {
			continue
		}
		for _, o := range r.Bindings {
			if o.Rung < model.MaxRung && o.Severity == model.SeverityError && o.Tool == e.Tool && o.Key == e.Key && (!byTarget || o.Target == e.Target) {
				return true
			}
		}
	}
	return false
}

// bindingChange is the kind, action and sentence of one binding's change.
func (b *builder) bindingChange(r RuleDiff, bd BindingDiff) (model.ChangeKind, Action, string) {
	trial := r.Status == model.Trial
	trialNoWarn := trial && anyOf(b.in.NoWarning, []string{bd.Entry.Tool})
	switch bd.Change {
	case BindingAdded:
		if trialNoWarn {
			return model.ChangeAdded, ActionTrialNoWarning, "A rule gains a check, and it fails as an error for a tool with no warning."
		}
		if r.Status == model.Trial && b.inAnError(bd.Entry) {
			return model.ChangeAdded, ActionTrialShared, "A rule on trial gains a check, and it fails as an error: a rule in force holds its entry."
		}
		if trial && anyOf(b.in.NoPlugin, []string{bd.Entry.Tool}) {
			return model.ChangeAdded, ActionTrialUnknown, "A rule gains a check, and this release has no plugin for its tool."
		}
		return model.ChangeAdded, ActionRecheck, "A rule gains a check."
	case BindingRemoved:
		return model.ChangeWeakened, ActionReview, "A rule loses a check."
	case BindingTightened:
		if bd.Shared {
			return model.ChangeTightened, ActionTrialShared, "A rule on trial fails as an error now: a rule in force holds its entry."
		}
		if bd.LostWarning {
			return model.ChangeTightened, ActionTrialNoWarning, "A rule is on trial, and its tool has no warning level now, so it fails as an error."
		}
		return model.ChangeTightened, ActionRecheck, "A check is stricter."
	case BindingLoosened:
		return model.ChangeWeakened, ActionReview, "A check is looser."
	case BindingCannotCompare:
		return model.ChangeWeakened, ActionReview, "A check changed, and gragas can't tell whether it is stricter or looser."
	case BindingMoved:
		return model.ChangeChanged, ActionRecheck, "A check moves to another entry of the same tool."
	case BindingRemedy:
		return model.ChangeChanged, ActionNone, "A check names another fix."
	}
	return model.ChangeChanged, ActionRecheck, "A check has changed."
}

func (b *builder) preset(p PresetDiff) {
	e := p.Entry
	entity := fmt.Sprintf("preset: %s %s %s", e.Tool, e.Target, e.Key)
	if p.Change == PresetRemoved {
		b.add(entity, model.ChangeWeakened, ActionPresetRemoved, "", "", "The preset drops an entry.")
		return
	}
	b.add(entity, model.ChangeAdded, ActionPresetAdded, "", "", "The preset gains an entry.")
}

// checkers adds the checker-code changes, each its own action (S11): one
// added, one whose digest differs, one removed. A change the review has not
// seen is the consumer's to accept, so none is folded into another entry.
func (b *builder) checkers() {
	was := map[string]model.CheckerRecord{}
	for _, c := range b.in.Was {
		was[c.Name] = c
	}
	now := map[string]model.CheckerRecord{}
	for _, c := range b.in.Now {
		now[c.Name] = c
	}
	names := make([]string, 0, len(was)+len(now))
	for n := range was {
		names = append(names, n)
	}
	for n := range now {
		if _, ok := was[n]; !ok {
			names = append(names, n)
		}
	}
	slices.SortFunc(names, canon.Compare)
	for _, n := range names {
		w, hadIt := was[n]
		c, has := now[n]
		entity := "checker code: " + n
		switch {
		case !hadIt:
			b.add(entity, model.ChangeAdded, ActionCheckerCode, "", "", "A checker is added.")
		case !has:
			b.add(entity, model.ChangeRetired, ActionCheckerCode, "", "", "A checker is removed.")
		case w.Digest != c.Digest:
			b.add(entity, model.ChangeChanged, ActionCheckerCode, "", "", "A checker's code has changed.")
		}
	}
}

// proposedNote is the release note the plan proposes from the bump.
func proposedNote(b Bumped, entries int) string {
	switch {
	case entries == 0:
		return "This release changes nothing a project sees."
	case b.Level == LevelMajor:
		return "This release can make a project that passed fail; read the entries marked with a consumer action before you upgrade."
	case b.Level == LevelMinor:
		return "This release adds rules and checks and holds some more strictly."
	}
	return "This release rewords explanations and fixes; nothing you pass today fails."
}

// WordsDigest is the digest of the words the yes fixes into the plan: the
// note and each entry's entity, kind and sentence, in the entries' order. It
// is of canon's form of them, each word its own string, so a sentence that
// holds a newline cannot shift into the next entry's words.
func WordsDigest(r model.ChangelogRelease) (string, error) {
	entries := make(canon.Array, 0, len(r.Entries))
	for _, e := range r.Entries {
		entries = append(entries, canon.Object{
			"entity":   canon.String(e.Entity),
			"change":   canon.String(string(e.Change)),
			"sentence": canon.String(e.Sentence),
		})
	}
	d, err := canon.DigestOf(canon.Object{"note": canon.String(r.Note), "entries": entries})
	if err != nil {
		return "", fmt.Errorf("the words of release %s have no digest: %w", r.Version, err)
	}
	return d.String(), nil
}
