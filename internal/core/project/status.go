package project

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// The reasons status gives for what it did not establish.
const (
	reasonFolder   = "the pin names a folder of the repository, not a release"
	reasonTried    = "--try-rulebook reads a folder, so the pinned release is not used"
	reasonNoFetch  = "no fetch is recorded on this machine"
	reasonNotFound = "no run on this machine has recorded it"
)

// NotCheckedArchived is what status says of a release's rulebook it could not
// ask whether it has since been archived, before why.
const NotCheckedArchived = "archived: not checked on this machine"

// NotCheckedEngine is what status says when this build's version cannot be
// held to the release's engine minimum, before why.
const NotCheckedEngine = "engine minimum: not checked on this machine"

// NotCheckedProofs is what status says of a release that holds no proof grid.
const NotCheckedProofs = "proofs: the release holds none, so no rule's standing is read from a proof"

// NotCheckedProofAge is what status says of a rulebook read from its folder
// whose grid holds results: whether they are still of today's inputs is
// check's to say.
const NotCheckedProofAge = "the age of the proofs: not compared, since status opens no plugin; gragas check compares it"

// StatusInput is what status is made from. Nothing is read here.
type StatusInput struct {
	// Unreleased says Loaded is a folder read by --try-rulebook.
	Unreleased bool
	Loaded     Loaded
	Book       model.Book
	// Held is the derived standing of the book's rules.
	Held []model.Held
	// State is the state file as read, StatePath its path and Present whether
	// it is there; Unread is why a file that is there could not be read.
	State     model.ProjectState
	StatePath string
	Present   bool
	Unread    error
	// Withdrawn is the releases the withdrawn list that spoke names, and
	// WithdrawnAsOf how the warning says it speaks ("as the list read on
	// <date> says"). Both are empty when no list spoke.
	Withdrawn     []string
	WithdrawnAsOf string
	// WithdrawnRows are the rows, whole, that say the list was not checked or
	// does not fully speak, each with its reason; none when it spoke.
	WithdrawnRows []string
	// Units are the scopes of the project's packages: a rule is in force when
	// it applies in one of them. None is the pin's own scope.
	Units []Scope
	// Day is the day the lines of skip are judged on, YYYY-MM-DD.
	Day string
	// Engine is this build's version.
	Engine string
	// NoProofs is set for a release that holds no proof grid.
	NoProofs bool
	// Further are the rulebooks of the pin past the first.
	Further []StatusRulebook
	// Unaged is set where the grid's results are shown uncompared.
	Unaged bool
}

// StatusRulebook is what status is told of one rulebook of a pin past the
// first, whose release it is held to: the members of StatusInput and of its
// pin of the same names; Locked is the version the lock holds.
type StatusRulebook struct {
	Rulebook, Version, Locked string
	Archived                  bool
	Withdrawn                 []string
	WithdrawnAsOf             string
	WithdrawnRows             []string
}

// releases are the first rulebook's and Further.
func (in StatusInput) releases() []StatusRulebook {
	pin := in.Loaded.Pin
	first := StatusRulebook{
		Rulebook: pin.Rulebook, Version: pin.Version, Locked: in.Loaded.Records.Lock.ReleaseVersion(), Archived: in.Book.Identity.Kind == model.KindArchived,
		Withdrawn: in.Withdrawn, WithdrawnAsOf: in.WithdrawnAsOf, WithdrawnRows: in.WithdrawnRows,
	}
	return append([]StatusRulebook{first}, in.Further...)
}

// scopes are Units, or the pin's scope where the packages were not read, each
// under the pin's lines of skip.
func (in StatusInput) scopes() []Scope {
	units := in.Units
	if len(units) == 0 {
		units = []Scope{DeclaredScope(in.Book, in.Loaded.Pin.Tags)}
	}
	skips := SkipsByRuleID(in.Loaded.Pin.Skips, in.Book.Rules)
	out := make([]Scope, len(units))
	for i, u := range units {
		out[i] = u.Under(in.Loaded.Folder, TakeOf(in.Loaded.Pin, in.Book.Rules), skips, in.Day)
	}
	return out
}

// Status says what applies to the project and which versions are in play.
func Status(in StatusInput) model.ProjectStatus {
	pin := in.Loaded.Pin
	out := model.ProjectStatus{
		Pin: in.Loaded.PinPath, Rulebook: pin.Rulebook, Release: told(pin.Version, releaseReason(in)),
		Parts: append([]string{}, pin.Parts()...), Kinds: append([]string{}, pin.Kinds()...),
		Groups:        applying(in.Book, in.Held, in.scopes()),
		Tools:         toolRows(in),
		RulesNotTaken: notTaken(in.Book, in.scopes()),
		RulesAtLevel:  atLevel(in.Book, in.Loaded.Levels(), in.Day, in.scopes()),

		Warnings: []model.StatusWarning{}, NotChecked: []string{},
	}
	switch {
	case in.Unread != nil:
		out.LastFetch = model.Told{Reason: in.Unread.Error()}
		out.NotChecked = append(out.NotChecked, "state file: not read on this machine: "+in.Unread.Error())
	default:
		out.LastFetch = told(in.State.LastFetch, reasonNoFetch)
	}
	warn := func(kind model.StatusWarningKind, format string, args ...any) {
		out.Warnings = append(out.Warnings, model.StatusWarning{Kind: kind, Msg: fmt.Sprintf(format, args...)})
	}

	in.sayReleases(&out, warn)
	if t := in.Book.Identity.Tested; t != nil && t.MinEngine != "" {
		switch {
		case !model.VersionOrdered(in.Engine) || !model.VersionOrdered(t.MinEngine):
			out.NotChecked = append(out.NotChecked, fmt.Sprintf("%s: this build is %q and the release asks for %q, which cannot be ordered", NotCheckedEngine, in.Engine, t.MinEngine))
		case model.CompareVersions(in.Engine, t.MinEngine) < 0:
			warn(model.WarnEngine, "this gragas is %s, below the %s the release asks for", in.Engine, t.MinEngine)
		}
	}
	if in.NoProofs {
		out.NotChecked = append(out.NotChecked, NotCheckedProofs)
	}
	if in.Unaged {
		out.NotChecked = append(out.NotChecked, NotCheckedProofAge)
	}
	return out
}

// sayReleases says of each rulebook's release what is warned of it and what was
// not checked.
func (in StatusInput) sayReleases(out *model.ProjectStatus, warn func(kind model.StatusWarningKind, format string, args ...any)) {
	for _, r := range in.releases() {
		of := ""
		if len(in.Further) > 0 {
			of = "the rulebook " + r.Rulebook + ": "
		}
		if r.Archived {
			warn(model.WarnArchived, "the rulebook %s is archived: it takes no further changes", r.Rulebook)
		}
		if r.Version == "" {
			continue
		}
		if !r.Archived {
			out.NotChecked = append(out.NotChecked, of+NotCheckedArchived+": no later release of the rulebook is read here")
		}
		for _, row := range r.WithdrawnRows {
			out.NotChecked = append(out.NotChecked, of+row)
		}
		if slices.Contains(r.Withdrawn, r.Version) {
			warn(model.WarnWithdrawn, "%srelease %s is withdrawn, %s", of, r.Version, r.WithdrawnAsOf)
		}
		if held := r.Locked; held != "" && held != r.Version {
			how := "differs from"
			if model.CompareVersions(held, r.Version) < 0 {
				how = "is behind"
			}
			warn(model.WarnLockMismatch, "%sthe lock holds release %s, which %s the pin's %s", of, held, how, r.Version)
		}
	}
}

// told is value, or null with why when there is none.
func told(value, why string) model.Told {
	if value == "" {
		return model.Told{Reason: why}
	}
	return model.Told{Value: &value}
}

// applying are the rules of the book that apply to the project, grouped by
// standing.
func applying(book model.Book, held []model.Held, units []Scope) []model.StatusGroup {
	rows := map[model.RuleID]model.Held{}
	for _, h := range held {
		rows[h.Rule] = h
	}
	out := []model.StatusGroup{}
	for _, standing := range model.Standings() {
		if standing == model.StandingRetired {
			continue
		}
		g := model.StatusGroup{Standing: standing}
		for _, r := range book.Rules {
			h, ok := rows[r.ID]
			if ok && h.Standing == standing && slices.ContainsFunc(units, func(s Scope) bool { return Applies(r, s) }) {
				g.Rules = append(g.Rules, model.StatusRule{ID: r.ID, Marks: append([]model.Mark{}, h.Marks...), Statement: r.Statement, Strength: r.Strength, NoTool: NoTool(r)})
			}
		}
		if len(g.Rules) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// notTaken counts the active rules that a line of take leaves in no scope: each
// scope the rule fits answers NotTaken.
func notTaken(book model.Book, units []Scope) int {
	n := 0
	for _, r := range book.Rules {
		if r.Status != model.Active {
			continue
		}
		fits, taken := false, false
		for _, u := range units {
			switch u.Applies(r).Verdict {
			case NotTaken:
				fits = true
			case OutOfScope:
			case InScope, Exempt, Undecided, LeftOut, Tie:
				taken = true
			}
		}
		if fits && !taken {
			n++
		}
	}
	return n
}

// Applies is whether the rule applies to a project of this scope as a whole:
// Scope.Applies says InScope. An undecided rule does not.
func Applies(r model.Rule, project Scope) bool {
	return project.Applies(r).Verdict == InScope
}

// toolRows are the tools of the tested set and of the state file, by name.
func toolRows(in StatusInput) []model.StatusTool {
	tested := map[string][]string{}
	if t := in.Book.Identity.Tested; t != nil {
		for _, v := range t.Tools {
			tested[v.Name] = append(tested[v.Name], v.Version)
		}
	}
	found := map[string]string{}
	var names []string
	for name := range tested {
		names = append(names, name)
	}
	for _, t := range in.State.Tools {
		found[t.Name] = t.Version
		names = append(names, t.Name)
	}
	slices.Sort(names)
	why := reasonNotFound
	if in.Unread != nil {
		why = in.Unread.Error()
	}
	out := []model.StatusTool{}
	for _, name := range slices.Compact(names) {
		row := model.StatusTool{Name: name, Tested: append([]string{}, tested[name]...), Found: told(found[name], why)}
		if v := found[name]; v != "" {
			in := slices.Contains(tested[name], v)
			row.InTested = &in
		}
		out = append(out, row)
	}
	return out
}

// releaseReason is why a status names no release.
func releaseReason(in StatusInput) string {
	if in.Unreleased {
		return reasonTried
	}
	return reasonFolder
}
