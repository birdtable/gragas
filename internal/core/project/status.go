package project

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// The reasons status gives for what it did not establish.
const (
	reasonFolder   = "the pin names a folder of the repository, not a release"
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
	Loaded Loaded
	Book   model.Book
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
	// Engine is this build's version.
	Engine string
	// NoProofs is set for a release that holds no proof grid.
	NoProofs bool
	// Unaged is set where the grid's results are shown uncompared.
	Unaged bool
}

// Status says what applies to the project and which versions are in play.
func Status(in StatusInput) model.ProjectStatus {
	pin := in.Loaded.Pin
	out := model.ProjectStatus{
		Pin: in.Loaded.PinPath, Rulebook: pin.Rulebook, Release: told(pin.Version, reasonFolder),
		Parts: append([]string{}, pin.Parts()...), Kinds: append([]string{}, pin.Kinds()...),
		Groups:   applying(in.Book, in.Held, pin.Parts(), pin.Kinds()),
		Tools:    toolRows(in),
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

	archived := in.Book.Identity.Kind == model.KindArchived
	if archived {
		warn(model.WarnArchived, "the rulebook %s is archived: it takes no further changes", pin.Rulebook)
	}
	if pin.Version != "" {
		if !archived {
			out.NotChecked = append(out.NotChecked, NotCheckedArchived+": no later release of the rulebook is read here")
		}
		out.NotChecked = append(out.NotChecked, in.WithdrawnRows...)
		if slices.Contains(in.Withdrawn, pin.Version) {
			warn(model.WarnWithdrawn, "release %s is withdrawn, %s", pin.Version, in.WithdrawnAsOf)
		}
		if held := in.Loaded.Records.Lock.ReleaseVersion(); held != "" && held != pin.Version {
			how := "differs from"
			if model.CompareVersions(held, pin.Version) < 0 {
				how = "is behind"
			}
			warn(model.WarnLockMismatch, "the lock holds release %s, which %s the pin's %s", held, how, pin.Version)
		}
	}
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

// told is value, or null with why when there is none.
func told(value, why string) model.Told {
	if value == "" {
		return model.Told{Reason: why}
	}
	return model.Told{Value: &value}
}

// applying are the rules of the book that apply to the parts and kinds,
// grouped by standing.
func applying(book model.Book, held []model.Held, parts, kinds []string) []model.StatusGroup {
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
			if ok && h.Standing == standing && Applies(r, parts, kinds) {
				g.Rules = append(g.Rules, model.StatusRule{ID: r.ID, Marks: append([]model.Mark{}, h.Marks...), Statement: r.Statement})
			}
		}
		if len(g.Rules) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Applies is whether the rule applies to a project of these parts and kinds
// as a whole: its part, the first word of its id, is one of the parts; a
// scope that names parts or kinds names one of the project's; and no
// exemption by kind alone names one of the project's kinds (S73). A scope or
// an exemption by path is judged at a path, never here.
func Applies(r model.Rule, parts, kinds []string) bool {
	if part, _, _ := strings.Cut(string(r.ID), "."); !slices.Contains(parts, part) {
		return false
	}
	if s := r.Scope; s != nil {
		if len(s.Parts) > 0 && !shares(s.Parts, parts) || len(s.Kinds) > 0 && !shares(s.Kinds, kinds) {
			return false
		}
	}
	return !slices.ContainsFunc(r.Exemptions, func(e model.Exemption) bool { return len(e.Paths) == 0 && shares(e.Kinds, kinds) })
}

// shares is whether a and b hold a word in common.
func shares(a, b []string) bool {
	return slices.ContainsFunc(a, func(w string) bool { return slices.Contains(b, w) })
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
