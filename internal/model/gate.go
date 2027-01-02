package model

import (
	"slices"
	"strconv"
)

// GateKind is what one finding of a rulebook's gate is about: history held
// against the merge base, a pin, or a trial (S14, S40, A38).
type GateKind string

const (
	// GateBook is a HEAD or a working folder that holds no rulebook.json, or
	// more than one, where the merge base holds one: the gate is never
	// switched off by what the branch holds.
	GateBook GateKind = "rulebook gone or doubled"
	// GateRestarted is a branch made before the base ref's history began
	// again at a restart: its lines hold to a history the base no longer
	// has, and it is made again from the restart.
	GateRestarted GateKind = "branch made before a restart"
	// GateRewritten is a line of the merge base's history.jsonl that is no
	// longer where it was, byte for byte: removed, rewritten or moved.
	GateRewritten GateKind = "history rewritten"
	// GateBroken is an entry whose previous digest names no entry before it,
	// or an entry after the first that names none.
	GateBroken GateKind = "history chain broken"
	// GateGap is a sequence number no entry holds although a higher one does.
	// A number two entries share is never one (A38).
	GateGap GateKind = "history gap"
	// GateUnreadable is a line of history.jsonl that is not an entry: it is
	// skipped, counted and listed.
	GateUnreadable GateKind = "history line unreadable"
	// GateTwice is one lifecycle change made on two branches since the merge
	// base: two entries, neither on the other's chain, that change the same
	// entity's same field from the same value to the same value, by any
	// command, such as one rule promoted on each side. The merge keeps both
	// lines, and the history then records the change twice (A38).
	GateTwice GateKind = "lifecycle change made twice"
	// GateDiverged is one lifecycle field moved two ways on two branches
	// since the merge base: two entries, neither on the other's chain, that
	// change the same entity's same field from the same value to different
	// values, such as one rule promoted on one side and retired on the other.
	// The merge keeps both lines, and which value the rulebook holds is only
	// what git kept of the file (A38).
	GateDiverged GateKind = "lifecycle field moved two ways"
	// GateUnrecorded is a rule added or gone, a field of a rule or a release
	// of the withdrawn list that the history's entries do not account for.
	GateUnrecorded GateKind = "change with no entry"
	// GateGovernance is a field of the governance that changed since the
	// merge base with no entry of history.jsonl that records it, as
	// decision govern writes one: a change made by hand.
	GateGovernance GateKind = "governance changed without its entry"
	// GateLoosened is a checker guard of the governance that is weaker than at
	// the merge base on a branch that changes other files too, which the
	// weaker guard would then judge, its entry or not.
	GateLoosened GateKind = "checker guard loosened with other changes"
	// GateTrial is a rule still on trial past its window: shipped in as
	// many releases as the governance's trial_releases, or more, and not
	// shown to be younger than 30 days.
	GateTrial GateKind = "trial window passed"
)

// The kinds of a link finding (S14, S8, S7): the enforcement link supplies
// each as a fact, and the gate lists it after the history's kinds. A kind is
// stable: a fix menu knows a link finding by its kind alone, and the texts
// are named in the pull request that made them. Checker code with no
// declaration and a child rulebook's or an import's binding that weakens are
// validate's findings, listed under Findings, and have no kind here.
const (
	// GateConflict is a tool entry two bindings name with different values,
	// options, severity or owner, which no decision settles (S8).
	GateConflict GateKind = "entry conflict"
	// GateZeroBy is a must or should rule that no effective binding holds
	// (planned) past the zero-by date it names. A rule with no zero-by has
	// none to pass.
	GateZeroBy GateKind = "planned past its zero-by"
	// GateUnmapped is an entry a tool's upstream set holds that no rule
	// explains (S7, S47).
	GateUnmapped GateKind = "unmapped tool entry"
	// GateOldList is a tool's upstream list read from a version older than the
	// newest the tested set names.
	GateOldList GateKind = "upstream list older than the tested version"
	// GateNoAdapter is a binding to a tool no installed plugin serves, which
	// the identity does not list as hand-written.
	GateNoAdapter GateKind = "binding with no adapter"
	// GateOutOfRange is a bound tool whose version the tested set names
	// outside the tool versions its plugin serves.
	GateOutOfRange GateKind = "entry outside the adapter's tool range"
	// GatePreset is a committed preset file that is not what the book
	// generates: regenerating it would leave a diff (supply.provenance.4).
	GatePreset GateKind = "generated preset differs"
	// GateRefused is an entry the plugin of its tool refused to write into a
	// preset: the plugin's first refusal of the run.
	GateRefused GateKind = "plugin refused an entry"
)

// LinkKinds are the kinds of the link's findings, in the order a listing
// groups them.
func LinkKinds() []GateKind {
	return []GateKind{GateConflict, GateZeroBy, GateUnmapped, GateNoAdapter, GateOutOfRange, GatePreset, GateRefused, GateOldList}
}

// LinkCheck is the id a SARIF result of a link finding of kind carries,
// listed once in the tool's checks, and "" for a kind that is not the link's.
// Each is the check's own id, not a rulebook rule, and is here so the core
// and the commands hold no rule id in a string (arch.ports.2).
func LinkCheck(kind GateKind) string {
	i := slices.Index(LinkKinds(), kind)
	if i < 0 {
		return ""
	}
	return EnginePart + ".link." + strconv.Itoa(i+1)
}

// GateKinds are the kinds in the order a listing groups them: the history's,
// then the link's.
func GateKinds() []GateKind {
	return append([]GateKind{GateBook, GateRestarted, GateRewritten, GateBroken, GateGap, GateUnreadable, GateTwice, GateDiverged, GateUnrecorded, GateGovernance, GateLoosened, GateTrial}, LinkKinds()...)
}

// GateFinding is one finding of the gate. Its Finding says what it is about
// and the line that mends it; Rule is the rule it concerns, "" for one about
// no one rule.
type GateFinding struct {
	Kind GateKind `json:"kind"`
	Rule RuleID   `json:"rule,omitempty"`
	Finding
	// Advisory says this one finding of a kind that fails a project's check
	// is only printed: its rule is no must rule in force, what it says is
	// missing is not what holds the project, or nothing is installed and the
	// check was not run with --ci.
	Advisory bool `json:"-"`
	// Asked says the run named this finding's kind with --fail-on, so it ends
	// the check whatever its rule is.
	Asked bool `json:"-"`
	// New says this finding is of a weaker line the project's record does not
	// hold: it fails a check whatever its rule's strength, a trial rule's
	// apart.
	New bool `json:"-"`
	// Recorded says the project's record holds the weaker line this finding is
	// of: it is listed whatever its rule is, and --fail-on does not name it.
	Recorded bool `json:"-"`
	// Counts is how many rules a finding that lists several stands for, 0 on
	// every other.
	Counts int `json:"-"`
}

// failingKinds are the kinds of a project's check that end it on findings;
// every other kind of ProjectKinds it lists and ends done on (S40), unless the
// run names it with --fail-on. A test
// names each kind's side, so a new kind cannot pass in silence.
func failingKinds() []GateKind {
	return []GateKind{GateToolConfig, GateTierContract, GateExemption, GateNames, GateTrackedFiles,
		GateWithdrawn, GateExpiredWaiver, GateOrphanedWaiver, GateWaiverSuppression, GateUpgradeOwed,
		GateInstalledFileDiffers, GateProjectCheckMissing,
		GateRenderingEdited, GateRenderingMissing, GateWiringMissing, GatePlacedOutOfDate, GateNotJudged,
		GateRecordedRunRefused, GateRecordedRunFault, GateRecordedRunMissing, GateRecordedAskWeakened,
		GateCheckPublisher, GatePackageNotTaken, GateLockChanged, GateNoBuildInstalled, GatePackageNotThere,
		GateReleaseNotHeld, GateRenderingLeftOut, GateRequiredField, GateLockedRule}
}

// Fails says whether f ends a project's check on findings. It alone decides:
// the ending, the headings, the documents and the listing all ask it.
func (f GateFinding) Fails() bool {
	return f.Asked || !f.Advisory && slices.Contains(failingKinds(), f.Kind)
}

// SoftenedKinds are the kinds that end a check for a must rule in force and
// are only listed for a should or may rule and a rule on trial (S40), but for a
// new weaker line, which a should or may rule ends on too (New).
func SoftenedKinds() []GateKind {
	return []GateKind{GateToolConfig, GateTierContract, GateProjectCheckMissing, GateNotJudged,
		GateRecordedRunRefused, GateRecordedRunFault, GateRecordedAskWeakened}
}

// Unavailable is a value the gate does not give, null with the reason
// (cli.output.9).
type Unavailable struct {
	// Name is what the value would be, as the listing names it.
	Name string `json:"name"`
	// Value is always null.
	Value *struct{} `json:"value"`
	// Reason says why it is not given.
	Reason string `json:"reason"`
}

// RulebookCheck is gragas check in a rulebook (S14, S40): validate's
// findings of the working folder, then the gate's over HEAD's history
// against the merge base of HEAD and the base ref the settings name.
type RulebookCheck struct {
	// Validation is validate's, of the working folder.
	Validation Validation
	// BaseRef is the base ref as the settings name it, and Base the full
	// object name of the merge base of it and HEAD.
	BaseRef, Base string
	// Releases is how many release tags the clone held, of the form a release
	// tags its commit in; 0 is a clone fetched without them, or a rulebook
	// never released.
	Releases int
	// Presets is how many committed preset files the link compared with what
	// the book generates; 0 is a book that generates none, said so.
	Presets int
	// NoPresetsKept says the rulebook keeps no generated preset in its tree,
	// so Presets counts no comparison.
	NoPresetsKept bool
	// Gate is the gate's findings, in the order of GateKinds.
	Gate []GateFinding
	// Proof is the proof findings of the rulebook's proof grid, ordered by
	// kind and then by rule and binding (proof.Classify).
	Proof []GateFinding
	// Unavailable are the gate's values this build cannot give yet.
	Unavailable []Unavailable
}

// Word is how check ends in a rulebook: findings when validate, the gate or
// the proof grid found one, otherwise done. A notice never changes it, and nor
// does a stale export, which is listed (S40).
func (c RulebookCheck) Word() Word {
	if slices.ContainsFunc(c.Gate, func(f GateFinding) bool { return f.Kind != GateRenderingStale }) || len(c.Proof) > 0 {
		return Findings
	}
	return c.Validation.Word()
}

// The kinds of a finding of the project check: a closed set,
// declared once here and listed by ProjectKinds, which the lists of what
// fails a check and the tests read. They are the kinds of GateFinding that CheckProject sets;
// the rulebook's gate keeps GateKinds.
const (
	// GateToolConfig is a tool's config that holds a rule's binding weaker than
	// the rule says, or does not hold it at all.
	GateToolConfig GateKind = "tool-config"
	// GateTierContract is a finding of the tier contract: a tier that does not
	// run what the rules say it runs, or a scope that lost must rules since the
	// merge base.
	GateTierContract GateKind = "tier-contract"
	// GateExemption is a row of the project's exemptions that is expired, names
	// a retired rule, or names no rule.
	GateExemption GateKind = "exemption"
	// GateNames is a name of the private names list in a tracked file, in its
	// path, in a commit message of the range or in a text handed in.
	// The finding says where, never the name.
	GateNames GateKind = "names"
	// GateTrackedFiles is a tracked file that is a symbolic link, or tracked
	// paths that differ only by case.
	GateTrackedFiles GateKind = "tracked-files"
	// GateCounts is a debt marker or a lint directive that is new since the
	// merge base, when the count of its kind rose.
	GateCounts GateKind = "counts"
	// GateWithdrawn is a pinned release that the rulebook's withdrawn list
	// names, as fetched on this machine.
	GateWithdrawn GateKind = "withdrawn"
	// GateExpiredWaiver is a waiver of the project's that is written as expired,
	// or whose expiry is before today, and is not closed (spec 16.6).
	GateExpiredWaiver GateKind = "expired-waiver"
	// GateOrphanedWaiver is a waiver a switch could not re-key to a rule, until
	// a person closes it or re-keys it (S71).
	GateOrphanedWaiver GateKind = "orphaned-waiver"
	// GateWaiverSuppression is a suppression that no waiver is traced to: a
	// waiver whose suppression text does not carry its id, or a new ignore
	// comment on a must rule that cites no open waiver's id.
	GateWaiverSuppression GateKind = "waiver-suppression"
	// GateArchived is a pin that names a rulebook the release marks archived:
	// it takes no further changes.
	GateArchived GateKind = "archived"
	// GateUpgradeOwed is a lock that holds another release than the pin's, or
	// than an installed build's: the pin or the package moved and no upgrade's
	// yes has moved the lock with it. It is also a rulebook the lock holds and
	// the pin no longer names.
	GateUpgradeOwed GateKind = "upgrade-owed"
	// GateInstalledFileDiffers is a file the lock holds a digest for that the
	// project's copy holds with another digest, or does not hold: a file of the
	// release in the project's installed build, or one init placed below
	// .gragas/presets; or a placed file that is not what the release and the
	// project's own settings make now. A file that is gone is a loss of enforcement as an edited
	// one is. The CI line init prints fails on it, as on GateUpgradeOwed.
	GateInstalledFileDiffers GateKind = "installed-file-differs"
	// GateUntestedVersion is a tool the run found at a version the pinned
	// release's tested set does not hold, or one the project has installed at a
	// version its plugin does not serve, where no must rule stands on the tool.
	// It ends no check. With a must rule the version is a row of CauseVersion,
	// which ends the check not ready.
	GateUntestedVersion GateKind = "untested-version"
	// GateNoBuildInstalled is a project with a lock and no installed build of
	// the release, where a tool reads its release from one: its plugin says
	// where a build lies and builds nothing. It names those tools and says that
	// no installed file was held to the lock. It is also a release that is not in
	// the releases cache, with no package installed. It fails with --ci alone.
	GateNoBuildInstalled GateKind = "no-build-installed"
	// GateUnreadRecord is a waivers, baselines or exemptions file of a form
	// that is not read, in the project.
	GateUnreadRecord GateKind = "unread-record"
	// GateProjectCheckMissing is an entry of the checks file that holds
	// nothing: the script or the wiring it names is not there, or the project
	// has no such rule.
	GateProjectCheckMissing GateKind = "project-check-missing"
	// GateRenderingStale is an exported file whose source has moved since it
	// was written.
	GateRenderingStale GateKind = "rendering-stale"
	// GateRenderingEdited is an exported file that is not what was written,
	// or a manifest that lists what no export writes.
	GateRenderingEdited GateKind = "rendering-edited"
	// GateRenderingMissing is a file a manifest lists that is gone.
	GateRenderingMissing GateKind = "rendering-missing"
	// GateRenderingLeftOut is a folder the pin leaves out of the check of
	// exports since the merge base, with no reason.
	GateRenderingLeftOut GateKind = "rendering-left-out"
	// GateHooksNotRun is a hook of the project's that git does not start in
	// this clone.
	GateHooksNotRun GateKind = "hooks-not-run"
	// GateWiringMissing is a hook or CI line init prints that no file the
	// check looks for it in holds.
	GateWiringMissing GateKind = "wiring-missing"
	// GatePlacedOutOfDate is a placed file that is as the lock holds it, where
	// the lock's release with the project's own settings would now write
	// another.
	GatePlacedOutOfDate GateKind = "placed-file-out-of-date"
	// GateNotJudged is a rule nothing judged, or a setting of a tool's config that
	// differs from the rulebook's where no direction is known or was not read whole.
	GateNotJudged GateKind = "not-judged"
	// GateCitedRuleMissing is a rule id a Markdown file cites that no rule
	// has. A made-up concern is not seen, nor an id outside a code span.
	GateCitedRuleMissing GateKind = "cited-rule-missing"
	// GateRecordedRunRefused is a recorded run that does not show its command
	// ran on HEAD's tree and passed, or a row of the checks file that asks for
	// what no run can be held to.
	GateRecordedRunRefused GateKind = "recorded-run-refused"
	// GateRecordedRunFault is a recorded run that shows the fault its rule is
	// about.
	GateRecordedRunFault GateKind = "recorded-run-fault"
	// GateRecordedRunMissing is a must rule the project asks a recorded run
	// for and no run shows, from the run point the rule is held from.
	GateRecordedRunMissing GateKind = "recorded-run-missing"
	// GateRecordedAskWeakened is a row of the checks file that asks less of
	// its recorded run than it does at the merge base.
	GateRecordedAskWeakened GateKind = "recorded-ask-weakened"
	// GateCheckPublisher is a check of the release by a publisher the pin does
	// not name, or a release whose checks could not be held to it. It always ends the run on findings.
	GateCheckPublisher GateKind = "check-publisher"
	// GatePackageNotTaken is an installed package, at the place the lock names,
	// that is not the release the project has recorded, or that could not be
	// read whole, so it was not shown to be. The project's own tools read that
	// package, so a good copy in the releases cache does not mend it.
	GatePackageNotTaken GateKind = "package-not-taken"
	// GatePackageNotThere is a lock that names the place of an installed
	// package where nothing is: a project whose packages are not installed yet.
	// It fails with --ci alone.
	GatePackageNotThere GateKind = "package-not-there"
	// GateLockChanged is a lock whose fingerprint is not the merge base's, its
	// release and version the same, or whose gragas row lost its release or
	// holds it to other sums: one release has one fingerprint and one set of
	// sums.
	GateLockChanged GateKind = "lock-changed"
	// GateReleaseNotHeld is a tool whose CI line runs a file of the installed
	// release, and a check that could not hold that copy to the lock. It always
	// ends the run on findings.
	GateReleaseNotHeld GateKind = "release-not-held"
	// GateRequiredField is a skip, change or level line without a field the
	// project or a rulebook asks for, or one whose review_by has passed where
	// one is asked for.
	GateRequiredField GateKind = "required-field"
	// GateLockedRule is a way round a rule a rulebook locks.
	GateLockedRule GateKind = "locked-rule"
)

// ProjectKinds are the kinds of the project check, in the order a listing
// groups them.
func ProjectKinds() []GateKind {
	return []GateKind{GateToolConfig, GateTierContract, GateExemption, GateNames, GateTrackedFiles, GateCounts, GateWithdrawn,
		GateExpiredWaiver, GateOrphanedWaiver, GateWaiverSuppression,
		GateArchived, GateUpgradeOwed, GateInstalledFileDiffers, GateUntestedVersion,
		GateNoBuildInstalled, GateUnreadRecord, GateProjectCheckMissing,
		GateRenderingStale, GateRenderingEdited, GateRenderingMissing, GateWiringMissing,
		GatePlacedOutOfDate, GateNotJudged, GateCitedRuleMissing,
		GateRecordedRunRefused, GateRecordedRunFault, GateRecordedRunMissing, GateRecordedAskWeakened, GateCheckPublisher,
		GatePackageNotTaken, GatePackageNotThere, GateLockChanged, GateReleaseNotHeld,
		GateRenderingLeftOut, GateRequiredField,
		GateHooksNotRun, GateLockedRule}
}

// ProjectCheckID is the id SARIF names a finding of the project check of kind
// k by, one for each kind of ProjectKinds, and "" for a kind that is not one.
func ProjectCheckID(k GateKind) string {
	i := slices.Index(ProjectKinds(), k)
	if i < 0 {
		return ""
	}
	n := i + 1
	// a release gave 15 and 16 to kinds that are gone: they are not used again
	if n > slices.Index(ProjectKinds(), GateUntestedVersion)+1 {
		n += 2
	}
	return EnginePart + ".project." + strconv.Itoa(n)
}

// The kinds of a proof finding of check in a rulebook (S13, S32): a closed
// set, declared once here and listed by ProofKinds. proof.Classify sets them,
// from the book and the cells of its proof grid.
const (
	// GateProofFailing is a cell of a binding that failed under a tool
	// version: its bad example was not caught, or its good one was.
	GateProofFailing GateKind = "proof failing"
	// GateProofNotRun is a cell of a binding that was not run, with its
	// reason, a version of the tested set the binding has no cell for, or a
	// failed cell of a rule no tool config holds, which proves nothing.
	GateProofNotRun GateKind = "proof not run"
	// GateProofNoPair is a binding below rung 6 with no example pair to be
	// proven on.
	GateProofNoPair GateKind = "binding with no pair"
	// GateProofBelow is a cell of a binding of checker code whose reached
	// proof level is below the checker_proof the governance requires.
	GateProofBelow GateKind = "proof below governance"
)

// ProofKinds are the kinds of a proof finding, in the order a listing groups
// them.
func ProofKinds() []GateKind {
	return []GateKind{GateProofFailing, GateProofNotRun, GateProofNoPair, GateProofBelow}
}

// ProofCheck is the id SARIF names a proof finding of kind k by, one for each
// kind, and "" for a kind that is not a proof kind.
func ProofCheck(k GateKind) string {
	if i := slices.Index(ProofKinds(), k); i >= 0 {
		return EnginePart + ".proof." + strconv.Itoa(i+1)
	}
	return ""
}

// GateCause is why a row of the project check ends the run "not ready", as a
// word a caller switches on: what cures the run follows the cause. A row's
// Msg is a sentence for a person and is never read for it.
type GateCause string

// The causes, in the order of GateCauses.
const (
	// CausePlugin: a harness plugin did not render the placed agent files, or
	// the module of a tool's plugin did not compile at its first call, so the
	// plugin was not run.
	CausePlugin GateCause = "plugin"
	// CauseTool: a tool that has bindings could not be asked.
	CauseTool GateCause = "tool"
	// CauseHistory: the repository's history could not be opened or read (no
	// git is named, git refused, or its files could not be listed or read).
	CauseHistory GateCause = "history"
	// CauseNoFiles: git tracks no file of the repository's own yet.
	CauseNoFiles GateCause = "no-tracked-file"
	// CauseBase: the merge base of HEAD and the base ref could not be found.
	CauseBase GateCause = "base"
	// CauseNamesList: the names list that is named could not be read.
	CauseNamesList GateCause = "names-list"
	// CauseText: a text the person named could not be read.
	CauseText GateCause = "text"
	// CauseFile: a file that is new or changed since the merge base could not
	// be read, or is past the read cap, so it was not counted.
	CauseFile GateCause = "file"
	// CauseBaseCopy: a file's copy at the merge base is past the read cap and
	// the file now holds a counted line, which cannot be told from an old one.
	CauseBaseCopy GateCause = "base-copy"
	// CauseConfig: a tool config changed and what it switches off cannot be
	// told.
	CauseConfig GateCause = "config"
	// CauseFolders: a must rule binds the script check, and the checks file
	// names no folder to look in.
	CauseFolders GateCause = "check-folders"
	// CauseBuild: a must rule's tool reads its release from an installed
	// build, and none was found, or loads packages that are not installed.
	CauseBuild GateCause = "installed-build"
	// CausePlaced: whether a must rule placed for a tool is in force cannot
	// be told.
	CausePlaced GateCause = "placed"
	// CauseTaskfile: the Taskfile cannot be read, so no tier was judged.
	CauseTaskfile GateCause = "taskfile"
	// CauseVersion: a must rule's tool is installed at a version its plugin
	// does not serve.
	CauseVersion GateCause = "tool-version"
	// CausePrivate: a must rule of a private rulebook was not checked in a
	// project whose pin does not say private.
	CausePrivate GateCause = "private-rulebook"
	// CauseEmptyPlace: a place the pin names takes in no tracked file, and a
	// must rule that fills from it has files it is about.
	CauseEmptyPlace GateCause = "empty-place"
)

// GateCauses is every cause, so that a table with a line for each is whole.
func GateCauses() []GateCause {
	return []GateCause{CausePlugin, CauseTool, CauseHistory, CauseNoFiles, CauseBase, CauseNamesList, CauseText, CauseFile, CauseBaseCopy, CauseConfig, CauseFolders, CauseBuild, CausePlaced, CauseTaskfile, CauseVersion, CausePrivate, CauseEmptyPlace}
}

// NotChecked is a row of the project check that says something was not
// judged. A row with a Tool names a tool that has bindings and could not be
// asked, with how many of its bindings were not judged: such a row ends the
// run "not ready", and its Cause says why. A row with no Tool (no rule binds,
// a part not taken, no names list named) is said and changes nothing, unless
// Contract is set on it.
type NotChecked struct {
	// Tool is the tool behind the row, "" for a row with none.
	Tool string `json:"tool,omitempty"`
	// Bindings is how many of the tool's bindings were not judged.
	Bindings int `json:"bindings,omitempty"`
	// Left are the rules of a tool that nothing in the project can check, nil
	// on every other row. Such a row has no Bindings and ends no run.
	Left *RulesLeft `json:"left,omitempty"`
	// Contract says the row ends the run whatever the bindings say. It is the tier contract's own for a tool it
	// reads that no rule binds, or an unreadable Taskfile would switch the contract off, and a plugin that did
	// not open with no rule of a tool to name it under, unless it is only not approved or not installed. It is also
	// the row of placed files that were not held: agent files, to what the release renders, and a tool's files
	// that the lock holds below .gragas/presets, to the release.
	Contract bool `json:"contract,omitempty"`
	// Cause is why the row ends the run not ready, "" for a row that does not.
	Cause GateCause `json:"cause,omitempty"`
	// Next is the line to type that cures this row, "" where the cause's own
	// line does.
	Next string `json:"-"`
	// Counted puts the row in the last line's "not judged": a must rule stands
	// behind it that nobody in the project can have judged.
	Counted bool `json:"-"`
	// Msg says what was not checked, and why.
	Msg string `json:"msg"`
	// Refused says the row's cause is a plugin whose module is refused.
	Refused bool `json:"-"`
	// Untracked is the file git does not track that the row is about, as a
	// word of a command line, "" where the row is about anything else.
	Untracked string `json:"-"`
}

// ConfigAt is one config of a tool that has several in the project: the folder
// it is in, "" for the root, and the rules it is held to.
type ConfigAt struct {
	Dir   string
	Rules []RuleID
}

// ProjectCheck is gragas check in a project: the findings of its tool
// configs, tier contract and exemptions, the rows the exemptions excuse, and
// what could not be judged.
type ProjectCheck struct {
	// Unreleased is the folder --try-rulebook read in the pinned release's place:
	// an answer that holds it is not of a release, and no gate may take it for
	// one. nil without the flag.
	Unreleased *UnreleasedRulebook `json:"unreleased_rulebook,omitempty"`
	// PrivateRulebooks are the pin's rulebooks that say they are private, none
	// where no rulebook does.
	PrivateRulebooks []PrivateRulebook `json:"private_rulebooks,omitempty"`
	// Findings are the findings in the order of ProjectKinds.
	Findings []GateFinding `json:"findings"`
	// Exempt says which findings an exemption row excuses, one sentence each.
	Exempt []string `json:"exempt"`
	// Claimed says of each rule in force that the pin claims for another
	// tool, one sentence a rule. No claim holds a rule.
	Claimed []string `json:"claimed,omitempty"`
	// ClaimedProven counts the rules of Claimed whose every claim has a proof
	// recorded on this machine. It moves no exit code.
	ClaimedProven int `json:"claimed_proven,omitempty"`
	// NotChecked are the rows that say something was not judged.
	NotChecked []NotChecked `json:"not_checked"`
	// MustNotInCI counts the must rules CI is not known to run: the tool that
	// holds one could not be looked for, or no workflow gragas reads is there.
	MustNotInCI int `json:"must_rules_not_known_in_ci,omitempty"`
	// Wiring are the printed wiring lines the check read the project's files
	// for, whether present or not, none when no line names a file it reads.
	Wiring []WiringSeen `json:"wiring,omitempty"`
	// Own are the entries of the project's own settings, each with how it
	// stands to the release's: information, which ends no run.
	Own []OwnEntry `json:"own,omitempty"`
	// Suppressed counts the rules the project's ignore comments and ignore
	// files silence, by rule: nil where not all of them were looked at.
	Suppressed []SuppressedRule `json:"suppressed,omitzero"`
	// OwnCounted says every tool's own lines were looked at, so Own holds
	// all of them.
	OwnCounted bool `json:"-"`
	// Names hides the listed names in a document made of this check, nil for
	// none. The fields here keep the true text, which is what was judged.
	Names interface{ Mask(string) string } `json:"-"`
	// ProjectChecks are the entries of the project's checks file, nil when it
	// has none.
	ProjectChecks []HeldRow `json:"project_checks,omitzero"`
	// Recorded are the rules held to the project's recorded runs, nil when the
	// rulebook has none a run shows.
	Recorded []RecordedRow `json:"-"`
	// FileSets are the file sets the check judged, nil when there is none.
	FileSets []FileSetRow `json:"file_sets,omitempty"`
	// Unmatched are the exceptions of a tool's config that are weaker than the
	// rulebook's, or not judged, and match no tracked file today.
	Unmatched []string `json:"unmatched,omitempty"`
	// Given are the exceptions held because they lie inside the owner the
	// project names.
	Given []string `json:"given,omitempty"`
	// RunShown are the lines that run a tool with the file of the rules only
	// reported, each after its tool.
	RunShown []string `json:"run_shown,omitempty"`
	// Nested are the folders below the pin's that are projects of their own,
	// which the check read no manifest or config set of. The document names
	// each in a row of NotChecked; this is what the closing line counts.
	Nested []string `json:"-"`
	// Unread are the must rules a check could not judge for want of an
	// installed build, because a tool's build failed, or because a tool is
	// installed at a version its plugin does not serve, which the closing line
	// counts.
	Unread []RuleID `json:"-"`
	// NotInstalled is set where the release should be installed here and is not.
	NotInstalled *NotInstalled `json:"nothing_installed,omitempty"`
	// Holds is how far the project holds its rules, as this check found it;
	// nil when not every tool's plugin could be asked.
	Holds *HoldsRecord `json:"-"`
	// Listed is each rule once with its state, as Holds counts them; nil where
	// Holds is.
	Listed []ListedRule `json:"-"`
	// PinRulebook and PinVersion are the pin the list was made under.
	PinRulebook string `json:"-"`
	PinVersion  string `json:"-"`
	// ListedSince is what Listed is narrowed to; nil for the whole list.
	ListedSince *ListedSince `json:"-"`
}

// PrivateRulebook is one followed rulebook that says it is private.
type PrivateRulebook struct {
	Rulebook string `json:"rulebook"`
	// TextsLeftOut is true where the project's pin is not marked private, so
	// none of the rulebook's texts is written or printed there.
	TextsLeftOut bool `json:"texts_left_out"`
}

// NotInstalled is a check that found nothing of the release where the project
// should have it installed.
type NotInstalled struct {
	// Said is the sentence the run says first.
	Said string `json:"said"`
	// NoRule is true where the release could not be read, so no rule was checked.
	NoRule bool `json:"no_rule_checked"`
	// Next is the line that mends it, "" where none is known.
	Next string `json:"next,omitempty"`
}

// SuppressedRule is how often a project silences one rule in its tools' own
// comments and ignore files.
type SuppressedRule struct {
	Rule RuleID `json:"rule"`
	// Count is all of them, Uncited those no waiver clears.
	Count   int `json:"count"`
	Uncited int `json:"uncited"`
}

// OwnWord is how an entry of a project's own settings stands to the release's.
type OwnWord string

const (
	// OwnAdded is an entry the release does not have, or has off, or one more
	// of an entry it has.
	OwnAdded OwnWord = "added"
	// OwnDiffers is one the release has with another severity, value or
	// options.
	OwnDiffers OwnWord = "differs"
	// OwnWeaker is one the release has on that the project has with a lower
	// severity, or with a value the tool's plugin ranks weaker.
	OwnWeaker OwnWord = "weaker"
	// OwnCovered is one the release holds already.
	OwnCovered OwnWord = "covered"
	// OwnTwice is a line without effect, for the project's own files set the
	// same thing again.
	OwnTwice OwnWord = "twice"
	// OwnUnjudged is one the tool's plugin can't rank against the release's.
	OwnUnjudged OwnWord = "unjudged"
)

// OwnEntry is one entry of a tool that a project's own settings hold.
type OwnEntry struct {
	// File is the project's settings file, by its path from the root.
	File string `json:"file"`
	// Line is the line of the file the entry stands on.
	Line int    `json:"-"`
	Tool string `json:"tool"`
	// Key is the entry's key as the tool's plugin gives it.
	Key  string  `json:"key"`
	On   bool    `json:"on"`
	Word OwnWord `json:"word"`
	// Severity, Value and Options are the entry's, the last two as canonical
	// JSON, "" for one it does not have.
	Severity string `json:"severity,omitempty"`
	Value    string `json:"value,omitempty"`
	Options  string `json:"options,omitempty"`
	// Msg says it as a line for a person, control characters escaped.
	Msg string `json:"msg"`
}

// Unjudged are the rows of NotChecked that end the run: a row marked
// Contract, and one of a tool with at least one binding not judged. A tool no
// rule binds leaves a row that says so and ends nothing.
func (p ProjectCheck) Unjudged() []NotChecked {
	var out []NotChecked
	for _, n := range p.NotChecked {
		if n.Contract || n.Tool != "" && n.Bindings > 0 {
			out = append(out, n)
		}
	}
	return out
}

// Word is how check ends in a project: not ready when a tool with bindings
// was not checked or a row is the tier contract's own, as the row of agent
// files that were not held is, whatever else was found; findings when one of them fails it
// (GateFinding.Fails); otherwise done.
func (p ProjectCheck) Word() Word {
	switch {
	case len(p.Unjudged()) > 0:
		return NotReady
	case slices.ContainsFunc(p.Findings, GateFinding.Fails):
		return Findings
	}
	return Done
}

// NotJudged is how much the check did not judge, the last line's own number:
// each setting that differs in no known direction, each must rule nothing
// judged, and each a missing build left unread, those of a tool outside its
// plugin's versions too.
func (p ProjectCheck) NotJudged() int {
	n := len(p.Unread)
	for _, row := range p.NotChecked {
		if row.Counted {
			n++
		}
	}
	for _, f := range p.Findings {
		if f.Kind == GateNotJudged {
			n += max(1, f.Counts)
		}
	}
	return n
}
