package contract

import "github.com/birdtable/gragas/internal/model"

// projectText is the sentence SARIF shows beside the check of the project
// kind k.
func projectText(k model.GateKind) string {
	switch k {
	case model.GateToolConfig:
		return "A tool's config holds a rule's binding weaker than the rule says, or not at all"
	case model.GateTierContract:
		return "A tier does not run what the rules say it runs, or a tag was taken out with must rules since the merge base"
	case model.GateExemption:
		return "An exemption is expired, names a retired rule, or names no rule"
	case model.GateNames:
		return "A name of the private names list is in a tracked file, a path or a commit message"
	case model.GateTrackedFiles:
		return "A tracked file is a symbolic link, or tracked paths differ only by case"
	case model.GateCounts:
		return "A debt marker or a lint directive is new since the merge base"
	case model.GateWithdrawn:
		return "The pinned release is on the rulebook's withdrawn list, as fetched on this machine"
	case model.GateExpiredWaiver:
		return "A waiver is written as expired, or its expiry is before the run's date"
	case model.GateOrphanedWaiver:
		return "A switch could not re-key a waiver to a rule of the new rulebook"
	case model.GateWaiverSuppression:
		return "A waiver's suppression text does not carry its id, or a new ignore comment on a must rule cites no open waiver's id"
	case model.GateArchived:
		return "The pinned rulebook is archived: it takes no further changes"
	case model.GateInstalledFileDiffers:
		return "An installed file, of the release's build or below .gragas/presets, does not have the digest the lock holds for it, or is gone"
	case model.GateUntestedVersion:
		return "A tool runs at a version the pinned release's tested set does not hold, or is installed at one its plugin does not serve"
	case model.GateNoBuildInstalled:
		return "The project has a lock and no installed build of the release, so no installed file was held to the lock"
	case model.GatePackageNotTaken:
		return "The installed package the lock names is not the recorded release, or could not be read whole, and the project's tools read it"
	case model.GatePackageNotThere:
		return "The lock names the place of an installed package, and nothing is there"
	case model.GatePlacedOutOfDate:
		return "A placed file is as gragas placed it, and the lock's release would now write another"
	case model.GateNotJudged:
		return "A rule that nothing judged, or a setting of a tool's config that is not judged: it differs from the rulebook's in no known direction or was not read whole"
	case model.GateUnreadRecord:
		return "A waivers or baselines file of an earlier gragas is no longer read"
	case model.GateProjectCheckMissing:
		return "A check the project names as its own for a rule is not where it says, or names no rule of the project"
	case model.GateRenderingStale:
		return "An exported file's source has moved since it was written"
	case model.GateRenderingEdited:
		return "An exported file is not what was written, or its manifest lists what no export writes"
	case model.GateCitedRuleMissing:
		return "A rule id a Markdown file cites in a code span that no rule has; a made-up concern is not seen"
	case model.GateCheckPublisher:
		return "A check of the release is by a publisher the project's pin does not name, or the release's checks could not be held to it"
	case model.GateRenderingMissing:
		return "A file a rendering manifest lists is gone"
	case model.GateWiringMissing:
		return "A hook or CI line that init prints is in none of the files it is looked for in"
	default:
		return lockText(k)
	}
}

// lockText is projectText for the kinds that hold the lock to another record,
// and recordedText for the rest.
func lockText(k model.GateKind) string {
	switch k {
	case model.GateLockedRule:
		return "A way round a rule that a rulebook locks"
	case model.GateRequiredField:
		return "A line of the project lacks a field that is asked for, or its review_by has passed"
	case model.GateHooksNotRun:
		return "A hook of the project's is one git does not start in this clone"
	case model.GateRenderingLeftOut:
		return "A folder the pin leaves out of the check of exports since the merge base gives no reason"
	case model.GateUpgradeOwed:
		return "The lock holds another release than the pin, or a rulebook the pin no longer names"
	case model.GateReleaseNotHeld:
		return "A tool's CI line runs a file of the installed release, and that copy could not be held to the lock"
	case model.GateLockChanged:
		return "The lock holds its release to another fingerprint than at the merge base, and one release has one fingerprint"
	default:
		return recordedText(k)
	}
}

// recordedText is projectText for the kinds of a recorded run, and empty for a kind that has no sentence.
func recordedText(k model.GateKind) string {
	switch k {
	case model.GateRecordedRunRefused:
		return "A recorded run does not show that its command ran on HEAD's tree and passed, or a row of the checks file asks for what no run can be held to"
	case model.GateRecordedRunFault:
		return "A recorded run shows the fault its rule is about"
	case model.GateRecordedRunMissing:
		return "The project asks for a recorded run of a rule, and no run shows the rule"
	case model.GateRecordedAskWeakened:
		return "A row of the checks file asks less of its recorded run than it does at the merge base"
	default:
		return ""
	}
}

// ProjectChecks are the checks of the project's findings, one for each kind
// of model.ProjectKinds, in that order, for a Tool that lists them.
func ProjectChecks() []Check {
	kinds := model.ProjectKinds()
	out := make([]Check, 0, len(kinds))
	for _, k := range kinds {
		out = append(out, Check{ID: model.ProjectCheckID(k), Text: projectText(k)})
	}
	return out
}

// ProjectResults are the findings of the project check as SARIF results:
// each under the check of its kind, at its file and line, with its message
// and fix, and one the check only lists as a notice. A finding of a kind that is not a project kind names no check, and
// EncodeFindings refuses it.
func ProjectResults(found []model.GateFinding) []Result {
	out := kindResults(found, model.ProjectCheckID)
	for i, f := range found {
		out[i].Notice = !f.Fails()
	}
	return out
}
