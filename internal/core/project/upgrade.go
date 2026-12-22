package project

// gragas upgrade's plan (spec 15.3, S43, S71): what moving a project's lock
// from the release it holds to the release chosen changes, and the pin with it
// where the pin names another. What a release's changelog and its checker code
// say is display only, so the plan shows them and they decide nothing; a
// changelog's versions decide which of its entries are shown (ActionLines), and
// that alone. What decides is the two releases' own rules: a waiver is redundant
// only when the rule it waives is retired, replaced or gone in the release
// moved to.

import (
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
	UpgradePlaced  = "Files the release places"
	UpgradeCode    = "Checker-code changes"
)

// UpgradeInput is what an upgrade's plan is made of: the rulebook, the
// lock's release From and the release To it moves to, a newer one; how To was
// chosen, and what else moves with it; each release's rules and checker code;
// the project's waivers; and what the source's withdrawn list says of To.
type UpgradeInput struct {
	Rulebook, From, To string
	Old, New           []model.Rule
	OldCode, NewCode   []CheckerCode
	Waivers            []model.Waiver
	// Changelog is the changelog of release To, nil when it ships none.
	Changelog *model.Changelog
	// Withdrawn is what the withdrawn list says of To, in the plan's words.
	Withdrawn string
	// Chosen is how To was chosen, in the plan's words after "release <To>
	// is the target: ".
	Chosen string
	// Pin is the pin's own move, nil when the pin names To already.
	Pin *PinMove
	// Newer is the newest release the source lists that is not withdrawn,
	// when it is newer than To, "" when none is.
	Newer string
	// Placed is what becomes of the files the releases place in the project.
	Placed Placing
	// Files are the project's files the yes writes, beside the pin's.
	Files UpgradeFiles
	// Ignore is the change that writes the .gitignore of the state file, nil
	// when the upgrade does not write it.
	Ignore *model.Change
}

// UpgradeFiles are the paths of the project's files an upgrade writes: the
// waivers file, written only when the move changes a waiver, the state file,
// "" when it is left as it is, the lock, and the history the yes is a line of.
type UpgradeFiles struct{ Waivers, State, Lock, History string }

// PinMove is the pin's move with an upgrade to a release it does not name yet:
// the pin's file, the release and the content hash it holds, and the hash of
// the new release. The project holds no record of that release, so the hash is
// the one its source gives, or the one given on the command, as By says.
type PinMove struct{ File, From, FromHash, Hash, By string }

// Who gave the hash of a release the project holds no record of.
const (
	BySource  = "the source"
	ByCommand = "the command"
)

// CheckerCode is one checker-code artifact a release ships, by name,
// publisher and digest. Display only.
type CheckerCode struct{ Name, Publisher, Digest string }

// PlanUpgrade is the plan of in: the lock moving from From to To, how To was
// chosen and the pin's own move, a newer release the source lists, the rules
// that change between them, the consumer actions To's changelog names for
// the releases after From, what becomes of each file the releases place in the
// project, the waivers the move makes redundant or re-keys, and the checker
// code that changes. What is written where names each file in the order it is
// written, the line of the yes last.
func PlanUpgrade(in UpgradeInput) (model.Delta, []model.Section) {
	delta := model.Delta{Changes: []model.Change{{Entity: "lock", Field: "release", Before: in.From, After: in.To}}}
	changes := []string{"the lock moves from release " + in.From + " to " + in.To + " of " + in.Rulebook + ": " + step(in.From, in.To)}
	if in.Chosen != "" {
		changes = append(changes, "release "+in.To+" is the target: "+in.Chosen)
	}
	if m := in.Pin; m != nil {
		delta.Changes = append(delta.Changes, model.Change{Entity: "pin", Field: "version", Before: m.From, After: in.To},
			model.Change{Entity: "pin", Field: "content_hash", Before: m.FromHash, After: m.Hash})
		changes = append(changes, m.File+" moves from release "+m.From+" to "+in.To+", held to content_hash "+m.Hash+
			", which "+m.By+" gives: the project holds no record of this release")
	}
	if in.Withdrawn != "" {
		changes = append(changes, in.Withdrawn)
	}
	if in.Newer != "" {
		changes = append(changes, NewerLine(in.Newer, in.To))
	}
	changes = append(changes, ruleChanges(in)...)
	out := []model.Section{{Title: UpgradeChanges, Lines: changes}}
	if lines := in.actions(); len(lines) > 0 {
		out = append(out, model.Section{Title: UpgradeActions, Lines: lines})
	}
	moves := WaiverMoves(in)
	out = append(out, model.Section{Title: UpgradeWritten, Lines: writtenLines(in, moves)})
	if len(moves) > 0 {
		lines := make([]string, 0, len(moves))
		for _, m := range moves {
			lines = append(lines, m.line())
			delta.Changes = append(delta.Changes, m.change())
		}
		out = append(out, model.Section{Title: UpgradeRekeyed, Lines: lines})
	}
	if len(in.Placed.Lines) > 0 {
		delta.Changes = append(delta.Changes, in.Placed.Changes...)
		out = append(out, model.Section{Title: UpgradePlaced, Lines: in.Placed.Lines})
	}
	if lines := codeChanges(in.OldCode, in.NewCode); len(lines) > 0 {
		out = append(out, model.Section{Title: UpgradeCode, Lines: lines})
	}
	if in.Ignore != nil {
		delta.Changes = append(delta.Changes, *in.Ignore)
	}
	return delta, out
}

// writtenLines are the files the move writes, in the order they are written,
// and what each holds then.
func writtenLines(in UpgradeInput, moves []WaiverMove) []string {
	var out []string
	if c := in.Ignore; c != nil {
		out = append(out, strings.TrimPrefix(c.Entity, "file:")+": "+c.After)
	}
	if len(moves) > 0 {
		closed := 0
		for _, m := range moves {
			if m.To == "" {
				closed++
			}
		}
		out = append(out, in.Files.Waivers+": "+model.Plural(len(moves)-closed, "waiver")+" re-keyed, and "+
			model.Plural(closed, "redundant waiver")+" kept and marked closed")
	}
	if in.Files.State != "" {
		out = append(out, in.Files.State+": what the source withdraws, as read today")
	}
	if in.Pin != nil {
		out = append(out, in.Pin.File+": release "+in.To+" and its content_hash")
	}
	if n := len(in.Placed.Targets); n > 0 {
		out = append(out, model.Plural(n, "placed file")+", each named below")
	}
	return append(out, in.Files.Lock+": release "+in.To+", its commit, its fingerprint and the digest of each of its files",
		in.Files.History+": one line for this yes")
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

// ruleChanges are the rules the move changes, read from the two releases'
// own rules: each rule of To added, re-keyed, retired, replaced or with a new
// status or strength, in To's order, then each rule of From that To holds by
// no id and no alias.
func ruleChanges(in UpgradeInput) []string {
	old, now := indexRules(in.Old), indexRules(in.New)
	var out []string
	for _, r := range in.New {
		was := old.byID[r.ID]
		if was == nil {
			for _, a := range r.Aliases {
				if w := old.byID[a]; w != nil {
					was = w
					out = append(out, "rule "+string(a)+": re-keyed as "+string(r.ID))
					break
				}
			}
		}
		switch {
		case was == nil:
			out = append(out, "rule "+string(r.ID)+": added")
			continue
		case was.Status != model.Retired && r.Status == model.Retired && r.ReplacedBy != "":
			out = append(out, "rule "+string(r.ID)+": replaced by "+string(r.ReplacedBy))
		case was.Status != r.Status:
			out = append(out, "rule "+string(r.ID)+": "+string(was.Status)+" to "+string(r.Status))
		}
		if was.Strength != r.Strength {
			out = append(out, "rule "+string(r.ID)+": "+string(was.Strength)+" to "+string(r.Strength))
		}
	}
	for _, r := range in.Old {
		if now.find(r.ID) == nil {
			out = append(out, "rule "+string(r.ID)+": gone from "+in.To)
		}
	}
	return out
}

// WaiverMove is what an upgrade makes of one open waiver: re-keyed to the id
// To its rule has in the release moved to, or, when To is "", redundant and
// closed, since that release holds no such rule to waive. Why says it in the
// plan's words.
type WaiverMove struct {
	Waiver model.Waiver
	To     model.RuleID
	Why    string
}

// line is m as the plan says it.
func (m WaiverMove) line() string {
	what := "re-keyed: "
	if m.To == "" {
		what = "redundant, and closed: "
	}
	return "waiver " + m.Waiver.ID + " of " + m.Waiver.Rule + " for " + m.Waiver.Path + ": " + what + m.Why
}

// change is m in the plan's delta.
func (m WaiverMove) change() model.Change {
	c := model.Change{Entity: "waiver:" + m.Waiver.ID, Field: "rule", Before: m.Waiver.Rule, After: string(m.To)}
	if m.To == "" {
		c.Field, c.Before, c.After = "state", string(m.Waiver.State), string(model.WaiverClosed)
	}
	return c
}

// WaiverMoves are the open waivers the move makes redundant or re-keys
// (S71): the rule a waiver names, by id or alias, live in From and retired,
// replaced or gone in To makes it redundant; one To holds under another id
// re-keys it. A waiver closed, or of a rule From does not hold or holds
// retired, is not the move's to judge.
func WaiverMoves(in UpgradeInput) []WaiverMove {
	old, now := indexRules(in.Old), indexRules(in.New)
	var out []WaiverMove
	for _, w := range in.Waivers {
		was := old.find(model.RuleID(w.Rule))
		if w.State == model.WaiverClosed || was == nil || was.Status == model.Retired {
			continue
		}
		id := string(was.ID)
		r := now.find(was.ID)
		switch {
		case r == nil:
			out = append(out, WaiverMove{Waiver: w, Why: id + " is gone from " + in.To})
		case r.Status == model.Retired && r.ReplacedBy != "":
			out = append(out, WaiverMove{Waiver: w, Why: id + " is replaced by " + string(r.ReplacedBy) + " in " + in.To})
		case r.Status == model.Retired:
			out = append(out, WaiverMove{Waiver: w, Why: id + " is retired in " + in.To})
		case r.ID != was.ID:
			out = append(out, WaiverMove{Waiver: w, To: r.ID, Why: id + " is " + string(r.ID) + " in " + in.To})
		}
	}
	return out
}

// MovedWaivers is w with moves made: a waiver re-keyed names its rule's new
// id, and a redundant one stays, closed by whom and on the day by says.
func MovedWaivers(w model.Waivers, moves []WaiverMove, by model.Stamp) model.Waivers {
	out := model.Waivers{Format: WaiversFormat, Waivers: slices.Clone(w.Waivers)}
	for _, m := range moves {
		i := slices.IndexFunc(out.Waivers, func(x model.Waiver) bool { return x.ID == m.Waiver.ID })
		if i < 0 {
			continue
		}
		if m.To != "" {
			out.Waivers[i].Rule = string(m.To)
			continue
		}
		out.Waivers[i].State = model.WaiverClosed
		out.Waivers[i].Closed = &model.WaiverClosing{Stamp: by, Why: model.ClosedRedundant}
	}
	return out
}

// codeChanges are the checker code added, changed or removed between the
// two releases, by name: a new digest or publisher is a change. Display only.
func codeChanges(old, now []CheckerCode) []string {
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
			out = append(out, "checker code "+c.Name+": added, by "+c.Publisher+", digest "+c.Digest)
		case w.Publisher != c.Publisher:
			out = append(out, "checker code "+c.Name+": publisher "+w.Publisher+" to "+c.Publisher+", digest "+w.Digest+" to "+c.Digest)
		case w.Digest != c.Digest:
			out = append(out, "checker code "+c.Name+" by "+c.Publisher+": digest "+w.Digest+" to "+c.Digest)
		}
	}
	for _, c := range old {
		if _, ok := had[c.Name]; ok {
			out = append(out, "checker code "+c.Name+" by "+c.Publisher+": removed")
		}
	}
	return out
}
