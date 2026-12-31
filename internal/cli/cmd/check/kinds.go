package check

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/model"
)

// failOnFlag is the flag that names a kind of finding check only lists, and
// ends the run on findings where it finds one.
const failOnFlag = "fail-on"

// failOnOf is the kinds --fail-on names, each once and in the order of
// model.ProjectKinds. A value that is no such kind is a usage error, a comma
// list among them. The error lists the kinds and never the value: what stands
// where a kind should may be anything, a login too.
func failOnOf(cmd *cobra.Command) ([]model.GateKind, error) {
	typed, err := cmd.Flags().GetStringArray(failOnFlag)
	if err != nil {
		return nil, fmt.Errorf("read %s flag: %w", failOnFlag, err)
	}
	for _, v := range typed {
		if !slices.Contains(model.ProjectKinds(), model.GateKind(v)) {
			return nil, errors.New("--" + failOnFlag + " takes one kind of finding, and is given again for another: the kinds are " + kindList(model.ProjectKinds()))
		}
	}
	return slices.DeleteFunc(model.ProjectKinds(), func(k model.GateKind) bool { return !slices.Contains(typed, string(k)) }), nil
}

func kindList(kinds []model.GateKind) string {
	words := make([]string, len(kinds))
	for i, k := range kinds {
		words[i] = string(k)
	}
	return strings.Join(words, ", ")
}

// findingsLine is the line that shows the findings a list of rules ended on:
// without the kinds the run named it could end done.
func findingsLine(failOn []model.GateKind) string {
	words := []string{"gragas check"}
	for _, k := range failOn {
		words = append(words, "--"+failOnFlag, string(k))
	}
	return strings.Join(words, " ")
}

// kindWords is what the help says a finding of k is, "" for a kind with no
// words, which a test refuses.
func kindWords(k model.GateKind) string {
	return map[model.GateKind]string{
		model.GateToolConfig:           "a rule switched off, weaker or without its linter entry; for a should or may rule too, a weaker line of your linter files that .gragas/baseline.jsonl does not hold",
		model.GateTierContract:         "a tier that does not run what the rules say, a unit that names no kind where a rule needs one, or a tag taken out with must rules since the merge base",
		model.GateExemption:            "an exemption past its day or of no rule, or a file of them that can't be read",
		model.GateNames:                "a listed name in a tracked file, a path or a commit message",
		model.GateTrackedFiles:         "a tracked link, paths that differ by case alone, a tracked state file, or a layout or place that is not kept or was taken out",
		model.GateCounts:               "a new debt marker or lint directive",
		model.GateWithdrawn:            "a pinned release that was withdrawn",
		model.GateExpiredWaiver:        "a waiver, which is a skip line of the pin, past its day",
		model.GateOrphanedWaiver:       "a skip line of the pin with no rule after a switch, of a tag still in play, or for a path that is not in the project",
		model.GateWaiverSuppression:    "a suppression without its waiver's id",
		model.GateArchived:             "a pin of an archived rulebook",
		model.GateUpgradeOwed:          "a pin moved without its lock",
		model.GateInstalledFileDiffers: "a placed or installed file missing or edited",
		model.GateUntestedVersion:      "a tool version outside the tested set, or outside the plugin's where no must rule stands on the tool",
		model.GateNoBuildInstalled:     "no installed build of the release",
		model.GateUnreadRecord:         "a record file that is no longer read",
		model.GateProjectCheckMissing:  "a project check whose script or wiring is gone",
		model.GateRenderingStale:       "an exported file whose source moved",
		model.GateRenderingEdited:      "an exported file that was edited",
		model.GateRenderingMissing:     "an exported file that is gone",
		model.GateRenderingLeftOut:     "a folder of exports left out since the merge base with no reason",
		model.GateRequiredField:        "a line of skip, change or level without a field that is asked for, or past a review_by that is asked for",
		model.GateHooksNotRun:          "a hook of the project's that git does not start in this clone; not asked on CI",
		model.GateLockedRule:           "a rule a rulebook locks, not taken, skipped, waived, lowered, loosened, weakened, waiting or replaced",
		model.GateWiringMissing:        "the CI line missing or taken out, or a tool's CI step, a tool's config or the approval of a plugin on CI",
		model.GatePlacedOutOfDate:      "a placed file the settings would now write otherwise",
		model.GateNotJudged:            "a setting that was not judged, or, where the variable CI is set, no merge base",
		model.GateCitedRuleMissing:     "a cited rule id that no rule has",
		model.GateRecordedRunRefused:   "a recorded run that is refused",
		model.GateRecordedRunFault:     "a recorded run that shows the fault",
		model.GateRecordedRunMissing:   "a recorded run a must rule asks for is missing",
		model.GateRecordedAskWeakened:  "a row that asks less of a run than at the merge base (for any rule where the rulebook is a folder of the repository)",
		model.GateCheckPublisher:       "a check whose publisher the pin does not name",
		model.GatePackageNotTaken:      "an installed package that is not the lock's release",
		model.GatePackageNotThere:      "no package at the place the lock names",
		model.GateLockChanged:          "another fingerprint for the same release",
		model.GateReleaseNotHeld:       "a CI line runs a file of a copy that could not be held to the lock",
	}[k]
}

// withCI are the kinds that end a check run with --ci and are only listed
// without it.
func withCI() []model.GateKind {
	return []model.GateKind{model.GateNoBuildInstalled, model.GatePackageNotThere}
}

// kindsLong is the help's two lists of kinds, made from what the code ends a
// check on (model.GateFinding.Fails).
func kindsLong() string {
	ends := []string{"Ends findings, exit 1 (* for a must rule in force):"}
	listed := []string{"Listed, ends 0 unless --" + failOnFlag + " names it:",
		item(kindList(model.SoftenedKinds()) + ": for a should or may rule or a rule on trial"),
		item(string(model.GateToolConfig) + ": for any rule, a weaker line .gragas/baseline.jsonl holds, which --" + failOnFlag + " does not end on"),
		item(string(model.GateWiringMissing) + ": for a hook line, and where gragas reads no CI file"),
		item(kindList(withCI()) + ": without --ci")}
	for _, k := range model.ProjectKinds() {
		name := string(k)
		switch {
		case !model.GateFinding{Kind: k}.Fails():
			listed = append(listed, item(name+": "+kindWords(k)))
			continue
		case slices.Contains(model.SoftenedKinds(), k):
			name += " *"
		case slices.Contains(withCI(), k):
			name += " (with --ci)"
		}
		ends = append(ends, item(name+": "+kindWords(k)))
	}
	return strings.Join(ends, "\n") + "\n\n" + strings.Join(listed, "\n") + `
A stricter setting is no finding: it is listed among the
project's own settings.`
}

// helpWidth is the width the lines of check's help keep.
const helpWidth = 60

// item is a row of a list in the help, its further lines set in.
func item(text string) string {
	line, out := "-", ""
	for word := range strings.FieldsSeq(text) {
		if len(line)+1+len(word) > helpWidth {
			out, line = out+line+"\n", " "
		}
		line += " " + word
	}
	return out + line
}

// failOnUsage is what the help says of the flag.
const failOnUsage = "end findings on a kind check only lists (repeatable): see the two lists above"

// addFailOn gives c the flag. An array, not a slice: pflag cuts a slice's value
// at each comma.
func addFailOn(c *cobra.Command) {
	c.Flags().StringArray(failOnFlag, nil, failOnUsage)
}

// failOnOutside is why the flag is refused where there is no project.
const failOnOutside = "--" + failOnFlag + " is for a project: this folder is not one"
