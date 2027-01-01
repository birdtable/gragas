package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/spf13/cobra"
)

// runPointFlag is the flag that names where in the work a project check runs.
const runPointFlag = "run-point"

// runPointOf is the run point --run-point names, "" where the flag is not
// given. An empty value, or one not of model.RunPoints, is a usage error.
func runPointOf(cmd *cobra.Command) (model.RunPoint, error) {
	f := cmd.Flags().Lookup(runPointFlag)
	if f == nil || !f.Changed {
		return "", nil
	}
	v, err := cmd.Flags().GetString(runPointFlag)
	if err != nil {
		return "", fmt.Errorf("read run-point flag: %w", err)
	}
	if !slices.Contains(model.RunPoints(), model.RunPoint(v)) {
		return "", fmt.Errorf("--%s names %q, which is no run point: %s", runPointFlag, coreapi.ShownPieces([]string{v}, []string{v})[0], kit.RunPointList())
	}
	return model.RunPoint(v), nil
}

// ciFlag says the run is a CI job's. It is typed, and read from no variable.
const ciFlag = "ci"

// runOf is what the command line says of a project's check.
func runOf(cmd *cobra.Command) (kit.CheckRun, error) {
	at, err := runPointOf(cmd)
	if err != nil {
		return kit.CheckRun{}, err
	}
	ci, err := cmd.Flags().GetBool(ciFlag)
	if err != nil {
		return kit.CheckRun{}, fmt.Errorf("read ci flag: %w", err)
	}
	since, err := cmd.Flags().GetString(sinceFlag)
	if err != nil {
		return kit.CheckRun{}, fmt.Errorf("read since flag: %w", err)
	}
	failOn, err := failOnOf(cmd)
	if err != nil {
		return kit.CheckRun{}, err
	}
	return kit.CheckRun{At: at, CI: ci, Since: since, FailOn: failOn}, nil
}

// listing is whether the run lists the rules, and the kinds it named with
// --fail-on, which the line to the findings repeats.
type listing struct {
	asked  bool
	failOn []model.GateKind
}

// runProject ends check below a pin on what the core found: not ready when a
// tool with bindings could not be asked (whatever else was found), findings
// when one of them fails it (S40), otherwise done with the findings listed.
func runProject(s kit.Session, p model.ProjectCheck, ref *model.Refusal, err error, list listing) int {
	switch {
	case err != nil:
		return notReady(s, err)
	case ref != nil:
		return s.End(kit.Ending{Word: ref.Word(), What: ref.Observed(), Steps: ref.Steps()})
	}
	word := p.Word()
	// every form says the masked copy; the word was decided on the true text
	p = coreapi.MaskedProject(p)
	what := projectSaid(p)
	if word == model.NotReady {
		what = unjudged(p) + "; " + what
	}
	end := kit.Ending{Word: word, What: what}
	if p.NotInstalled != nil {
		end.Next = p.NotInstalled.Next
	}
	if word == model.NotReady {
		var because string
		end.Next, because = nextOf(p)
		if because != "" {
			end.What += "; " + because
		}
	}
	if s.JSON() && list.asked {
		if p.Listed != nil {
			doc, err := coreapi.RulesDocument(p)
			if err != nil {
				return s.End(kit.Ending{Word: model.Failed, What: "the rules could not be listed: " + err.Error(), Steps: model.StepsOf(err)})
			}
			s.Encoded(doc)
		}
		return s.End(end) // draws nothing under --json
	}
	if s.JSON() {
		s.Document(coreapi.ProjectDocOf(p, word))
		return s.End(end) // draws nothing under --json
	}
	if s.SARIF() {
		doc, err := coreapi.ProjectSARIF(p, s.Build().Version)
		if err != nil {
			return s.End(kit.Ending{Word: model.Failed, What: "the findings could not be written as SARIF: " + err.Error(), Steps: model.StepsOf(err)})
		}
		s.Encoded(doc)
		return s.End(end) // on standard error under --sarif
	}
	end.Lead = projectLead(p)
	if list.asked {
		end.Lead = listedLead(p.Listed, narrowed(p))
		if word == model.Findings {
			// the list shows no finding, so the line that does is named
			end.Next = findingsLine(list.failOn)
		}
	}
	return s.End(end)
}

// projectSaid is the sentence beside the closing word. One that found nothing
// installed begins with that, and one that checked no rule counts nothing.
func projectSaid(p model.ProjectCheck) string {
	switch missing := p.NotInstalled; {
	case missing == nil:
		return countsSaid(p)
	case missing.NoRule:
		return missing.Said
	default:
		return missing.Said + "; " + countsSaid(p)
	}
}

// countsSaid is what a check counted.
func countsSaid(p model.ProjectCheck) string {
	said := fmt.Sprintf("%s, %s exempt, %s not checked, %s not judged", model.Plural(len(p.Findings), "finding"), model.Count(len(p.Exempt)),
		model.Count(len(p.NotChecked)), model.Count(p.NotJudged()))
	if n := len(p.Claimed); n > 0 {
		said += ", " + model.Plural(n, "rule") + " claimed, not checked by gragas"
		if p.ClaimedProven > 0 {
			said += ", " + model.Count(p.ClaimedProven) + " of them proven"
		}
	}
	if n, must := p.Left(false); n > 0 {
		said += fmt.Sprintf(", %s not checked for want of a plugin in the release, %s of them MUST", model.Plural(n, "rule"), model.Count(must))
	}
	if n, must := p.Left(true); n > 0 {
		said += fmt.Sprintf(", %s not for this project's parts, %s of them MUST", model.Plural(n, "rule"), model.Count(must))
	}
	if n := p.MustNotInCI; n > 0 {
		said += ", " + model.Plural(n, "MUST rule") + " not known to run in CI"
	}
	switch n := len(p.Unmatched); n {
	case 0:
	case 1:
		said += ", 1 exception matches no tracked file today"
	default:
		said += ", " + model.Count(n) + " exceptions match no tracked file today"
	}
	if n := len(model.RecordedUnchecked(p.Recorded)); n > 0 {
		said += ", " + model.Plural(n, "rule") + " with no recorded run that shows it"
	}
	switch n := len(p.Nested); n {
	case 0:
		return said
	case 1:
		return said + ", 1 project of its own not checked here"
	default:
		return said + ", " + model.Count(n) + " projects of their own not checked here"
	}
}

// unjudged names each tool that was not checked and how many of its bindings
// were not judged.
func unjudged(p model.ProjectCheck) string {
	rows := p.Unjudged()
	var words []string
	for _, n := range rows {
		word := "the agent files not held"
		if n.Tool != "" {
			word = fmt.Sprintf("%s: %s not judged", n.Tool, model.Plural(n.Bindings, "binding"))
		}
		if !slices.Contains(words, word) {
			words = append(words, word)
		}
	}
	return strings.Join(words, "; ")
}

// projectLead is the listing above the closing word: the findings that end the
// check, then those it only lists, each with its kind, what the project's own
// checks hold, the exempt rows, each row that says something was not checked, then
// what the project's own settings add to the files a release places.
func projectLead(p model.ProjectCheck) []model.Block {
	out := kit.Tried(p.Unreleased)
	if p.NotInstalled != nil {
		out = append(out, model.Note{Text: p.NotInstalled.Said})
	}
	out = append(out, findingBlocks(p.Findings)...)
	out = append(out, kit.HeldBlocks(p.ProjectChecks)...)
	out = append(out, recordedBlocks(p.Recorded)...)
	if len(p.FileSets) > 0 {
		items := make([]string, len(p.FileSets))
		for i, s := range p.FileSets {
			items[i] = fmt.Sprintf("%s: the set of %s matched %s", s.Rule, s.In, model.Plural(s.Folders, "folder"))
		}
		out = append(out, model.Heading{Text: "File sets"}, model.List{Items: items})
	}
	if len(p.Exempt) > 0 {
		out = append(out, model.Heading{Text: "Exempt"}, model.List{Items: slices.Clone(p.Exempt)})
	}
	if len(p.Claimed) > 0 {
		out = append(out, model.Heading{Text: "Claimed, not checked by gragas"}, model.List{Items: slices.Clone(p.Claimed)})
	}
	if len(p.Given) > 0 {
		out = append(out, model.Heading{Text: "Given to an owner"}, model.List{Items: slices.Clone(p.Given)})
	}
	if len(p.RunShown) > 0 {
		// pasted into a shell: a broken line would run as two
		lines := make([]string, len(p.RunShown))
		for i, line := range p.RunShown {
			lines[i] = "  " + line
		}
		out = append(out, model.Heading{Text: "Run with the rules only reported"}, model.Copied{Lines: lines, Whole: true})
	}
	if len(p.NotChecked) > 0 {
		items := make([]string, len(p.NotChecked))
		for i, n := range p.NotChecked {
			items[i] = n.Msg
			switch {
			case n.Left != nil:
				items[i] = fmt.Sprintf("%s (%s, %s MUST): %s", n.Tool, model.Plural(len(n.Left.Rules), "rule"), model.Count(len(n.Left.MustRules)), n.Msg)
			case n.Tool != "":
				items[i] = fmt.Sprintf("%s (%s): %s", n.Tool, model.Plural(n.Bindings, "binding"), n.Msg)
			}
		}
		out = append(out, model.Heading{Text: "Not checked"}, model.List{Items: items})
	}
	out = append(out, ownBlocks(p.Own)...)
	if len(p.Suppressed) > 0 {
		items := make([]string, len(p.Suppressed))
		for i, r := range p.Suppressed {
			items[i] = fmt.Sprintf("%s: %d, %d with no waiver", r.Rule, r.Count, r.Uncited)
		}
		out = append(out, model.Heading{Text: "Suppressions by rule"}, model.List{Items: items})
	}
	return out
}

// findingBlocks lists the findings that end the check, then those it only
// lists.
func findingBlocks(found []model.GateFinding) []model.Block {
	var out []model.Block
	var ends, listed []model.GateFinding
	for _, f := range found {
		if f.Fails() {
			ends = append(ends, f)
		} else {
			listed = append(listed, f)
		}
	}
	if len(ends) > 0 {
		out = append(out, model.Heading{Text: "Findings that end the check"})
		out = append(out, pasted(ends)...)
	}
	if len(listed) > 0 {
		out = append(out, model.Heading{Text: "Listed only"})
		out = append(out, pasted(listed)...)
	}
	return out
}

// ownBlocks lists the project's own lines by group, in the order a person
// would act on them, each headed by what they do.
func ownBlocks(own []model.OwnEntry) []model.Block {
	groups := []struct {
		word model.OwnWord
		text string
	}{
		{model.OwnWeaker, "weaker than the release's: fix it, or record a waiver"},
		{model.OwnAdded, "no rule explains it: make it a rule of the rulebook or of the project, or drop it"},
		{model.OwnTwice, "set twice: keep one of the two"},
		{model.OwnCovered, "the same as the release's: delete the line"},
		{model.OwnDiffers, "stricter than the release's: keep it"},
		{model.OwnUnjudged, "not judged: see the findings"},
	}
	var out []model.Block
	for _, g := range groups {
		var items []string
		for _, e := range own {
			if e.Word == g.word {
				items = append(items, e.Msg)
			}
		}
		if len(items) > 0 {
			out = append(out, model.Heading{Text: fmt.Sprintf("The project's own settings, %s (%d)", g.text, len(items))}, model.List{Items: items})
		}
	}
	return out
}

// pasted is gateTable and, under it, the lines of each fix that are there to be
// pasted: a cell takes no line break, so a row has the fix's first line alone.
func pasted(found []model.GateFinding) []model.Block {
	rows := slices.Clone(found)
	var under []model.Block
	for i, f := range rows {
		first, rest, ok := strings.Cut(f.Fix, "\n")
		if ok {
			rows[i].Fix = first
			about, _, _ := strings.Cut(f.Msg, "): ")
			under = append(under, model.Note{Text: "To paste for " + f.Entity + ", " + about + "):"}, model.Copied{Lines: strings.Split(rest, "\n")})
		}
	}
	return append([]model.Block{gateTable(rows)}, under...)
}

// narrowed is what the list of p is narrowed to, zero for the whole list.
func narrowed(p model.ProjectCheck) model.ListedSince {
	if p.ListedSince == nil {
		return model.ListedSince{}
	}
	return *p.ListedSince
}
