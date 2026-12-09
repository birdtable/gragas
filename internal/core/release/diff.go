// This file is the difference between two releases (docs/spec.md S11, 16.9),
// listed by rule, by binding and by preset entry, so the bump and the
// changelog are computed from facts. It is pure over two decoded bundles: it
// reads no file, calls no port and reads no clock. The old bundle comes from
// the last tag's tree through the contract context; what a binding's
// strictness is comes in as a value, since no context imports another
// (arch.ports.8). The package's doc is fetch.go's.

package release

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// RuleChange is one way a rule differs between two releases.
type RuleChange string

// The changes of a rule, in the order a rule's changes are listed. The
// statement and the explanation are prose: S11 gives them, the translations
// and the remedy the patch level, and a changelog sentence of a fetched
// release never decides one (A46).
const (
	// RuleAdded is a rule the new release has and the old one does not.
	RuleAdded RuleChange = "added"
	// RuleRemoved is a rule the old release had and the new one does not.
	RuleRemoved RuleChange = "removed"
	// RuleRenumbered is a rule whose id changed and whose aliases say so: a
	// rename, never a removal and an addition (S11).
	RuleRenumbered RuleChange = "renumbered"
	// RuleRetired is a rule that is retired now and was not.
	RuleRetired RuleChange = "retired"
	// RuleRestored is a rule that is not retired now and was.
	RuleRestored RuleChange = "restored"
	// RuleReplaced is a rule whose replaced_by differs.
	RuleReplaced RuleChange = "replaced"
	// RuleStatus is a rule whose status differs by a step other than retiring
	// or restoring it: among proposed, trial and active.
	RuleStatus RuleChange = "status changed"
	// RuleStrength is a rule whose strength differs.
	RuleStrength RuleChange = "strength changed"
	// RuleScope is a rule whose scope or exemptions differ.
	RuleScope RuleChange = "scope changed"
	// RuleStatement is a rule whose one-sentence statement differs.
	RuleStatement RuleChange = "statement changed"
	// RuleExplanation is a rule whose reasoning differs: prose only.
	RuleExplanation RuleChange = "explanation changed"
	// RuleTranslation is a rule one of whose translations differs.
	RuleTranslation RuleChange = "translation changed"
	// RuleRemedy is a rule one of whose bindings names another remedy.
	RuleRemedy RuleChange = "remedy changed"
)

// Inverse is the change the reverse diff gives the same difference: added
// for removed, retired for restored, and the others as they are.
func (c RuleChange) Inverse() RuleChange {
	switch c {
	case RuleAdded:
		return RuleRemoved
	case RuleRemoved:
		return RuleAdded
	case RuleRetired:
		return RuleRestored
	case RuleRestored:
		return RuleRetired
	case RuleRenumbered, RuleReplaced, RuleStatus, RuleStrength, RuleScope, RuleStatement, RuleExplanation, RuleTranslation, RuleRemedy:
		return c
	}
	return c
}

// BindingChange is one way a binding differs between two releases.
type BindingChange string

// The changes of a binding. A binding is the same entry, a tool, a target
// and a key, in both releases; one that is not is added or removed, or moved
// when the one entry it left and the one it came to are the only ones of
// that tool and target that changed and nothing else about it did.
const (
	// BindingAdded is an entry the rule did not bind and now does.
	BindingAdded BindingChange = "added"
	// BindingRemoved is an entry the rule bound and no longer does.
	BindingRemoved BindingChange = "removed"
	// BindingTightened is an entry the rule now holds stricter.
	BindingTightened BindingChange = "tightened"
	// BindingLoosened is an entry the rule now holds looser.
	BindingLoosened BindingChange = "loosened"
	// BindingCannotCompare is an entry that differs in a way the comparison
	// cannot rank. It counts as loosened for the bump (Loosened).
	BindingCannotCompare BindingChange = "cannot compare"
	// BindingMoved is a binding that is at another key of the same tool and
	// target, and is otherwise as it was.
	BindingMoved BindingChange = "moved"
	// BindingRemedy is an entry that names another remedy.
	BindingRemedy BindingChange = "remedy changed"
)

// Inverse is the change the reverse diff gives the same difference.
func (c BindingChange) Inverse() BindingChange {
	switch c {
	case BindingAdded:
		return BindingRemoved
	case BindingRemoved:
		return BindingAdded
	case BindingTightened:
		return BindingLoosened
	case BindingLoosened:
		return BindingTightened
	case BindingCannotCompare, BindingMoved, BindingRemedy:
		return c
	}
	return c
}

// Loosened says whether the change counts as a loosening for the bump: a
// binding that is loosened, and one that cannot be compared, since what
// cannot be compared is not known to be as tight.
func (c BindingChange) Loosened() bool { return c == BindingLoosened || c == BindingCannotCompare }

// Order is how a binding of the new release is held against the same entry
// of the old one.
type Order int

// The four answers of a comparison.
const (
	// OrderSame is a binding held as strictly as it was.
	OrderSame Order = iota
	// OrderTighter is a binding held stricter.
	OrderTighter
	// OrderLooser is a binding held looser.
	OrderLooser
	// OrderUnknown is a binding the comparison cannot rank.
	OrderUnknown
)

// CompareBinding holds a binding of the new release against the same entry of
// the old one. coreapi builds it from link's comparison, Tighten and Loosens,
// with the rank of the plugin that serves the tool: release imports no
// context. It is handed two bindings that differ and that name one entry,
// each with its remedy cleared, since a remedy is no strictness. A nil
// CompareBinding ranks nothing.
type CompareBinding func(was, now model.Binding) Order

// BoundEntry is one entry of a tool: a binding's tool, target and key. Decides.
type BoundEntry struct {
	Tool   string
	Target model.TargetType
	Key    string
}

// BindingDiff is one binding of a rule that differs between the releases.
type BindingDiff struct {
	// Entry is the entry in the new release, or in the old one for a removed
	// binding. Decides.
	Entry BoundEntry
	// Was is the entry in the old release, set only on a moved binding and on
	// the remedy change of one. Decides.
	Was *BoundEntry
	// Change is how the binding differs. Decides.
	Change BindingChange
}

// RuleDiff is one rule that differs between the releases.
type RuleDiff struct {
	// ID is the rule's id in the new release, or in the old one for a
	// removed rule. Decides.
	ID model.RuleID
	// Was is the rule's id in the old release, set only on a renumbered
	// rule. Decides.
	Was model.RuleID
	// Changes are what differs, in the order of the RuleChange constants.
	// Decides.
	Changes []RuleChange
	// Bindings are the bindings that differ, in the order of their entries.
	// Decides.
	Bindings []BindingDiff
	// WasStatus is the rule's status in the old release, empty for an added
	// rule. Decides: a must that stops being enforced is a major (S11).
	WasStatus model.Status
	// Status is the rule's status in the new release, empty for a removed rule.
	// Decides.
	Status model.Status
	// WasStrength is the rule's strength in the old release, empty for an
	// added rule. Decides: a must is what a major protects (S11).
	WasStrength model.Strength
	// Strength is the rule's strength in the new release, empty for a removed
	// rule. Decides.
	Strength model.Strength
	// ReplacedBy is the successor the new release names for the rule, empty for
	// a removed rule and for one with none. It is the new release's fact only,
	// so the reverse diff does not invert it. Decides: a retired id with no
	// successor is a major (S11).
	ReplacedBy model.RuleID
}

// Has says whether the rule differs in c.
func (r RuleDiff) Has(c RuleChange) bool { return slices.Contains(r.Changes, c) }

// PresetChange is whether a preset entry is added or removed.
type PresetChange string

// The two changes of a preset entry.
const (
	PresetAdded   PresetChange = "added"
	PresetRemoved PresetChange = "removed"
)

// Inverse is the change the reverse diff gives the same difference.
func (c PresetChange) Inverse() PresetChange {
	if c == PresetAdded {
		return PresetRemoved
	}
	return PresetAdded
}

// PresetDiff is one entry a release's presets gain or lose. Decides.
type PresetDiff struct {
	Entry  BoundEntry
	Change PresetChange
}

// TranslationDiff is one translation that differs between the releases.
type TranslationDiff struct {
	// Entity, Field and Language are the translation's key. Decides.
	Entity, Field, Language string
	// Change is added, removed or changed. Decides.
	Change TranslationChange
}

// TranslationChange is how a translation differs.
type TranslationChange string

// The three changes of a translation.
const (
	TranslationAdded   TranslationChange = "added"
	TranslationRemoved TranslationChange = "removed"
	TranslationChanged TranslationChange = "changed"
)

// Inverse is the change the reverse diff gives the same difference.
func (c TranslationChange) Inverse() TranslationChange {
	switch c {
	case TranslationAdded:
		return TranslationRemoved
	case TranslationRemoved:
		return TranslationAdded
	case TranslationChanged:
		return c
	}
	return c
}

// Delta is what differs between two releases. Every list is in canon order,
// so the same two bundles are always the same diff.
type Delta struct {
	// Rules are the rules that differ, by id.
	Rules []RuleDiff
	// Presets are the entries the presets gain or lose.
	Presets []PresetDiff
	// Translations are the translations that differ.
	Translations []TranslationDiff
}

// Empty says whether the two releases do not differ in anything listed.
func (d Delta) Empty() bool {
	return len(d.Rules) == 0 && len(d.Presets) == 0 && len(d.Translations) == 0
}

// Diff is how the new release differs from the old one. Rules are
// matched by id, and by alias where an id is gone from one release and an
// alias of it stands in the other, in either direction, so a renumbered rule
// is one rename. A binding is matched by its entry. cmp ranks a binding held
// at an entry of both; a binding whose difference it cannot rank is
// BindingCannotCompare.
func Diff(old, now model.Bundle, cmp CompareBinding) Delta {
	trans := translationDiffs(old.Book.Translations, now.Book.Translations)
	d := Delta{Rules: ruleDiffs(old.Book.Rules, now.Book.Rules, trans, cmp), Translations: trans}
	d.Presets = presetDiffs(presetEntries(old.Book.Rules), presetEntries(now.Book.Rules))
	return d
}

// ruleDiffs pairs the rules of the two releases and lists each pair, and each
// rule left alone, that differs.
func ruleDiffs(old, now []model.Rule, trans []TranslationDiff, cmp CompareBinding) []RuleDiff {
	was := map[model.RuleID]model.Rule{}
	for _, r := range old {
		was[r.ID] = r
	}
	is := map[model.RuleID]model.Rule{}
	for _, r := range now {
		is[r.ID] = r
	}
	translated := map[model.RuleID]bool{}
	for _, t := range trans {
		if id, ok := strings.CutPrefix(t.Entity, "rule:"); ok {
			translated[model.RuleID(id)] = true
		}
	}
	var out []RuleDiff
	var lostOld, lostNew []model.Rule
	for _, r := range now {
		if o, ok := was[r.ID]; ok {
			out = appendIf(out, pairDiff(o, r, translated[r.ID], cmp))
		} else {
			lostNew = append(lostNew, r)
		}
	}
	for _, r := range old {
		if _, ok := is[r.ID]; !ok {
			lostOld = append(lostOld, r)
		}
	}
	slices.SortFunc(lostOld, byID)
	slices.SortFunc(lostNew, byID)
	for _, o := range lostOld {
		i := slices.IndexFunc(lostNew, func(n model.Rule) bool { return renamed(o, n) })
		if i < 0 {
			out = append(out, RuleDiff{ID: o.ID, Changes: []RuleChange{RuleRemoved}, WasStrength: o.Strength, WasStatus: o.Status})
			continue
		}
		n := lostNew[i]
		lostNew = slices.Delete(lostNew, i, i+1)
		d := pairDiff(o, n, translated[n.ID] || translated[o.ID], cmp)
		d.Was = o.ID
		d.Changes = slices.Insert(d.Changes, 0, RuleRenumbered)
		sortChanges(d.Changes)
		out = append(out, d)
	}
	for _, n := range lostNew {
		out = append(out, RuleDiff{ID: n.ID, Changes: []RuleChange{RuleAdded}, Strength: n.Strength, Status: n.Status, ReplacedBy: n.ReplacedBy})
	}
	slices.SortFunc(out, func(a, b RuleDiff) int { return canon.Compare(string(a.ID), string(b.ID)) })
	return out
}

// appendIf adds d to out when it says anything.
func appendIf(out []RuleDiff, d RuleDiff) []RuleDiff {
	if len(d.Changes) == 0 && len(d.Bindings) == 0 {
		return out
	}
	return append(out, d)
}

func byID(a, b model.Rule) int { return canon.Compare(string(a.ID), string(b.ID)) }

// renamed says whether two rules of different ids are one rule renumbered:
// either names the other's id among its aliases.
func renamed(a, b model.Rule) bool {
	return slices.Contains(b.Aliases, a.ID) || slices.Contains(a.Aliases, b.ID)
}

// ruleOrder is the order of the RuleChange constants, which a rule's changes
// are listed in.
func ruleOrder() []RuleChange {
	return []RuleChange{RuleAdded, RuleRemoved, RuleRenumbered, RuleRetired, RuleRestored, RuleReplaced,
		RuleStatus, RuleStrength, RuleScope, RuleStatement, RuleExplanation, RuleTranslation, RuleRemedy}
}

func sortChanges(cs []RuleChange) {
	order := ruleOrder()
	slices.SortFunc(cs, func(a, b RuleChange) int { return slices.Index(order, a) - slices.Index(order, b) })
}

// pairDiff is how a rule differs from the rule it was.
func pairDiff(old, now model.Rule, translated bool, cmp CompareBinding) RuleDiff {
	d := RuleDiff{ID: now.ID, WasStrength: old.Strength, Strength: now.Strength, WasStatus: old.Status, Status: now.Status, ReplacedBy: now.ReplacedBy}
	if now.Status == model.Retired && old.Status != model.Retired {
		d.Changes = append(d.Changes, RuleRetired)
	}
	if old.Status == model.Retired && now.Status != model.Retired {
		d.Changes = append(d.Changes, RuleRestored)
	}
	if old.Status != now.Status && old.Status != model.Retired && now.Status != model.Retired {
		d.Changes = append(d.Changes, RuleStatus)
	}
	if old.ReplacedBy != now.ReplacedBy {
		d.Changes = append(d.Changes, RuleReplaced)
	}
	if old.Strength != now.Strength {
		d.Changes = append(d.Changes, RuleStrength)
	}
	if !sameScope(old, now) {
		d.Changes = append(d.Changes, RuleScope)
	}
	if old.Statement != now.Statement {
		d.Changes = append(d.Changes, RuleStatement)
	}
	if reasonText(old) != reasonText(now) {
		d.Changes = append(d.Changes, RuleExplanation)
	}
	if translated {
		d.Changes = append(d.Changes, RuleTranslation)
	}
	d.Bindings = bindingDiffs(old.Bindings, now.Bindings, cmp)
	if slices.ContainsFunc(d.Bindings, func(b BindingDiff) bool { return b.Change == BindingRemedy }) {
		d.Changes = append(d.Changes, RuleRemedy)
	}
	sortChanges(d.Changes)
	return d
}

// reasonText is a rule's reasoning as text, so two are compared without
// reading the prose a field at a time.
func reasonText(r model.Rule) string {
	x := model.Reasoning{}
	if r.Reasoning != nil {
		x = *r.Reasoning
	}
	return fmt.Sprintf("%+v", x)
}

// sameScope says whether two rules apply where they did: the scope and the
// exemptions, an absent list being an empty one. An exemption that holds both
// paths and kinds means a path and a kind together, and a bundle lists each on
// its own, which reads back as either. So two lists written differently, while
// either holds such an exemption, are not the same scope: the release may have
// widened it, and the diff fails closed.
func sameScope(a, b model.Rule) bool {
	as, bs := model.RuleScope{}, model.RuleScope{}
	if a.Scope != nil {
		as = *a.Scope
	}
	if b.Scope != nil {
		bs = *b.Scope
	}
	if !slices.Equal(as.Parts, bs.Parts) || !slices.Equal(as.Paths, bs.Paths) || !slices.Equal(as.Kinds, bs.Kinds) {
		return false
	}
	if slices.EqualFunc(a.Exemptions, b.Exemptions, sameExemption) {
		return true
	}
	if together(a.Exemptions) || together(b.Exemptions) {
		return false
	}
	ap, ak := exempted(a)
	bp, bk := exempted(b)
	return slices.Equal(ap, bp) && slices.Equal(ak, bk)
}

// sameExemption is whether two exemptions are written alike, the reason apart:
// it is display only.
func sameExemption(a, b model.Exemption) bool {
	return slices.Equal(a.Paths, b.Paths) && slices.Equal(a.Kinds, b.Kinds)
}

// together is whether an exemption of es holds both paths and kinds.
func together(es []model.Exemption) bool {
	return slices.ContainsFunc(es, func(e model.Exemption) bool { return len(e.Paths) > 0 && len(e.Kinds) > 0 })
}

// exempted are the paths and the kinds a rule is exempt from, each in the order
// the rule lists them, whichever exemption lists it: a bundle lists each path
// and each kind on an exemption of its own, so how a book groups them is not
// what a release changed.
func exempted(r model.Rule) (paths, kinds []string) {
	for _, e := range r.Exemptions {
		paths = append(paths, e.Paths...)
		kinds = append(kinds, e.Kinds...)
	}
	return paths, kinds
}

// entryOf is the entry a binding is at.
func entryOf(b model.Binding) BoundEntry { return BoundEntry{b.Tool, b.Target, b.Key} }

func compareEntry(a, b BoundEntry) int {
	if c := canon.Compare(a.Tool, b.Tool); c != 0 {
		return c
	}
	if c := canon.Compare(string(a.Target), string(b.Target)); c != 0 {
		return c
	}
	return canon.Compare(a.Key, b.Key)
}

// held is a binding with the position it holds among those of its entry.
type held struct {
	entry BoundEntry
	b     model.Binding
}

// normal is a binding with an empty options map read as an absent one and
// its remedy and its reason cleared, so two bindings that say the same are
// equal: the reason is prose and no strictness.
func normal(b model.Binding) model.Binding {
	if len(b.Options) == 0 {
		b.Options = nil
	}
	b.Remedy = ""
	b.Reason = ""
	return b
}

// bindingDiffs lists the bindings of a rule that differ.
func bindingDiffs(old, now []model.Binding, cmp CompareBinding) []BindingDiff {
	by := func(bs []model.Binding) map[BoundEntry][]model.Binding {
		m := map[BoundEntry][]model.Binding{}
		for _, b := range bs {
			m[entryOf(b)] = append(m[entryOf(b)], b)
		}
		return m
	}
	wasBy, isBy := by(old), by(now)
	entries := make([]BoundEntry, 0, len(wasBy)+len(isBy))
	for e := range wasBy {
		entries = append(entries, e)
	}
	for e := range isBy {
		if _, ok := wasBy[e]; !ok {
			entries = append(entries, e)
		}
	}
	slices.SortFunc(entries, compareEntry)
	var out []BindingDiff
	var goneOld, goneNew []held
	for _, e := range entries {
		o, n := wasBy[e], isBy[e]
		for i := range max(len(o), len(n)) {
			switch {
			case i >= len(n):
				goneOld = append(goneOld, held{e, o[i]})
			case i >= len(o):
				goneNew = append(goneNew, held{e, n[i]})
			default:
				out = append(out, pairBinding(e, o[i], n[i], cmp)...)
			}
		}
	}
	moved, goneOld, goneNew := movedBindings(goneOld, goneNew)
	out = append(out, moved...)
	for _, h := range goneOld {
		out = append(out, BindingDiff{Entry: h.entry, Change: BindingRemoved})
	}
	for _, h := range goneNew {
		out = append(out, BindingDiff{Entry: h.entry, Change: BindingAdded})
	}
	slices.SortStableFunc(out, func(a, b BindingDiff) int { return compareEntry(a.Entry, b.Entry) })
	return out
}

// pairBinding is how a binding differs from the one it was at its entry.
func pairBinding(e BoundEntry, old, now model.Binding, cmp CompareBinding) []BindingDiff {
	var out []BindingDiff
	if !sameBinding(normal(old), normal(now)) {
		order := OrderUnknown
		if cmp != nil {
			order = cmp(normal(old), normal(now))
		}
		change := BindingCannotCompare
		switch order {
		case OrderTighter:
			change = BindingTightened
		case OrderLooser:
			change = BindingLoosened
		case OrderSame, OrderUnknown:
			// differing bindings the comparison calls the same, or cannot
			// rank, are not known to be as tight
		}
		out = append(out, BindingDiff{Entry: e, Change: change})
	}
	if old.Remedy != now.Remedy {
		out = append(out, BindingDiff{Entry: e, Change: BindingRemedy})
	}
	return out
}

// movedBindings pairs a removed binding with an added one of the same tool and
// target when each is the only one of its tool and target left unmatched and
// they are otherwise alike. It returns the moves and the bindings left over.
func movedBindings(goneOld, goneNew []held) (moved []BindingDiff, restOld, restNew []held) {
	type side struct{ tool, target string }
	key := func(h held) side { return side{h.entry.Tool, string(h.entry.Target)} }
	count := func(hs []held) map[side]int {
		m := map[side]int{}
		for _, h := range hs {
			m[key(h)]++
		}
		return m
	}
	co, cn := count(goneOld), count(goneNew)
	taken := map[int]bool{}
	for _, o := range goneOld {
		k := key(o)
		if co[k] != 1 || cn[k] != 1 {
			restOld = append(restOld, o)
			continue
		}
		i := slices.IndexFunc(goneNew, func(n held) bool { return key(n) == k })
		n := goneNew[i]
		if !sameBinding(withoutKey(normal(o.b)), withoutKey(normal(n.b))) {
			restOld = append(restOld, o)
			continue
		}
		taken[i] = true
		was := o.entry
		moved = append(moved, BindingDiff{Entry: n.entry, Was: &was, Change: BindingMoved})
		if o.b.Remedy != n.b.Remedy {
			moved = append(moved, BindingDiff{Entry: n.entry, Was: &was, Change: BindingRemedy})
		}
	}
	for i, n := range goneNew {
		if !taken[i] {
			restNew = append(restNew, n)
		}
	}
	return moved, restOld, restNew
}

// sameBinding says whether two bindings state the same, field by field, a
// value as the book holds it: a list by its items and a map by its keys.
func sameBinding(a, b model.Binding) bool {
	return a.Tool == b.Tool && a.Target == b.Target && a.Key == b.Key && a.Severity == b.Severity &&
		a.Rung == b.Rung && a.RunPoint == b.RunPoint && a.Pair == b.Pair && a.PairPath == b.PairPath &&
		a.Tightens == b.Tightens && a.Checker == b.Checker && a.Remedy == b.Remedy &&
		sameValue(a.Value, b.Value) && sameValue(a.Options, b.Options)
}

// sameValue says whether two values a binding holds are the same.
func sameValue(a, b any) bool {
	if m, ok := a.(*ordered.Map); ok {
		a = ordered.Plain(m)
	}
	if m, ok := b.(*ordered.Map); ok {
		b = ordered.Plain(m)
	}
	switch x := a.(type) {
	case []any:
		y, ok := b.([]any)
		return ok && slices.EqualFunc(x, y, sameValue)
	case []string:
		y, ok := b.([]string)
		return ok && slices.Equal(x, y)
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, has := y[k]
			if !has || !sameValue(v, w) {
				return false
			}
		}
		return true
	}
	return fmt.Sprintf("%T %v", wide(a), wide(a)) == fmt.Sprintf("%T %v", wide(b), wide(b))
}

// wide is a whole number as an int64, so the one a book's YAML read as and the
// one a bundle's JSON reads back as are the same value.
func wide(v any) any {
	if n, ok := v.(int); ok && n < 0 { // red: a whole number read from a bundle differs
		return int64(n)
	}
	return v
}

func withoutKey(b model.Binding) model.Binding {
	b.Key = ""
	return b
}

// presetEntries are the entries the presets of a book ship: the bindings of
// its active and trial rules below the last rung (a rung 6 binding is a
// review question, which no tool holds), each entry once.
func presetEntries(rules []model.Rule) map[BoundEntry]bool {
	m := map[BoundEntry]bool{}
	for _, r := range rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		for _, b := range r.Bindings {
			if b.Rung < model.MaxRung {
				m[entryOf(b)] = true
			}
		}
	}
	return m
}

// presetDiffs lists the entries only one of the two releases ships.
func presetDiffs(old, now map[BoundEntry]bool) []PresetDiff {
	var out []PresetDiff
	for e := range now {
		if !old[e] {
			out = append(out, PresetDiff{e, PresetAdded})
		}
	}
	for e := range old {
		if !now[e] {
			out = append(out, PresetDiff{e, PresetRemoved})
		}
	}
	slices.SortFunc(out, func(a, b PresetDiff) int {
		if c := compareEntry(a.Entry, b.Entry); c != 0 {
			return c
		}
		return canon.Compare(string(a.Change), string(b.Change))
	})
	return out
}

// translationDiffs lists the translations that differ, by entity, field and
// language: one is changed when its text or the hash of the text it
// translated differs.
func translationDiffs(old, now []model.Translation) []TranslationDiff {
	type key struct{ entity, field, language string }
	of := func(ts []model.Translation) map[key]model.Translation {
		m := map[key]model.Translation{}
		for _, t := range ts {
			m[key{t.Entity, t.Field, t.Language}] = t
		}
		return m
	}
	was, is := of(old), of(now)
	var out []TranslationDiff
	for k, n := range is {
		o, ok := was[k]
		switch {
		case !ok:
			out = append(out, TranslationDiff{k.entity, k.field, k.language, TranslationAdded})
		case o.Text != n.Text || o.Hash != n.Hash:
			out = append(out, TranslationDiff{k.entity, k.field, k.language, TranslationChanged})
		}
	}
	for k := range was {
		if _, ok := is[k]; !ok {
			out = append(out, TranslationDiff{k.entity, k.field, k.language, TranslationRemoved})
		}
	}
	slices.SortFunc(out, func(a, b TranslationDiff) int {
		for _, c := range []int{canon.Compare(a.Entity, b.Entity), canon.Compare(a.Field, b.Field), canon.Compare(a.Language, b.Language)} {
			if c != 0 {
				return c
			}
		}
		return 0
	})
	return out
}
