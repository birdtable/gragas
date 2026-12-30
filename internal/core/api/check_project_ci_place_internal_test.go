package coreapi

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

const (
	tabledFlow = ".github/workflows/ci.yml"
	// otherCI is a CI file that is no workflow.
	otherCI    = "ci/other.yml"
	tabledLine = "runner node_modules/@example/rules/checks/start.x --table sha256:22"
	oldLine    = "runner node_modules/@example/rules/checks/start.x --table sha256:11"
	safeTop    = "on: [push]\npermissions:\n  contents: read\njobs:\n"
	checkStep  = "      - run: gragas check --ci\n"
	lineStep   = "      - run: " + tabledLine + "\n"
	safeCI     = safeTop + "  a:\n    runs-on: ubuntu-latest\n    steps:\n" + checkStep + lineStep
	// unsafeJob starts the file with no check before it.
	unsafeJob = "  b:\n    runs-on: ubuntu-latest\n    steps:\n" + lineStep
)

// checkTabled is what check says of files for one tool whose line holds
// {table} and that holds the must rule a.b.1, once change has made its own of it.
func checkTabled(t *testing.T, files map[string]string, change func(*ciTools)) model.ProjectCheck {
	t.Helper()
	repo := fstest.MapFS{}
	for name, text := range files {
		repo[name] = &fstest.MapFile{Data: []byte(text)}
	}
	c := ciTools{
		book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
		inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
		manifests: map[string]plugin.Tool{"lint": tabled()},
		waived:    func(string) (string, bool) { return "", false },
		today:     "2026-12-24",
		words:     runWords{Table: "sha256:22", Package: publishedAs("@example/rules")},
		// each copy a line runs was held
		notHeldRuns: func([]string) []model.GateFinding { return nil },
	}
	if change != nil {
		change(&c)
	}
	in := wiredProject{l: project.Loaded{}, repo: repo, ask: ProjectAsk{
		Readers:     Readers{Words: ShippedWords()},
		Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {".github/workflows/*.yml", otherCI}}}},
		OpenHistory: func() (port.History, error) { return filesListed{files: repo}, nil },
	}}
	return c.gatheredCheck(t.Context(), in, strings.Clone, model.ProjectCheck{})
}

// waivedAt opens a waiver of the tool's rule at path, as check hands it on: one
// of the whole project waives the rule itself.
func waivedAt(path string) func(*ciTools) {
	return func(c *ciTools) {
		c.skips = []model.Skip{skipAt("a.b.1", path, "2099-01-01")}
		c.waived = orSkipped(c.waived, c.skips, c.today)
	}
}

// failsWith says that got holds one finding, which fails and says each of words.
func failsWith(got model.ProjectCheck, words ...string) bool {
	return len(got.Findings) == 1 && got.Findings[0].Kind == model.GateWiringMissing && !got.Findings[0].Advisory &&
		!slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(got.Findings[0].Msg+"\n"+got.Findings[0].Fix, w) })
}

// missingWith says that got holds one finding, of a must rule no CI step
// judges, which fails and says each of words.
func missingWith(got model.ProjectCheck, words ...string) bool {
	return len(got.Findings) == 1 && got.Findings[0].Kind == model.GateNotJudged && got.Findings[0].Fails() &&
		!slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(got.Findings[0].Msg+"\n"+got.Findings[0].Fix, w) })
}

const unsafeSaid = "where it may not: "

// TestTheTablesLineIsLookedForFilled: the line in a safe place is held, and the
// line as the plugin writes it, or of another package, is a missing step.
// Risk: a step that starts another file reads as the tool's.
func TestTheTablesLineIsLookedForFilled(t *testing.T) {
	t.Parallel()
	if got := checkTabled(t, map[string]string{tabledFlow: safeCI}, nil); len(got.Findings) != 0 || len(got.Wiring) != 1 || !got.Wiring[0].Present || got.Wiring[0].File != tabledFlow {
		t.Errorf("the filled line: %+v", got)
	}
	for name, line := range map[string]string{
		"unfilled":        *tabled().Wiring.RunLine,
		"another package": strings.Replace(tabledLine, "@example/rules", "@example/other", 1),
	} {
		got := checkTabled(t, map[string]string{tabledFlow: strings.Replace(safeCI, tabledLine, "'"+line+"'", 1)}, nil)
		if !missingWith(got, "a.b.1", "no CI step runs", tabledLine) || len(got.Wiring) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestAnOldTableIsAMissingStep: a line with another release's digest is named
// with that digest, and the fix is the new line. Risk: the runner is held to a
// table that is not the release's.
func TestAnOldTableIsAMissingStep(t *testing.T) {
	t.Parallel()
	old := map[string]string{tabledFlow: strings.Replace(safeCI, tabledLine, oldLine, 1)}
	if got := checkTabled(t, old, nil); !missingWith(got, "no CI step runs", "holds the digest sha256:11", tabledLine) || len(got.Wiring) != 0 {
		t.Errorf("an old digest: %+v", got)
	}
	if got := checkTabled(t, old, waivedAt(".")); len(got.Findings) != 0 || len(got.Exempt) != 0 {
		t.Errorf("an old digest in a safe place, waived: %+v", got)
	}
}

// TestEveryPlaceOfTheTablesLineIsJudged: a safe place hides no unsafe one, in
// another file or in another job, before it or after it.
// Risk: the release's code runs unheld beside a step that is held.
func TestEveryPlaceOfTheTablesLineIsJudged(t *testing.T) {
	t.Parallel()
	oldUnsafe := safeTop + strings.Replace(unsafeJob, tabledLine, oldLine, 1)
	for name, c := range map[string]struct {
		files  map[string]string
		change func(*ciTools)
		held   int
	}{
		"a file after it":                {map[string]string{tabledFlow: safeCI, ".github/workflows/z.yml": safeTop + unsafeJob}, nil, 1},
		"a file before it":               {map[string]string{tabledFlow: safeCI, ".github/workflows/a.yml": safeTop + unsafeJob}, nil, 1},
		"a job of its file":              {map[string]string{tabledFlow: safeCI + unsafeJob}, nil, 1},
		"an old digest":                  {map[string]string{tabledFlow: safeCI, ".github/workflows/z.yml": oldUnsafe}, nil, 1},
		"an old digest alone":            {map[string]string{tabledFlow: oldUnsafe}, nil, 0},
		"an old digest alone and waived": {map[string]string{tabledFlow: oldUnsafe}, waivedAt("."), 0},
		"a file that is no mapping":      {map[string]string{tabledFlow: safeCI, ".github/workflows/z.yml": "- " + tabledLine + "\n"}, nil, 1},
	} {
		if got := checkTabled(t, c.files, c.change); !failsWith(got, unsafeSaid, tabledLine) || len(got.Wiring) != c.held {
			t.Errorf("%s: %+v, want one unsafe place and %d held", name, got, c.held)
		}
	}
}

// TestAnUnsafePlaceOfAToolWithNothingOnStaysAFinding: a tool none of whose
// entries is on is asked for no step, but a step that starts its file where it
// may not is still found. Risk: the release's code runs unheld, unseen.
func TestAnUnsafePlaceOfAToolWithNothingOnStaysAFinding(t *testing.T) {
	t.Parallel()
	off := func(c *ciTools) { c.off = map[string]bool{"lint": true} }
	got := checkTabled(t, map[string]string{tabledFlow: safeTop + unsafeJob}, off)
	if !failsWith(got, unsafeSaid, tabledLine) || got.Findings[0].Rule != "" || got.MustNotInCI != 0 {
		t.Errorf("an unsafe step: %+v, want one finding, of no rule", got)
	}
	if got := checkTabled(t, map[string]string{tabledFlow: safeTop}, off); len(got.Findings) != 0 || got.MustNotInCI != 0 {
		t.Errorf("no step: %+v, want nothing asked", got)
	}
}

// TestTheTablesLineBehindAScriptIsNotHeld: a script that starts the file is an
// unsafe place, which a waiver at that script does not clear. Risk: what runs
// beside the line there is not seen.
func TestTheTablesLineBehindAScriptIsNotHeld(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		tabledFlow: strings.Replace(safeCI, lineStep, "      - run: sh x.sh\n", 1),
		"x.sh":     "set -e\n" + tabledLine + "\n",
	}
	for name, change := range map[string]func(*ciTools){"open": nil, "waived": waivedAt("x.sh")} {
		if got := checkTabled(t, files, change); !failsWith(got, unsafeSaid, "a script starts it") || len(got.Wiring) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestNoWaiverClearsAnUnsafePlace: a waiver of the rule clears a step that is
// missing, and an exception too, but neither clears a place that is not safe.
// Risk: a waiver written for a missing step lets the release's code run unheld.
func TestNoWaiverClearsAnUnsafePlace(t *testing.T) {
	t.Parallel()
	missing := map[string]string{tabledFlow: strings.Replace(safeCI, lineStep, "", 1)}
	unsafe := map[string]string{tabledFlow: safeTop + unsafeJob}
	for name, change := range map[string]func(*ciTools){
		"the whole project": waivedAt("."),
		"the workflow":      waivedAt(tabledFlow),
		"an exception":      func(c *ciTools) { c.waived = func(string) (string, bool) { return "", true } },
	} {
		if got := checkTabled(t, unsafe, change); !failsWith(got, unsafeSaid) {
			t.Errorf("%s, an unsafe place: %+v", name, got)
		}
	}
	if got := checkTabled(t, missing, waivedAt(".")); len(got.Findings) != 0 || len(got.Exempt) != 0 {
		t.Errorf("a missing step, waived: %+v", got)
	}
}

// TestThePlaceIsHeldForARuleThatIsNoMust: a should rule's tool is held to the
// place of its line, and to no line that is missing. Risk: only a must rule's
// tool is looked at, and the file it starts is the same.
func TestThePlaceIsHeldForARuleThatIsNoMust(t *testing.T) {
	t.Parallel()
	should := func(c *ciTools) { c.book.Rules[0].Strength = model.Should }
	got := checkTabled(t, map[string]string{tabledFlow: safeTop + unsafeJob}, should)
	if !failsWith(got, unsafeSaid) || got.Findings[0].Rule != "" {
		t.Errorf("an unsafe place: %+v, want a finding that names no rule", got)
	}
	if got := checkTabled(t, map[string]string{tabledFlow: strings.Replace(safeCI, lineStep, "", 1)}, should); len(got.Findings) != 0 {
		t.Errorf("no line: %+v", got)
	}
}

// TestALineLeftBehindIsHeldToItsPlace: a tool with no rule in play starts the
// same file, so its line is held to its place too, and is missed nowhere.
// Risk: a line left in CI after its rules went runs the release's code unheld.
func TestALineLeftBehindIsHeldToItsPlace(t *testing.T) {
	t.Parallel()
	unplayed := func(c *ciTools) { c.inPlay = nil }
	got := checkTabled(t, map[string]string{tabledFlow: safeTop + unsafeJob}, unplayed)
	if !failsWith(got, unsafeSaid, tabledLine) || got.Findings[0].Rule != "" || got.MustNotInCI != 0 {
		t.Errorf("an unsafe place: %+v, want one finding that names no rule", got)
	}
	for name, flow := range map[string]string{"a safe place": safeCI, "no line": strings.Replace(safeCI, lineStep, "", 1)} {
		if got := checkTabled(t, map[string]string{tabledFlow: flow}, unplayed); len(got.Findings) != 0 || len(got.NotChecked) != 0 {
			t.Errorf("%s: %+v, want nothing said", name, got)
		}
	}
}

// A tool with nothing to judge is asked for no step, and a step that starts it
// is still held to its place.
func TestAStepOfAToolWithNothingToJudgeIsHeldToItsPlace(t *testing.T) {
	t.Parallel()
	nothing := func(c *ciTools) {
		c.judged = filesToJudge()
		for name, m := range c.manifests {
			w := *m.Wiring
			w.Judges = []string{"*.lint"}
			m.Wiring = &w
			c.manifests[name] = m
		}
	}
	got := checkTabled(t, map[string]string{tabledFlow: safeTop + unsafeJob}, nothing)
	if !failsWith(got, unsafeSaid, tabledLine) || got.Findings[0].Rule != "" {
		t.Errorf("an unsafe place: %+v, want one finding that names no rule", got)
	}
	if got := checkTabled(t, map[string]string{tabledFlow: strings.Replace(safeCI, lineStep, "", 1)}, nothing); len(got.Findings) != 0 {
		t.Errorf("no step: %+v, want no finding", got)
	}
}

// TestAnotherCIFileThatNamesTheFileIsSaid: gragas reads no place in a CI file
// that is no workflow, so one that names the line's file is a row, beside a safe
// step, a missing one and a waived one. Risk: the file runs there and the check
// says nothing.
func TestAnotherCIFileThatNamesTheFileIsSaid(t *testing.T) {
	t.Parallel()
	names, not := "job:\n  script:\n    - "+tabledLine+"\n", "job:\n  script:\n    - make\n"
	missing := strings.Replace(safeCI, lineStep, "", 1)
	for name, c := range map[string]struct {
		files  map[string]string
		change func(*ciTools)
		fails  int
	}{
		"beside a safe step":    {map[string]string{tabledFlow: safeCI, otherCI: names}, nil, 0},
		"beside an unsafe one":  {map[string]string{tabledFlow: safeTop + unsafeJob, otherCI: names}, nil, 1},
		"beside a missing one":  {map[string]string{tabledFlow: missing, otherCI: names}, nil, 1},
		"a missing one, waived": {map[string]string{tabledFlow: missing, otherCI: names}, waivedAt("."), 0},
		"alone":                 {map[string]string{otherCI: names}, nil, 1},
	} {
		if got := checkTabled(t, c.files, c.change); len(got.Findings) != c.fails || !saysOnce(got, otherCI+" names the file it starts") {
			t.Errorf("%s: %+v, want %d findings and one row that names %s", name, got, c.fails, otherCI)
		}
	}
	if got := checkTabled(t, map[string]string{tabledFlow: safeCI, otherCI: not}, nil); len(got.NotChecked) != 0 || len(got.Findings) != 0 {
		t.Errorf("one that does not name it: %+v, want no row", got)
	}
}

// TestALineThatCannotBeFilledIsSaidWhereThereIsCI: with no must rule open, the
// row that the line's place was not checked stands only where a CI file is.
// Risk: a row for a project with no CI, which nothing there can clear.
func TestALineThatCannotBeFilledIsSaidWhereThereIsCI(t *testing.T) {
	t.Parallel()
	should := func(c *ciTools) { c.words.Table, c.book.Rules[0].Strength = "", model.Should }
	must := func(c *ciTools) { c.words.Table = "" }
	unplayed := func(c *ciTools) { c.words.Table, c.inPlay = "", nil }
	cleared := func(c *ciTools) {
		c.words.Table = ""
		c.waived = rowOf(map[model.RuleID]string{"a.b.1": "a row"})
	}
	for name, c := range map[string]struct {
		files  map[string]string
		change func(*ciTools)
		rows   int
	}{
		// a row clears the missing step, not the place, which is held whatever the rules
		"a must rule a row clears": {map[string]string{tabledFlow: safeCI}, cleared, 1},
		"no CI file":               {map[string]string{"README.md": "x\n"}, should, 0},
		"a workflow":               {map[string]string{tabledFlow: safeCI}, should, 1},
		"another CI file":          {map[string]string{otherCI: "job: x\n"}, should, 1},
		"one that is not read":     {map[string]string{otherCI + "/x": "a folder in its place"}, should, 1},
		"no rule in play":          {map[string]string{tabledFlow: safeCI}, unplayed, 0},
		"no CI file, a must rule":  {map[string]string{"README.md": "x\n"}, must, 1},
	} {
		if got := checkTabled(t, c.files, c.change); len(got.NotChecked) != c.rows || len(got.Findings) != 0 {
			t.Errorf("%s: %+v, want %d rows and no finding", name, got, c.rows)
		}
	}
}

// TestAnUnsafePlaceHoldsNoMustRule: where the line stands in unsafe places
// alone, the open must rules of its tool are counted as not known to run in CI,
// each once. The finding names no rule. Risk: the count reads 0 where CI holds none.
func TestAnUnsafePlaceHoldsNoMustRule(t *testing.T) {
	t.Parallel()
	unsafe := safeTop + unsafeJob
	twoTools := func(c *ciTools) {
		c.manifests["lint2"] = tabled()
		c.inPlay = append(c.inPlay, audit.Binding{Rule: "a.b.1", Tool: "lint2"})
	}
	for name, c := range map[string]struct {
		flow   string
		change func(*ciTools)
		want   int
	}{
		"one unsafe place":          {unsafe, nil, 1},
		"two unsafe places":         {unsafe + strings.Replace(unsafeJob, "  b:", "  c:", 1), nil, 1},
		"two tools of one rule":     {unsafe, twoTools, 1},
		"a safe place beside it":    {safeCI + unsafeJob, nil, 0},
		"a waived rule":             {unsafe, waivedAt("."), 0},
		"a rule that is no must":    {unsafe, func(c *ciTools) { c.book.Rules[0].Strength = model.Should }, 0},
		"a safe place alone":        {safeCI, nil, 0},
		"a missing step, a finding": {strings.Replace(safeCI, lineStep, "", 1), nil, 0},
	} {
		if got := checkTabled(t, map[string]string{tabledFlow: c.flow}, c.change); got.MustNotInCI != c.want {
			t.Errorf("%s: %d must rules not known to run in CI, want %d: %+v", name, got.MustNotInCI, c.want, got.Findings)
		}
	}
}
