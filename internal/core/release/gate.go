package release

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// GateIn is what the rulebook's gate judges. The caller reads every part of
// it, through History and the Tree, and makes the replay: Gate reads no port
// and no clock, so the same input gives the same findings (arch.ports.1).
type GateIn struct {
	// Book is the rulebook as it is now, and History its history.jsonl.
	Book    model.Book
	History []byte
	// HistoryFile is the path of history.jsonl below the root, for findings.
	HistoryFile string
	// Base is the rulebook at the merge base and BaseHistory its
	// history.jsonl. NoBase says the merge base holds no rulebook: the
	// branch made it, and every entry is the branch's own.
	Base        model.Book
	BaseHistory []byte
	NoBase      bool
	// Beside are the files the branch changes since the merge base beside the
	// rulebook's identity, decisions.jsonl and history.jsonl, by path.
	Beside []string
	// Kept is history.jsonl of a merge base whose book is not compared with
	// HEAD's: each of its lines is still held.
	Kept []byte
	// Tables says both books are kept as tables, so the rules are held to the
	// history.
	Tables bool
	// WithdrawnList is withdrawn.yaml at HEAD, nil when there is none.
	WithdrawnList []byte
	// TipRef is the base ref, and TipHistory history.jsonl at its tip, where
	// the rulebook stands now: a base whose history began again at a restart
	// since the merge base holds the branch to the restart.
	TipRef     string
	TipHistory []byte
	// Said is a kept command as a fix tells a person to type it, or the words
	// that stand for one that is not shown; nil says each as it is kept.
	Said func(command string) string
	// Say is a file's free text as a finding may say it, asked of the whole
	// text; nil says it as it stands.
	Say func(text string) string
	// Releases are the rulebook's releases, each with the digests of the
	// entries its history.jsonl holds.
	Releases []Release
	// Now is the day of the run, which the trial window's days are counted to;
	// the zero time shows no trial younger than they are.
	Now time.Time
	// Gone says where a rulebook.yaml is missing or doubled although the
	// merge base holds one, as "HEAD holds none"; "" when it is not. Gate
	// then judges nothing else: there is no one rulebook to hold.
	Gone string
	// GoneFile is the rulebook.yaml the merge base holds, for that finding.
	GoneFile string
	// Link are the enforcement link's findings of the working folder, each
	// of a kind of model.LinkKinds. The caller has the link make them;
	// lifecycle only lists them, in their kinds' place.
	Link []model.GateFinding
}

// text is s as Say gives it.
func (in GateIn) text(s string) string {
	if in.Say == nil {
		return s
	}
	return in.Say(s)
}

// Release is one release of the rulebook and the entries it shipped with.
type Release struct {
	// Name is the release's tag.
	Name string
	// Entries are the digests of the entries of history.jsonl at the tag.
	Entries []model.Digest
}

// Gate is the rulebook's gate over history (A38, S14, S64): every line of
// the merge base's history.jsonl stays where it was byte for byte; the
// chain now has no broken link, no gap and no line it cannot read; no
// lifecycle change is made on two branches since the merge base, and no
// lifecycle field is moved two ways on them; every
// rule added or gone, every field of a rule the history holds and every
// release of the withdrawn list is as the entries leave it; a parent
// or import pin changes only with its upgrade entry; and no rule stays on
// trial past its window (TrialPassed). The findings are in the order
// of model.GateKinds, and of one kind in the order they are found.
func Gate(in GateIn) []model.GateFinding {
	if in.Gone != "" {
		return []model.GateFinding{gateFinding(model.GateBook, in.GoneFile, 0, "rulebook",
			in.Gone+", where the merge base holds one ("+in.GoneFile+"): the gate holds the history of that one rulebook",
			"put back the one rulebook.yaml the merge base holds, and remove any other")}
	}
	now := ReadFile(in.History)
	since := entriesSince(in, now)
	var out []model.GateFinding
	if f, ok := restartedSince(in, now, since); ok {
		// the restart explains each line the branch keeps that the base no
		// longer has: it is the one finding of the history's lines. The
		// branch's own entries are still judged for a change made twice.
		out = append(out, f)
	} else {
		out = append(rewritten(in, now), chainFindings(in.HistoryFile, now)...)
	}
	out = append(out, twice(in.HistoryFile, now, since)...)
	out = append(out, diverged(in.HistoryFile, now, since)...)
	out = append(out, unaccounted(in, now, since)...)
	out = append(out, withdrawnHeld(in, now)...)
	out = append(out, pins(in, since)...)
	out = append(out, governance(in, now, since)...)
	out = append(out, trials(in, now, since)...)
	for _, f := range in.Link {
		if slices.Contains(model.LinkKinds(), f.Kind) {
			out = append(out, f)
		}
	}
	order := model.GateKinds()
	slices.SortStableFunc(out, func(a, b model.GateFinding) int {
		return cmp.Compare(slices.Index(order, a.Kind), slices.Index(order, b.Kind))
	})
	return out
}

// rewritten lists each line of the merge base's history.jsonl that is not
// the same line, at the same place, now (store.state-files.5). git merges
// history.jsonl by putting the lines of both sides after the lines they
// share, so the merge base's lines are always the first ones. A history that
// begins again at a restart of the merge base's keeps none of its lines, and
// is held to the restart naming the merge base's last entry.
func rewritten(in GateIn, c Chain) []model.GateFinding {
	if in.NoBase {
		return lost(in)
	}
	base, at := split(in.BaseHistory)
	now, _ := split(in.History)
	if r, ok := c.Restart(); ok && (len(base) == 0 || len(now) == 0 || !bytes.Equal(now[0], base[0])) {
		return restartOfBase(in, r)
	}
	var out []model.GateFinding
	for i, line := range base {
		if i < len(now) && bytes.Equal(now[i], line) {
			continue
		}
		what := "removed or rewritten"
		if slices.ContainsFunc(now, func(l []byte) bool { return bytes.Equal(l, line) }) {
			what = "moved"
		}
		out = append(out, gateFinding(model.GateRewritten, in.HistoryFile, at[i], "history:"+in.HistoryFile,
			fmt.Sprintf("line %d of %s at the merge base is %s: every line the merge base holds stays as it is", at[i], in.HistoryFile, what),
			"put back the merge base's lines as they are: history.jsonl only grows"))
	}
	return out
}

// lost lists each line of Kept that history.jsonl holds nowhere. It asks
// whether a line is there and not how often, so a repair may drop one of two
// that a union merge doubled.
func lost(in GateIn) []model.GateFinding {
	base, at := split(in.Kept)
	now, _ := split(in.History)
	held := map[string]bool{}
	for _, line := range now {
		held[string(line)] = true
	}
	var out []model.GateFinding
	for i, line := range base {
		if held[string(line)] {
			continue
		}
		out = append(out, gateFinding(model.GateRewritten, in.HistoryFile, at[i], "history:"+in.HistoryFile,
			fmt.Sprintf("line %d of %s at the merge base is removed or rewritten: every line the merge base holds stays", at[i], in.HistoryFile),
			"put back the merge base's lines as they are: history.jsonl only grows"))
	}
	return out
}

// chainFindings are the chain's broken links and gaps, and each line it
// skipped.
func chainFindings(file string, c Chain) []model.GateFinding {
	var out []model.GateFinding
	for _, f := range c.Findings {
		kind, fix := model.GateBroken, "put back the line that was rewritten or removed; its digest is the one named"
		if f.Kind == Gap {
			kind, fix = model.GateGap, "put back the entries the numbers were taken by"
		}
		out = append(out, gateFinding(kind, file, f.Line, fmt.Sprintf("history:%s#%d", file, f.Number), f.Msg, fix))
	}
	for _, s := range c.Skipped {
		out = append(out, gateFinding(model.GateUnreadable, file, s.Line, "history:"+file,
			fmt.Sprintf("line %d of %s is not an entry, so it is skipped: %s", s.Line, file, s.Why),
			"put back the line as the command wrote it"))
	}
	return out
}

// change is what one entry does to an entity, as two entries are compared to
// find one change made twice: the entity, and the fields before and after.
// The command is no part of it: a promote and an undo that each move a rule
// from proposed to active make one change.
type change struct {
	entity        string
	before, after model.Lifecycle
}

// twice lists each change two entries since the merge base both make when
// neither is on the other's chain: the same field from the same value to the
// same value, by any command, one on each side of a merge, such as one rule
// promoted on both (A38). On one branch the same change can come twice
// in turn (retire, restore, retire), and then the later entry's chain reaches
// the earlier one, which is no finding. Only a change to an entity that was
// there is compared: two entries that each make a new entity under one key are
// an id clash, which validate lists and rule renumber settles. An entry
// whose before and after are alike moves no field, so it is never compared.
func twice(file string, now Chain, since []HistoryEntry) []model.GateFinding {
	l := linksOf(now)
	order, seen := changesOf(since)
	var out []model.GateFinding
	for _, c := range order {
		es := seen[c]
		for i, a := range es {
			for _, b := range es[i+1:] {
				if l.reaches(a, b.Digest) || l.reaches(b, a.Digest) {
					continue
				}
				out = append(out, gateFinding(model.GateTwice, file, b.Line, c.entity,
					fmt.Sprintf("%s is changed twice since the merge base, on two branches: the %s entry %d (line %d) and the %s entry %d (line %d) each make %s, and the history then records one change twice",
						c.entity, a.Kind, a.Number, a.Line, b.Kind, b.Number, b.Line, fieldsChange(c.before, c.after)),
					"abort the merge, drop one side's commit that makes the change, then merge again: the other side's entry stands"))
			}
		}
	}
	return out
}

// links is each entry of a chain by its digest, to walk its previous links.
type links map[model.Digest]HistoryEntry

func linksOf(now Chain) links {
	l := make(links, len(now.Entries))
	for _, e := range now.Entries {
		l[e.Digest] = e
	}
	return l
}

// reaches says the chain from e, through each entry's previous, comes to the
// entry whose digest is d. A chain is walked at most once round the file, so
// a loop a damaged line makes ends.
func (l links) reaches(e HistoryEntry, d model.Digest) bool {
	for range len(l) {
		p, ok := l[e.Previous]
		if !ok {
			return false
		}
		if p.Digest == d {
			return true
		}
		e = p
	}
	return false
}

// changesOf groups the entries since the merge base that change an entity
// by the change they make, in the order each change first comes. An entry
// with no before makes an entity, so it is no change of one.
func changesOf(since []HistoryEntry) ([]change, map[change][]HistoryEntry) {
	seen := map[change][]HistoryEntry{}
	var order []change
	for _, e := range since {
		if e.Before == nil || *e.Before == e.After {
			// an entry that moves no lifecycle field (bind, rebind, unbind,
			// rule pair) is no change twice: the binding or pair it records
			// is held in the book, key by key, by the merge's three-way rule
			continue
		}
		c := change{entity: e.Entity, before: *e.Before, after: e.After}
		if _, ok := seen[c]; !ok {
			order = append(order, c)
		}
		seen[c] = append(seen[c], e)
	}
	return order, seen
}

// fieldsChange says how a change moves the lifecycle fields that differ, as
// "status proposed to active".
func fieldsChange(before, after model.Lifecycle) string {
	var parts []string
	for _, f := range fieldMoves(before, after) {
		if f.was != f.is {
			parts = append(parts, fmt.Sprintf("%s %s to %s", f.name, orNone(f.was), orNone(f.is)))
		}
	}
	if len(parts) == 0 {
		return "no field change"
	}
	return strings.Join(parts, ", ")
}

// fieldMove is one lifecycle field before a change and after it, by the
// field's name in history.jsonl.
type fieldMove struct{ name, was, is string }

// fieldMoves are every lifecycle field of a change, moved or not, always in
// one order, so two changes are compared field by field.
func fieldMoves(before, after model.Lifecycle) []fieldMove {
	return []fieldMove{
		{"status", string(before.Status), string(after.Status)},
		{"owner", before.Owner, after.Owner},
		{"review_by", before.ReviewBy, after.ReviewBy},
		{"zero_by", before.ZeroBy, after.ZeroBy},
		{"replaced_by", string(before.ReplacedBy), string(after.ReplacedBy)},
		{"literal", before.Literal, after.Literal},
	}
}

// entriesSince are the entries now holds that the merge base does not: the
// branch's own.
func entriesSince(in GateIn, now Chain) []HistoryEntry {
	if in.NoBase {
		return now.Entries
	}
	had := map[model.Digest]bool{}
	for _, e := range ReadFile(in.BaseHistory).Entries {
		had[e.Digest] = true
	}
	var out []HistoryEntry
	for _, e := range now.Entries {
		if !had[e.Digest] {
			out = append(out, e)
		}
	}
	return out
}

// pin is one pin as the gate compares it: a parent or an import, by the
// rulebook it names. Its text is compared as it is, and said only when hidden
// is false: a pin with an address that is not shown (model.SecretFault) still
// counts as changed when that part alone changed.
type pin struct {
	entity, text string
	hidden       bool
}

// shown is the pin's entity as a finding says it: its role alone when the name
// is an address that is not shown.
func (p pin) shown() string {
	role, name, _ := strings.Cut(p.entity, ":")
	if model.SecretFault(name) != "" {
		return role
	}
	return p.entity
}

// pinsOf are the pins of an identity, by entity: parent:<rulebook> and
// import:<rulebook>.
func pinsOf(id model.RulebookIdentity) map[string]pin {
	out := map[string]pin{}
	put := func(role, rulebook, source, text string) {
		hidden := model.SecretFault(rulebook) != "" || model.SecretFault(source) != ""
		out[role+rulebook] = pin{entity: role + rulebook, text: text, hidden: hidden}
	}
	if e := id.Extends; e != nil {
		put("parent:", e.Rulebook, e.Source, fmt.Sprintf("%s %s from %q, hash %q", e.Rulebook, e.Version, e.Source, e.ContentHash))
	}
	for _, i := range id.Imports {
		put("import:", i.Rulebook, i.Source, fmt.Sprintf("%s %s from %q, hash %q, parts %s", i.Rulebook, i.Version, i.Source, i.ContentHash, strings.Join(i.Parts, ",")))
	}
	return out
}

// pins lists each parent or import pin that changed, came or went since the
// merge base with no upgrade entry of its own. A rulebook the branch made
// takes its pins with its init entries. The upstream pins are bindings,
// which the lifecycle check holds.
func pins(in GateIn, since []HistoryEntry) []model.GateFinding {
	before, after := pinsOf(in.Base.Identity), pinsOf(in.Book.Identity)
	var changed []pin
	for k, v := range after {
		if before[k] != v {
			changed = append(changed, v)
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			changed = append(changed, pin{entity: k})
		}
	}
	slices.SortFunc(changed, func(a, b pin) int { return cmp.Compare(a.entity, b.entity) })
	var out []model.GateFinding
	for _, p := range changed {
		if recordsPin(since, p.entity, in.NoBase) {
			continue
		}
		was := before[p.entity]
		said := fmt.Sprintf("the pin %s is %s since the merge base (it was %s), with no upgrade entry", p.entity, orNone(p.text), orNone(was.text))
		if p.hidden || was.hidden {
			said = "the pin " + p.shown() + " changed since the merge base, with no upgrade entry; its address holds what only a secret would, so it is not shown"
		}
		out = append(out, gateFinding(model.GatePin, "rulebook.yaml", 0, p.shown(), said,
			"put the pin back: no command moves a rulebook's own pins yet"))
	}
	return out
}

// recordsPin says an entry since the merge base records the pin: its
// upgrade entry, or for a rulebook the branch made, an init entry.
func recordsPin(since []HistoryEntry, entity string, noBase bool) bool {
	return slices.ContainsFunc(since, func(e HistoryEntry) bool {
		return (e.Kind == "upgrade" && e.Entity == entity) || (noBase && e.Kind == "init")
	})
}

// GovernanceEntity begins the entity of the history entry that records a
// change of one field of the governance; the field's name follows.
const GovernanceEntity = "governance:"

// governance lists each field of the governance that changed since the
// merge base with no entry that records it. The identity is a part the gate
// reads, and decision govern writes a field with its entry, so a change with
// none is one made by hand. A rulebook the branch made has no governance
// before it.
func governance(in GateIn, now Chain, since []HistoryEntry) []model.GateFinding {
	if in.NoBase {
		return nil
	}
	before, after := GovernanceFields(in.Base.Identity.Governance), GovernanceFields(in.Book.Identity.Governance)
	l := linksOf(now)
	var out []model.GateFinding
	for i, b := range before {
		a := after[i]
		lasts := lastMoves(l, since, b.Name)
		if other, ok := movedTwoWays(lasts, b.Name); ok {
			out = append(out, gateFinding(model.GateDiverged, in.HistoryFile, other.Line, GovernanceEntity+b.Name,
				fmt.Sprintf("governance.%s is moved two ways since the merge base, on two branches: entry %d (line %d) and entry %d (line %d) leave different values, and the history does not say which of the two holds",
					b.Name, lasts[0].Number, lasts[0].Line, other.Number, other.Line),
				divergedFix))
			continue
		}
		// a field no entry moved and no person changed has nothing to record
		if len(lasts) == 0 && a.Value == b.Value || governed(in, lasts, b.Name, a.Value) {
			if len(in.Beside) > 0 && loosenedGuard(b.Name, b.Value, a.Value) {
				out = append(out, gateFinding(model.GateLoosened, "rulebook.yaml", 0, "governance."+b.Name,
					fmt.Sprintf("governance.%s is loosened since the merge base (from %s to %s) on a branch that changes other files too (%d, the first %s), which the loosened guard would then judge",
						b.Name, orNone(b.Value), orNone(a.Value), len(in.Beside), in.text(in.Beside[0])),
					"bring the change of governance."+b.Name+" in a pull request of its own first, with what gragas decision new and gragas decision govern write and no other file"))
			}
			continue
		}
		msg := fmt.Sprintf("governance.%s is %s since the merge base (it was %s), and no entry of history.jsonl records the change on a decision the rulebook holds", b.Name, orNone(a.Value), orNone(b.Value))
		fix := "put governance." + b.Name + " back as the merge base has it, then change it with gragas decision govern"
		if a.Value == b.Value {
			msg = fmt.Sprintf("governance.%s is %s, as at the merge base, but the last entry of history.jsonl since then does not record that value on a decision the rulebook holds", b.Name, orNone(a.Value))
			fix = "change governance." + b.Name + " to another value with gragas decision govern, then back with it"
		}
		out = append(out, gateFinding(model.GateGovernance, "rulebook.yaml", 0, "governance."+b.Name, msg, fix))
	}
	return out
}

// loosenedGuard says field is a checker guard and after is weaker than before:
// no second reviewer where one was asked, or a proof level below the one
// asked, none being the lowest. The gate cannot see what a built check is made
// from, so such a change comes on a branch of its own.
func loosenedGuard(field, before, after string) bool {
	switch field {
	case "checker_second_reviewer":
		return before == "true" && after == "false"
	case "checker_proof":
		level := func(v string) int { return slices.Index(model.ProofLevels(), model.ProofLevel(v)) }
		return level(after) < level(before)
	}
	return false
}

// lastMoves is each entry since the merge base that moved field and that no
// other one of the field reaches: one, or one of each side of a merge.
func lastMoves(l links, since []HistoryEntry, field string) []HistoryEntry {
	var moving []HistoryEntry
	for _, e := range since {
		if e.Entity == GovernanceEntity+field {
			moving = append(moving, e)
		}
	}
	return unreached(l, moving)
}

// unreached are the entries of es that no other one of them reaches.
func unreached(l links, es []HistoryEntry) []HistoryEntry {
	return slices.DeleteFunc(slices.Clone(es), func(e HistoryEntry) bool {
		return slices.ContainsFunc(es, func(m HistoryEntry) bool { return l.reaches(m, e.Digest) })
	})
}

// movedTwoWays is the first of lasts that leaves field at another value than
// lasts[0] does.
func movedTwoWays(lasts []HistoryEntry, field string) (HistoryEntry, bool) {
	left := func(e HistoryEntry) model.Digest {
		for _, c := range e.Changed {
			if c.Field == field {
				return c.After
			}
		}
		return ""
	}
	for _, e := range lasts {
		if left(e) != left(lasts[0]) {
			return e, true
		}
	}
	return HistoryEntry{}, false
}

// governed says one of lasts records field as value, on a decision the
// rulebook holds.
func governed(in GateIn, lasts []HistoryEntry, field, value string) bool {
	is := model.Digest(digest.Prefixed([]byte(value)))
	return slices.ContainsFunc(lasts, func(e HistoryEntry) bool {
		return slices.ContainsFunc(e.Changed, func(c model.FieldChange) bool { return c.Field == field && c.After == is }) &&
			holds(in.Book, e.Decision)
	})
}

// holds says the rulebook holds the decision of slug.
func holds(book model.Book, slug string) bool {
	return slices.ContainsFunc(book.Decisions, func(d model.Decision) bool { return d.Slug == slug })
}

// promotedOnADecision says the last entry since the merge base that moved r's
// status made it active, on a decision the rulebook holds.
func promotedOnADecision(in GateIn, l links, since []HistoryEntry, r model.Rule) bool {
	ids := ruleEntities(r)
	var moving []HistoryEntry
	for _, e := range since {
		if ids[e.Entity] && (e.Before == nil || e.Before.Status != e.After.Status) {
			moving = append(moving, e)
		}
	}
	return slices.ContainsFunc(unreached(l, moving), func(e HistoryEntry) bool {
		return e.After.Status == model.Active && holds(in.Book, e.Decision)
	})
}

// GovernanceField is one field of the governance: its name in rulebook.yaml
// and its value as text.
type GovernanceField struct{ Name, Value string }

// GovernanceFields is every field of g, in the order of model.Governance. A
// field added to model.Governance is added here too: the gate's test counts
// them, so a field the gate cannot see fails it.
func GovernanceFields(g model.Governance) []GovernanceField {
	return []GovernanceField{
		{"contribution", fmt.Sprint(g.Contribution)},
		{"checker_publishers", fmt.Sprintf("%q", g.CheckerPublishers)},
		{"checker_second_reviewer", fmt.Sprint(g.CheckerSecondReviewer)},
		{"checker_proof", fmt.Sprint(g.CheckerProof)},
		{"decision_required", fmt.Sprint(g.DecisionRequired)},
		{"trial_releases", fmt.Sprint(g.TrialReleases)},
		{"review_days", fmt.Sprint(g.ReviewDays)},
	}
}

// TrialDays is how long a rule is on trial, at the least, before its window
// is past: releases can come days apart, and a trial is time in use.
const TrialDays = 30

// TrialPassed is the releases that shipped r on trial (TrialShipped), and
// whether its window of most releases is past: that many releases or more
// shipped it, and it is not shown to be younger than TrialDays at now.
func TrialPassed(c Chain, r model.Rule, releases []Release, most int, now time.Time) (shipped []string, past bool) {
	shipped = TrialShipped(c, r, releases)
	return shipped, len(shipped) >= most && !youngTrial(c, r, releases, now)
}

// youngTrial is whether r has been on trial for less than TrialDays at now.
// The days run from the earliest entry that leaves it on trial and that a
// release holds, so an entry no release holds gives no date. A time that
// cannot be read, or that lies after now, shows nothing young.
func youngTrial(c Chain, r model.Rule, releases []Release, now time.Time) bool {
	on := trialEntries(c, r)
	var first time.Time
	for _, e := range c.Entries {
		if !on[e.Digest] || len(shippedOn(map[model.Digest]bool{e.Digest: true}, releases)) == 0 {
			continue
		}
		at, err := time.Parse(time.RFC3339, e.When)
		if err != nil || at.After(now) {
			return false
		}
		if first.IsZero() || at.Before(first) {
			first = at
		}
	}
	return !first.IsZero() && now.Before(first.AddDate(0, 0, TrialDays))
}

// trials lists each rule on trial whose window is past (TrialPassed), and each
// that the merge base has on trial, the branch has active, and whose window is
// past by one release more, unless it was promoted on a decision
// (promotedOnADecision): a late promotion stands on one. The governance is the
// merge base's: the branch never sets its own trial window (a change to it is
// governance's finding, unless an entry records it).
func trials(in GateIn, now Chain, since []HistoryEntry) []model.GateFinding {
	g := in.Book.Identity.Governance
	if !in.NoBase {
		g = in.Base.Identity.Governance
	}
	most := g.TrialReleases
	if most <= 0 {
		return nil
	}
	l := linksOf(now)
	var out []model.GateFinding
	for _, r := range in.Book.Rules {
		promoted := r.Status == model.Active && onTrialAt(in.Base, r)
		if r.Status != model.Trial && !promoted {
			continue
		}
		window := most
		if promoted {
			window++ // at exactly the window the trial's finding says to promote
		}
		entity := "rule:" + string(r.ID)
		if len(trialEntries(now, r)) == 0 {
			continue // no entry put it on trial: unrecorded lists the status
		}
		shipped, past := TrialPassed(now, r, in.Releases, window, in.Now)
		if !past || promoted && promotedOnADecision(in, l, since, r) {
			continue
		}
		fix := "gragas rule promote " + string(r.ID) + ", or gragas rule retire " + string(r.ID)
		if promoted {
			fix = "put " + string(r.ID) + " back as the merge base has it, then gragas rule promote " + string(r.ID) + " --decision <slug>, or gragas rule retire " + string(r.ID)
		}
		out = append(out, gateFinding(model.GateTrial, "", 0, entity,
			fmt.Sprintf("%s has shipped on trial in %d releases (%s), the governance's trial_releases is %d, and the trial is not shown to be younger than %d days", r.ID, len(shipped), strings.Join(shipped, ", "), most, TrialDays),
			fix))
	}
	return out
}

// onTrialAt says book has r on trial with a window, under its id or one it was
// renumbered from: rule promote counts none for a may rule.
func onTrialAt(book model.Book, r model.Rule) bool {
	return slices.ContainsFunc(book.Rules, func(b model.Rule) bool {
		return b.Status == model.Trial && b.Strength != model.May && (b.ID == r.ID || slices.Contains(r.Aliases, b.ID))
	})
}

// TrialShipped is the name of each of releases that shipped r on trial, in
// the order of releases: each that holds an entry of c that leaves r on
// trial (trialEntries), whatever entry came after it. It is the count the
// gate's trial window takes, and what a release's bundle lists of r.
func TrialShipped(c Chain, r model.Rule, releases []Release) []string {
	return shippedOn(trialEntries(c, r), releases)
}

// shippedOn is the name of each of releases that holds any entry of on.
func shippedOn(on map[model.Digest]bool, releases []Release) []string {
	var out []string
	for _, rel := range releases {
		if slices.ContainsFunc(rel.Entries, func(d model.Digest) bool { return on[d] }) {
			out = append(out, rel.Name)
		}
	}
	return out
}

// trialEntries is the digest of each entry of r that leaves it on trial.
// A release that holds any of them shipped r on trial, so the count picks no
// one entry to start from: an entry written later is in no release and takes
// none out of the count, whatever order a merge reads it in. r's entries are those of its id and of each id
// it was renumbered from, which it keeps as an alias.
func trialEntries(c Chain, r model.Rule) map[model.Digest]bool {
	ids := ruleEntities(r)
	out := map[model.Digest]bool{}
	for _, e := range c.Entries {
		if ids[e.Entity] && e.After.Status == model.Trial {
			out[e.Digest] = true
		}
	}
	return out
}

// ruleEntities are the entities of r's entries: its id's, and each one of an id
// it was renumbered from.
func ruleEntities(r model.Rule) map[string]bool {
	ids := map[string]bool{"rule:" + string(r.ID): true}
	for _, a := range r.Aliases {
		ids["rule:"+string(a)] = true
	}
	return ids
}

// gateFinding is one finding of kind k.
func gateFinding(k model.GateKind, file string, line int, entity, msg, fix string) model.GateFinding {
	return model.GateFinding{Kind: k, Entity: entity, Msg: msg, Fix: fix, File: file, Line: line}
}

// orNone is v, or "none" when it is empty.
func orNone(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

// LinkNotRead is the row a check lists in place of the link's findings when
// validate found something: the link reads only a book with no finding, so
// they are not judged, said and never passed in silence (gates.plants.8).
func LinkNotRead() model.Unavailable {
	return model.Unavailable{Name: "link findings: entry conflicts, coverage, the zero-by dates, the adapters and the presets",
		Reason: "the rulebook has findings, and the link reads only a rulebook with none"}
}

// NotAvailable are the gate's values this build cannot give, each null with
// why (cli.output.9): the truth Gate does not take yet, behind its pins,
// which needs the fetched release, and review-by overdue, which waits for
// attention's kinds.
func NotAvailable() []model.Unavailable {
	return []model.Unavailable{
		{Name: "the version bump's size", Reason: "check does not take it yet"},
		{Name: "checker code without tests", Reason: "check does not take it yet"},
		{Name: "a pin behind its parent's or import's release", Reason: "it needs the fetched release"},
		{Name: "review-by overdue", Reason: "it comes with attention's kinds"},
	}
}

// IsReleaseTag is whether name is the form a release tags its commit in: a v
// and major.minor.patch, each number with no sign and no leading zero. Any
// other tag of a clone is not a release.
func IsReleaseTag(name string) bool {
	rest, ok := strings.CutPrefix(name, "v")
	if !ok {
		return false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" || len(p) > 1 && p[0] == '0' {
			return false
		}
	}
	return true
}

// NoReleaseRead is what check lists under "Not available yet" when the clone
// held no release tag, so a reader tells "no trial is past its window" from
// "no release was read".
func NoReleaseRead() model.Unavailable {
	return model.Unavailable{
		Name:   "trial findings against a release",
		Reason: "no release tag was read, so no trial is judged: fetch the tags with git fetch --tags, then run check again",
	}
}
