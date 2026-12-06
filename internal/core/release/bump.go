// This file is the version bump of a release (docs/spec.md S11, S68), worked
// out from the diff and never typed: major when a project that passed can now
// fail, minor for what a release adds or tightens, patch for prose and
// remedies. It is pure over a Delta and the last tag's version; it reads no
// file, port or clock. It replaces the old table and its "before 1.0 minor
// plays major" clause (D11, D48): nothing is special before 1.0. No function
// here takes a version a person typed: the previous one is the last tag's, and
// the first release's is the one identity declares (S68).

package release

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// Level is the size of a bump. The order is the order of the constants, so a
// larger level is a larger number.
type Level int

// The three sizes.
const (
	// LevelPatch is explanations, translations and remedies.
	LevelPatch Level = iota
	// LevelMinor is new rules, tightened bindings and new presets.
	LevelMinor
	// LevelMajor is a project that passed that can now fail.
	LevelMajor
)

func (l Level) String() string {
	switch l {
	case LevelPatch:
		return "patch"
	case LevelMinor:
		return "minor"
	case LevelMajor:
		return "major"
	}
	return "unknown"
}

// Why is the one word of a reason behind a bump.
type Why string

// The reasons. A major's are the first five and the preset removal.
const (
	WhyMustRemoved        Why = "must removed"
	WhyMustRetired        Why = "must retired"
	WhyMustWeakened       Why = "must weakened"
	WhyIDWithoutSuccessor Why = "id retired without a successor"
	WhyPresetRemoved      Why = "preset entry removed"
	WhyRuleAdded          Why = "rule added"
	WhyRuleRenumbered     Why = "rule renumbered"
	WhyRuleRestored       Why = "rule restored"
	WhyRuleChanged        Why = "rule changed"
	WhyBindingTightened   Why = "binding tightened"
	WhyBindingAdded       Why = "binding added"
	WhyBindingLoosened    Why = "binding loosened"
	WhyPresetAdded        Why = "preset entry added"
	WhyProse              Why = "explanation, translation or remedy"
)

// BumpReason is one fact of the diff that sets a level: the rule it is on, or the
// preset entry.
type BumpReason struct {
	// Rule is the rule's id, empty for a preset entry or a translation.
	Rule model.RuleID
	// Entry is the preset entry of a preset reason.
	Entry *BoundEntry
	// Why is what about it sets the level.
	Why Why
	// Level is the level this reason alone sets.
	Level Level
}

// Bumped is a version worked out from a diff.
type Bumped struct {
	// Version is the next version, semantic-version text.
	Version string
	// Level is the size of the bump.
	Level Level
	// Behind are the reasons at that level, in canon order, for the plan to
	// name. Empty for a diff that lists nothing, which is a patch.
	Behind []BumpReason
	// First is true for the first release, which has no diff: its version is
	// the one identity declares and its changelog reads "first release".
	First bool
}

// FirstReleaseChangelog is the changelog line of a release that has no tag to
// diff (S68).
const FirstReleaseChangelog = "first release"

// Changelog is the line a release with no diff carries, empty when there is
// one to write from the diff.
func (b Bumped) Changelog() string {
	if b.First {
		return FirstReleaseChangelog
	}
	return ""
}

// FirstRelease is the first release: it publishes declared, the version
// identity holds (S68), unchanged. declared is read from identity and is
// checked to be a version; nothing is computed, since there is no diff.
func FirstRelease(declared string) (Bumped, error) {
	if _, err := parseVersion(declared); err != nil {
		return Bumped{}, fmt.Errorf("reading the version identity declares for the first release: %w", err)
	}
	return Bumped{Version: declared, First: true}, nil
}

// Exceeds says whether got is a larger bump than expected, for the plan's
// finding "bump larger than expected": a finding, never a refusal.
func Exceeds(got, expected Level) bool { return got > expected }

// Bump is the next version after previous for the changes of d, by S11, with
// the reasons behind it. The highest level of any change wins. A binding that
// cannot be compared counts as loosened (see BindingChange.Loosened), so a
// major is never missed. On a must rule, a binding removed or moved to another
// entry is a weakening too (S34, S70), so it is a major, whether or not a
// preset entry went with it. An empty diff is a patch: a release has a new
// version. previous is the last tag's version.
func Bump(d Delta, previous string) (Bumped, error) {
	v, err := parseVersion(previous)
	if err != nil {
		return Bumped{}, fmt.Errorf("working out the bump from the last tag's version: %w", err)
	}
	var all []BumpReason
	for _, r := range d.Rules {
		all = append(all, ruleReasons(r)...)
	}
	for _, p := range d.Presets {
		e := p.Entry
		if p.Change == PresetRemoved {
			all = append(all, BumpReason{Entry: &e, Why: WhyPresetRemoved, Level: LevelMajor})
		} else {
			all = append(all, BumpReason{Entry: &e, Why: WhyPresetAdded, Level: LevelMinor})
		}
	}
	for range d.Translations {
		all = append(all, BumpReason{Why: WhyProse, Level: LevelPatch})
	}
	level := LevelPatch
	for _, r := range all {
		level = max(level, r.Level)
	}
	var behind []BumpReason
	for _, r := range all {
		if r.Level == level {
			behind = append(behind, r)
		}
	}
	slices.SortStableFunc(behind, func(a, b BumpReason) int {
		if c := canon.Compare(string(a.Rule), string(b.Rule)); c != 0 {
			return c
		}
		return canon.Compare(string(a.Why), string(b.Why))
	})
	return Bumped{Version: v.next(level), Level: level, Behind: behind}, nil
}

// rank is how firmly a strength binds; ok is false for one outside the set.
func rank(s model.Strength) (n int, ok bool) {
	i := slices.Index([]model.Strength{model.May, model.Should, model.Must}, s)
	return i, i >= 0
}

// ruleReasons are the reasons one rule's diff gives.
func ruleReasons(r RuleDiff) []BumpReason {
	var out []BumpReason
	must := r.WasStrength == model.Must || r.Strength == model.Must
	for _, c := range r.Changes {
		out = append(out, changeReason(r, c))
	}
	for _, b := range r.Bindings {
		out = append(out, bindingReason(r.ID, b, must))
	}
	return out
}

// changeReason is the reason one change of a rule gives.
func changeReason(r RuleDiff, c RuleChange) BumpReason {
	wasMust := r.WasStrength == model.Must
	mustNow := r.Strength == model.Must
	reason := func(l Level, w Why) BumpReason { return BumpReason{Rule: r.ID, Why: w, Level: l} }
	switch c {
	case RuleAdded:
		return reason(LevelMinor, WhyRuleAdded)
	case RuleRemoved:
		if wasMust {
			return reason(LevelMajor, WhyMustRemoved)
		}
		return reason(LevelMajor, WhyIDWithoutSuccessor)
	case RuleRenumbered:
		return reason(LevelMinor, WhyRuleRenumbered)
	case RuleRetired:
		switch {
		case wasMust:
			return reason(LevelMajor, WhyMustRetired)
		case r.ReplacedBy == "":
			return reason(LevelMajor, WhyIDWithoutSuccessor)
		}
		return reason(LevelMinor, WhyRuleChanged)
	case RuleRestored:
		return reason(LevelMinor, WhyRuleRestored)
	case RuleStrength:
		// A must that is no longer a must is weakened, and one that now has a
		// strength outside the set cannot be compared, so it is too.
		if _, ok := rank(r.Strength); wasMust && (!ok || !mustNow) {
			return reason(LevelMajor, WhyMustWeakened)
		}
		return reason(LevelMinor, WhyRuleChanged)
	case RuleScope:
		// Whether a scope or an exemption loosens is not compared here, so on a
		// must it counts as weakened: a major is never missed.
		if wasMust || mustNow {
			return reason(LevelMajor, WhyMustWeakened)
		}
		return reason(LevelMinor, WhyRuleChanged)
	case RuleStatus:
		// A must that leaves active for trial or proposed, or trial for proposed,
		// is enforced less: trial ships its entry as a warning, proposed not at
		// all. That is weakened. Any other step among the three is a change a
		// person sees.
		if wasMust && (r.Status == model.Proposed || (r.WasStatus == model.Active && r.Status == model.Trial)) {
			return reason(LevelMajor, WhyMustWeakened)
		}
		return reason(LevelMinor, WhyRuleChanged)
	case RuleExplanation, RuleTranslation, RuleRemedy:
		return reason(LevelPatch, WhyProse)
	case RuleReplaced, RuleStatement:
		return reason(LevelMinor, WhyRuleChanged)
	}
	return reason(LevelMinor, WhyRuleChanged)
}

// bindingReason is the reason one binding's change gives, on a rule that is a
// must or not.
func bindingReason(id model.RuleID, b BindingDiff, must bool) BumpReason {
	e := b.Entry
	r := BumpReason{Rule: id, Entry: &e}
	switch {
	case b.Change == BindingRemedy:
		r.Why, r.Level = WhyProse, LevelPatch
	case b.Change == BindingAdded:
		r.Why, r.Level = WhyBindingAdded, LevelMinor
	case b.Change == BindingTightened:
		r.Why, r.Level = WhyBindingTightened, LevelMinor
	case (b.Change.Loosened() || b.Change == BindingRemoved || b.Change == BindingMoved) && must:
		r.Why, r.Level = WhyMustWeakened, LevelMajor
	default:
		r.Why, r.Level = WhyBindingLoosened, LevelMinor
	}
	return r
}

// version is major.minor.patch.
type version struct{ major, minor, patch uint64 }

// parseVersion reads "major.minor.patch": three numbers with no sign and no
// leading zero. A version with a prerelease or build part is refused, since
// the engine publishes none.
func parseVersion(s string) (version, error) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return version{}, fmt.Errorf("version %q is not major.minor.patch", s)
	}
	var n [3]uint64
	for i, p := range parts {
		if p == "" || (len(p) > 1 && p[0] == '0') {
			return version{}, fmt.Errorf("version %q is not major.minor.patch", s)
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return version{}, fmt.Errorf("version %q is not major.minor.patch", s)
			}
		}
		x, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return version{}, fmt.Errorf("reading the number %q of version %q: %w", p, s, err)
		}
		n[i] = x
	}
	return version{n[0], n[1], n[2]}, nil
}

// next is the version after v for a level.
func (v version) next(l Level) string {
	switch l {
	case LevelMajor:
		return fmt.Sprintf("%d.0.0", v.major+1)
	case LevelMinor:
		return fmt.Sprintf("%d.%d.0", v.major, v.minor+1)
	case LevelPatch:
		return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch+1)
	}
	return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
}
