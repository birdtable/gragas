package audit

import (
	"cmp"
	"slices"
	"strings"
)

// The checks of this file's neighbours read a repository's tracked files, its
// history and its modules, and serve one rule each. Each is a
// function over data the layer above reads: none runs a program, touches the
// network or writes a file, and each reports a Finding in the shape of the
// config checker's, with the program gragas and the check's name as its tool
// and key.

// The keys of the gragas preset these checks compute: each is the key a rule's
// check row with tool gragas names, and the key a finding is reported under.
const (
	KeyLink      = "link"
	KeyFold      = "fold"
	KeyNames     = "names"
	KeyReplace   = "replace"
	KeyDebt      = "debt"
	KeyDirective = "directive"
	KeyNodeMajor = "node-major"
	KeyRace      = "go-race"
	KeyScripts   = "uncalled-scripts"
	// KeyCached and the three after it are what the gates
	// run, through every call.
	KeyCached     = "cached-tests"
	KeySelected   = "selected-tests"
	KeyGolden     = "golden-written"
	KeyOwnScripts = "own-scripts-gated"
	// KeyLayout is declared with the file sets.

	// KeyInstalled and KeyPlaced name findings check makes by digest: of a
	// release's installed file or an agent file gragas wrote, and of a file
	// gragas placed. check puts the key's rule on such a finding.
	KeyInstalled = "installed"
	KeyPlaced    = "placed"

	// KeyBaselines names what check finds in the project's baselines: one
	// grown, past its zero-by or naming no ticket. check puts the key's rule on
	// such a finding.
	KeyBaselines = "baselines"
)

// The names a check is called by when it could not be made: not a rule's key,
// for one check judges several rules (tracked: link and fold; counts: debt and
// directive).
const (
	// KeyTracked and KeyCounts name the tracked-files check and the count check.
	KeyTracked = "tracked"
	KeyCounts  = "counts"
)

// Computed says whether key is one of the gragas preset's keys these checks
// compute: no config file holds it, so the config readers leave it alone.
func Computed(key string) bool {
	return slices.Contains(ComputedKeys(), key)
}

// ComputedKeys are the keys Computed says yes to, in the order they are
// declared. A rule binds one by a check row with tool gragas.
func ComputedKeys() []string {
	return []string{KeyLink, KeyFold, KeyNames, KeyReplace, KeyDebt, KeyDirective, KeyNodeMajor, KeyRace, KeyScripts, KeyCached, KeySelected, KeyGolden, KeyOwnScripts, KeyLayout, KeyInstalled, KeyPlaced, KeyBaselines}
}

// RepoRules are the rule ids the checks report under, by the key of the gragas
// preset each computes. The rulebook says them (a rule's check row with tool
// gragas and the key); the core names no rule.
type RepoRules map[string]string

// Has says whether every key has a rule.
func (r RepoRules) Has(keys ...string) bool {
	for _, k := range keys {
		if r[k] == "" {
			return false
		}
	}
	return true
}

// Program is what a finding of these checks names as its tool.
const Program = "gragas"

// KeyTiers is the gragas preset's key no config file holds and no check here
// computes: the tier contract judges it (CheckTiers). It is not one of
// ComputedKeys, whose every key is one rule's, and several rules bind this one.
const KeyTiers = "tiers"

// ByContract says whether b is judged by the tier contract, so that no reader
// of a tool's config is asked for it.
func ByContract(b Binding) bool { return b.Tool == Program && b.Key == KeyTiers }

// found is one finding of a repository check.
func found(rules RepoRules, key, file string, line int, missing string) Finding {
	return Finding{Rule: rules[key], Tool: Program, Key: key, File: file, Line: line, Missing: missing}
}

// Unjudged says a check could not be made, and why: not a finding and not a
// pass. Name is the check's key.
func Unjudged(key, why string) NotChecked {
	return NotChecked{Tool: Program + " " + key, Why: why}
}

// sorted sorts findings by file, line, rule and message, so a run says the
// same findings in the same order whatever order its reads came in.
func sorted(fs []Finding) []Finding {
	slices.SortStableFunc(fs, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Missing, b.Missing))
	})
	return fs
}

// How a row begins that says a check was not made at all.
const (
	noFolders = "the checks file names no check_folders, so no script was asked for a caller"
	noScript  = "no script was judged: "
	noRace    = "a race run was not checked: "

	noTierTable  = "no tier table is held, so the tiers were not read"
	noTaskRunner = "no task runner is read"
	gitlabUnread = GitLabCI + " is not read"
)

// NobodyEnds says whether the row's reason is one no change to the project
// takes away: the check is not made, and the run does not end over it.
func NobodyEnds(n NotChecked) bool {
	return slices.Contains([]string{noScript + noTierTable, noScript + gitlabUnread, noRace + noTaskRunner}, n.Why)
}

// NoCheckFolders says n is the row of a script check with no folder to look in.
func NoCheckFolders(n NotChecked) bool { return n.Why == noFolders }

// GitLabCI is GitLab's CI file at the root, which is read only where the change
// adds it or another file that calls is beside it.
const GitLabCI = ".gitlab-ci.yml"

// NotMadeAtAll says whether the row of the script or the race check says the
// whole check was not made, and no part of it.
func NotMadeAtAll(n NotChecked) bool {
	return slices.ContainsFunc([]string{noFolders, noScript, noRace}, func(s string) bool { return strings.HasPrefix(n.Why, s) })
}
