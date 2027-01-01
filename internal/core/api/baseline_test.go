package coreapi_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	recordFile  = ".gragas/baseline.jsonl"
	reportsRoot = "/reports"
)

// oldFindings is a project at a release of the stand-in, whose rule std.errors.4
// is one of the subject bugs, with a plugin of golangci-lint that reads a
// report of lines "rule path count".
type oldFindings struct {
	w      *porttest.World
	p      port.Ports
	la     coreapi.LedgerAsk
	plugin *porttest.StandinPlugin
	runs   int
}

// countedProject is a project that counts a linter's findings, with record as
// its record of old findings where one is given.
func countedProject(t *testing.T, record ...string) *oldFindings {
	t.Helper()
	return countedEdited(t, func(map[string]string) {}, record...)
}

// countedEdited is countedProject with its files as edit leaves them.
func countedEdited(t *testing.T, edit func(files map[string]string), record ...string) *oldFindings {
	t.Helper()
	tree := upRelease(t, "1.0.0")
	const partless = "\"structure\": {\n    \"format\": 0\n  }"
	const rule = `"id": "std.errors.4",`
	if !strings.Contains(tree[format.RulebookFile], partless) || !strings.Contains(tree[format.RulebookFile], rule) {
		t.Fatal("the stand-in bundle changed")
	}
	tree[format.RulebookFile] = strings.Replace(tree[format.RulebookFile], partless,
		`"structure": {"format": 0, "layers": [{"name": "Base", "order": 1, "slug": "bases",
    "parts": [{"concerns": [], "layer": "bases", "name": "Base", "order": 1, "slug": "std"}]}]}`, 1)
	tree[format.RulebookFile] = strings.Replace(tree[format.RulebookFile], rule,
		rule+`"tags": [{"dimension": "subject", "tag": "subject.bugs"}],`, 1)
	sum := porttest.TreeSum(tree)
	u := upProject{pin: "1.0.0", files: map[string]string{pinFile: strings.Replace(upPin("1.0.0"), "part:base", "part:std", 1), upLock: upLockOf("1.0.0", sum, tree)},
		plant: func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			w.SeedFolderRelease(upFrom, "v1.0.0", tree)
		}}
	for _, data := range record {
		u.files[recordFile] = data
	}
	edit(u.files)
	u.ask = func(a *coreapi.ProjectAsk) {
		a.Files = coreapi.ProjectNames{Lock: upLock, State: upState, Waivers: ".gragas/waivers.jsonl", Baselines: recordFile}
	}
	w := upWorld(t, u)
	sb := servedBy(w, upRepo, "standin", "1.0.0", "golangci-lint")
	sb.Facts.ToolVersions = ">=1.0.0 <9.0.0"
	sb.OnReport = func(in plugin.ReportRequest) (plugin.ReportResponse, error) {
		out := plugin.ReportResponse{Counts: []plugin.RuleCount{}, Unknown: []string{}}
		for line := range strings.Lines(*in.Report.Data.Text) {
			f := strings.Fields(line)
			if len(f) == 0 {
				continue
			}
			n, err := strconv.Atoi(f[2])
			if err != nil {
				return out, err
			}
			out.Counts = append(out.Counts, plugin.RuleCount{Rule: f[0], Path: f[1], Count: n})
		}
		return out, nil
	}
	fetchedInto(t, w, sum)
	return &oldFindings{w: w, p: w.Ports(), la: coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)}, plugin: sb}
}

// run is a new run id: the journal takes each once.
func (c *oldFindings) run() string {
	c.runs++
	return "run-" + strconv.Itoa(c.runs)
}

// report writes the lines the linter found, and gives the request for them.
func (c *oldFindings) report(lines []string) model.CountReport {
	c.w.Seed(reportsRoot, map[string]string{"r.txt": strings.Join(lines, "\n") + "\n"})
	return model.CountReport{Dir: reportsRoot, Name: "r.txt", Tool: "golangci-lint",
		Owner: "ana", Ticket: "acme/app#1", ZeroBy: "2027-06-30"}
}

func (c *oldFindings) baseline(t *testing.T, req model.CountReport) (*coreapi.Change, *model.Refusal) {
	t.Helper()
	ch, r, err := coreapi.Baseline(t.Context(), c.p, model.ChangeAsk{Command: "gragas baseline", Applies: "gragas baseline --apply", Who: testWho, Run: c.run()}, c.la, req)
	if err != nil {
		t.Fatal(err)
	}
	return ch, r
}

// record applies the change req asks for.
func (c *oldFindings) record(t *testing.T, req model.CountReport) model.Plan {
	t.Helper()
	ch, r := c.baseline(t, req)
	if r != nil {
		t.Fatalf("refused: %s", r.Observed())
	}
	plan := planOf(t, ch)
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the change ended %q (%v)", out.Word, out.Cause)
	}
	return plan
}

func (c *oldFindings) check(t *testing.T, req model.CountReport) (model.Plan, string) {
	t.Helper()
	plan, differs, r, err := coreapi.CheckBaseline(t.Context(), c.p, "gragas baseline", c.la, req)
	if r != nil || err != nil {
		t.Fatalf("refused %v, err %v", r, err)
	}
	return plan, differs
}

func (c *oldFindings) recorded(t *testing.T) string {
	t.Helper()
	data, err := c.p.Tree.Read(ledgerRoot(t, c.p), recordFile)
	if err != nil {
		return ""
	}
	return string(data)
}

// findings are 3,000 findings: 2,000 of std.errors.1 in 100 files and 1,000 of
// std.errors.4, a rule of the subject bugs, in 10.
func findings() []string {
	var out []string
	for i := range 100 {
		out = append(out, fmt.Sprintf("std.errors.1 pkg/a%03d.go 20", i))
	}
	for i := range 10 {
		out = append(out, fmt.Sprintf("std.errors.4 pkg/b%d.go 100", i))
	}
	return out
}

func titles(p model.Plan) []string {
	var out []string
	for _, s := range p.Sections {
		out = append(out, s.Title)
	}
	return out
}

// TestTheFindingsOfAReportAreRecordedWithOneYesBugsFirst: a program with 3,000
// findings is recorded with one apply, the bugs shown first and apart, and a
// check of the same report then finds nothing more.
// Risk: a bug recorded unseen among the rest, or a record that fails the very
// build it was made of.
func TestTheFindingsOfAReportAreRecordedWithOneYesBugsFirst(t *testing.T) {
	t.Parallel()
	c := countedProject(t)
	req := c.report(findings())
	plan := c.record(t, req)
	want := []string{"bugs, to fix before they are recorded: 1000 findings of 1 rule in 10 files",
		"the other findings: 2000 findings of 1 rule in 100 files", "the record"}
	if got := titles(plan); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("sections %q, want %q", got, want)
	}
	if got := strings.Count(c.recorded(t), `"kind":"findings",`); got != 110 {
		t.Errorf("%d rows, want one for each rule and file", got)
	}
	if _, differs := c.check(t, req); differs != "" {
		t.Error("the report it was recorded from holds more than recorded")
	}
}

// TestOneFindingMoreFailsTheCheckAndTenFewerMakeTheRecordSmaller.
// Risk: a count that goes up, or fixed findings that stay allowed.
func TestOneFindingMoreFailsTheCheckAndTenFewerMakeTheRecordSmaller(t *testing.T) {
	t.Parallel()
	c := countedProject(t)
	c.record(t, c.report(findings()))
	before := c.recorded(t)
	more := findings()
	more[0] = "std.errors.1 pkg/a000.go 21"
	req := c.report(more)
	if plan, differs := c.check(t, req); !strings.Contains(differs, "more findings") || titles(plan)[0] != "more findings than recorded" {
		t.Errorf("one more: %q, %q", differs, titles(plan))
	}
	if ch, r := c.baseline(t, req); ch != nil || r == nil || !strings.Contains(r.Observed(), "std.errors.1 in pkg/a000.go: 20 recorded, 21 now") {
		t.Errorf("one more: change %t, refusal %v", ch != nil, r)
	}
	fewer := findings()
	fewer[0] = "std.errors.1 pkg/a000.go 10"
	req = c.report(fewer)
	// the room of ten findings would take ten new ones without a word
	if plan, differs := c.check(t, req); !strings.Contains(differs, "fewer findings than recorded: gragas baseline <report> --apply") || titles(plan)[0] != "fewer findings than recorded" {
		t.Errorf("ten fewer: %q, %q", differs, titles(plan))
	}
	if c.recorded(t) != before {
		t.Fatal("a check or a refusal wrote the record")
	}
	c.record(t, req)
	if got := c.recorded(t); !strings.Contains(got, `"count":10,"file":"pkg/a000.go"`) {
		t.Errorf("the record is not smaller:\n%.400s", got)
	}
}

// TestAMovedFileKeepsItsFindingsAndNamesTheExtraRows: a file that moved, and a
// rule newly counted, are refused with no flag, and with it are added and the
// rules named with their count.
// Risk: a rename read as new debt for good, a flag that lets any growth in, or
// a plan that says the record gets smaller when a file only moved.
func TestAMovedFileKeepsItsFindingsAndNamesTheExtraRows(t *testing.T) {
	t.Parallel()
	c := countedProject(t)
	c.record(t, c.report([]string{"std.errors.1 pkg/old.go 3"}))
	req := c.report([]string{"std.errors.1 pkg/new.go 3", "std.errors.4 pkg/new.go 2"})
	if ch, r := c.baseline(t, req); ch != nil || r == nil {
		t.Fatalf("no flag: change %t, refusal %v", ch != nil, r)
	}
	req.Moved, req.NewRules = true, true
	more := c.report([]string{"std.errors.1 pkg/new.go 4", "std.errors.4 pkg/new.go 2"})
	more.Moved, more.NewRules = true, true
	if ch, r := c.baseline(t, more); ch != nil || r == nil || !strings.Contains(r.Observed(), "more findings than recorded") {
		t.Fatalf("more in the moved file: change %t, refusal %v", ch != nil, r)
	}
	req = c.report([]string{"std.errors.1 pkg/new.go 3", "std.errors.4 pkg/new.go 2"})
	req.Moved, req.NewRules = true, true
	plan := c.record(t, req)
	var added, held []string
	for _, s := range plan.Sections {
		if strings.HasPrefix(s.Title, "added to the record") {
			added = append([]string{s.Title}, s.Lines...)
		}
		if s.Title == "the record" {
			held = s.Lines
		}
	}
	want := "added to the record: 2 rules|std.errors.1: 3 findings added|std.errors.4: 2 findings added"
	if strings.Join(added, "|") != want {
		t.Errorf("added %q, want %q", added, want)
	}
	// the same three findings leave one file and enter another: no smaller record
	if gone := "no longer in the file recorded: 3 findings, taken out of the record"; len(held) != 3 || held[1] != gone {
		t.Errorf("the record says %q, want its second line %q", held, gone)
	}
	if got := c.recorded(t); strings.Contains(got, "old.go") || strings.Count(got, "new.go") != 2 {
		t.Errorf("the record:\n%s", got)
	}
}

// TestAPluginThatReadsNoReportIsNamedAndNothingIsWritten.
// Risk: an empty record made as though the tool found nothing.
func TestAPluginThatReadsNoReportIsNamedAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	c := countedProject(t)
	var ops []plugin.Op
	for _, op := range c.plugin.Facts.Provides {
		if op != plugin.OpReport {
			ops = append(ops, op)
		}
	}
	c.plugin.Facts.Provides = ops
	ch, r := c.baseline(t, c.report(findings()))
	if ch != nil || r == nil || !strings.Contains(r.Observed(), "standin@1.0.0") || !strings.Contains(r.Observed(), "nothing is written") {
		t.Fatalf("change %t, refusal %v", ch != nil, r)
	}
	if c.recorded(t) != "" {
		t.Error("a record was written")
	}
}

// TestACountForARuleNotAskedAboutIsRefused.
// Risk: a plugin adds debt under a rule the project does not send it.
func TestACountForARuleNotAskedAboutIsRefused(t *testing.T) {
	t.Parallel()
	c := countedProject(t)
	ch, r := c.baseline(t, c.report([]string{"std.errors.5 pkg/a.go 1"}))
	if ch != nil || r == nil || !strings.Contains(r.Observed(), "std.errors.5, a rule it was not asked about") {
		t.Fatalf("change %t, refusal %v", ch != nil, r)
	}
}

// TestAReportsNamesAreHiddenAndEscapedWhereShown: a path of the report that
// holds a listed name is masked on the screen and one with a byte no terminal
// should read is escaped, and the record holds each as it is.
// Risk: a report writes a name, or a terminal's control, onto the screen.
func TestAReportsNamesAreHiddenAndEscapedWhereShown(t *testing.T) {
	t.Parallel()
	c := countedProject(t)
	c.w.SeedOutside("/names", hashOf(madeUpName))
	c.la.Project.NamesFile = "/names"
	ch, r := c.baseline(t, c.report([]string{"std.errors.1 " + madeUpName + "/a\u202e.go 1"}))
	if r != nil {
		t.Fatalf("refused: %s", r.Observed())
	}
	said := strings.Join(planOf(t, ch).Sections[0].Shown.Lines, "\n")
	if strings.Contains(said, madeUpName) || strings.Contains(said, "\u202e") || !strings.Contains(said, `<name>/a\u202e.go`) {
		t.Errorf("shown %q", said)
	}
}

// TestACheckTellsAToolNeverRecordedFromOneRecordedWithNone.
// Risk: a record that was lost, or never made, passes as one with no findings.
func TestACheckTellsAToolNeverRecordedFromOneRecordedWithNone(t *testing.T) {
	t.Parallel()
	c := countedProject(t)
	none := c.report(nil)
	_, _, r, err := coreapi.CheckBaseline(t.Context(), c.p, "gragas baseline", c.la, none)
	if err != nil || r == nil || !strings.Contains(r.Observed(), "holds no findings of golangci-lint yet") {
		t.Fatalf("never recorded: %v, err %v", r, err)
	}
	c.record(t, none)
	if _, differs := c.check(t, none); differs != "" {
		t.Error("recorded with none: " + differs)
	}
	if _, differs := c.check(t, c.report([]string{"std.errors.1 pkg/a.go 1"})); differs == "" {
		t.Error("recorded with none, one finding now: not grown")
	}
}

// TestARecordThatCannotBeWrittenIsSaid: the report's counts fit and the whole
// record with them does not. With room left, the same report gives a change.
// Risk: the run says there is nothing to record, and nothing is written.
func TestARecordThatCannotBeWrittenIsSaid(t *testing.T) {
	t.Parallel()
	head := `{"file":"a.go","folder":"","format":1,"kind":"weaker","rule":"std.errors.1","text":"`
	tail := `","theirs":"1","tool":"other"}` + "\n"
	for room, fits := range map[int]bool{1: false, 4096: true} {
		c := countedProject(t, head+strings.Repeat("x", release.MaxFile-len(head)-len(tail)-room)+tail)
		ch, r := c.baseline(t, c.report([]string{"std.errors.1 pkg/a.go 1"}))
		if fits && (ch == nil || r != nil) {
			t.Errorf("%d bytes left: change %t, refusal %v", room, ch != nil, r)
		}
		if !fits && (ch != nil || r == nil || !strings.Contains(r.Observed(), "would be larger than")) {
			t.Errorf("%d bytes left: change %t, refusal %v", room, ch != nil, r)
		}
	}
}

// TestARuleThatWaitsOrIsAtReportIsNoOldFinding: the findings of a rule the pin
// has at report, and of one that waits to be raised, are not written down, and
// a check does not count them against the record.
// Risk: a rule that fails nothing fills the record, or fails the check of it.
func TestARuleThatWaitsOrIsAtReportIsNoOldFinding(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		file, old, new, quiet, loud string
	}{
		"at report": {pinFile, `"tags":`, `"level":[{"for":"rule:std.errors.1","is":"report"}],"tags":`,
			"std.errors.1", "std.errors.4"},
		"waiting": {upLock, `"written":[]`, `"waits":[{"key":"k","rule":"std.errors.4","since":"2026-12-30","target":"rule",` +
			`"tool":"golangci-lint","waiting":{"severity":"error"}}],"written":[]`, "std.errors.4", "std.errors.1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := countedEdited(t, func(files map[string]string) {
				if !strings.Contains(files[c.file], c.old) {
					t.Fatal("the stand-in project changed")
				}
				files[c.file] = strings.Replace(files[c.file], c.old, c.new, 1)
			})
			p.record(t, p.report(findings()))
			if got := p.recorded(t); strings.Contains(got, c.quiet) || !strings.Contains(got, c.loud) {
				t.Errorf("want %s alone:\n%.400s", c.loud, got)
			}
			more := append(findings(), c.quiet+" pkg/new.go 3")
			if plan, differs := p.check(t, p.report(more)); differs != "" {
				t.Errorf("more of %s: %s, %q", c.quiet, differs, titles(plan))
			}
		})
	}
}

// TestAPackagesLevelsSayWhatIsNoOldFinding: what is at report by a package's
// line is left out for that package's files alone, and what a package raises
// is recorded there.
// Planted failure: the findings are dropped by the project's lines alone.
func TestAPackagesLevelsSayWhatIsNoOldFinding(t *testing.T) {
	t.Parallel()
	const quiet = `"level":[{"for":"rule:std.errors.1","is":"report"}],`
	for name, c := range map[string]struct {
		root, pkg, held, gone string
	}{
		"the package quiets it": {"", quiet, "lib/c.go", "pkg/a000.go"},
		"the package raises it": {quiet, `"level":[{"for":"rule:std.errors.1","is":"error"}],`, "pkg/a000.go", "lib/c.go"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := countedEdited(t, func(files map[string]string) {
				files[pinFile] = strings.Replace(files[pinFile], `"tags":`, c.root+`"tags":`, 1)
				files["pkg/.gragas/pin.json"] = `{` + c.pkg + `"format": 1}` + "\n"
				files["pkg/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [std]\n")
			})
			// a package's pin is looked for where the project names its manifests
			p.la.Project.Files.Manifest, p.la.Project.OpenHistory = ".gragas/manifest.json", nil
			p.record(t, p.report(append(findings(), "std.errors.1 lib/c.go 2")))
			if got := p.recorded(t); !strings.Contains(got, c.held) || strings.Contains(got, c.gone) {
				t.Errorf("want %s and not %s:\n%.400s", c.held, c.gone, got)
			}
		})
	}
}

// shutTree reads in a folder of shut only once Open named it, as the tree of
// internal/host/fs does with every folder.
type shutTree struct {
	port.Tree
	shut, opened map[model.Root]bool
}

func (s shutTree) Open(dir string) (model.Root, error) {
	r, err := s.Tree.Open(dir)
	s.opened[r] = err == nil
	return r, err
}

func (s shutTree) ReadWithin(r model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	if s.shut[r] && !s.opened[r] {
		return nil, fmt.Errorf("root %q was not opened by this tree", r)
	}
	return s.Tree.ReadWithin(r, p, limit, names)
}

// TestAReportOutsideTheWorkingFolderIsRead: a report in a folder below the
// project, and one named by an absolute path outside it, are read, though
// nothing before the read opened their folder. Risk: baseline ends with a
// refusal for every report that is not in the working folder itself.
func TestAReportOutsideTheWorkingFolderIsRead(t *testing.T) {
	t.Parallel()
	for name, dir := range map[string]string{"in a subfolder": upRepo + "/out/lint", "outside the project": "/elsewhere"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := countedProject(t)
			c.w.Seed(dir, map[string]string{"r.txt": "std.errors.4 internal/a.go 2\n"})
			c.p.Tree = shutTree{Tree: c.p.Tree, shut: map[model.Root]bool{model.Root(dir): true}, opened: map[model.Root]bool{}}
			_, refusal := c.baseline(t, model.CountReport{Dir: dir, Name: "r.txt", Tool: "golangci-lint",
				Owner: "ana", Ticket: "acme/app#1", ZeroBy: "2027-06-30"})
			if refusal != nil {
				t.Fatalf("the report is refused: %+v", refusal)
			}
		})
	}
}

// TestBaselineLeavesTheLinesThatAreGone: a write of the old findings carries
// the recorded lines that are gone.
// Risk: the list leave prints from is lost at the next gragas baseline.
func TestBaselineLeavesTheLinesThatAreGone(t *testing.T) {
	t.Parallel()
	const gone = `{"file":"a.go","folder":"","format":1,"kind":"weaker-gone","rule":"std.errors.4","text":"x off","theirs":"\"off\"","tool":"golangci-lint"}` + "\n"
	const tool = `{"format":1,"kind":"tool","tool":"golangci-lint"}` + "\n"
	c := countedProject(t, tool+gone)
	c.record(t, c.report(findings()))
	if got := c.recorded(t); !strings.Contains(got, gone) {
		t.Errorf("the record holds %q, want %q among its lines", got, gone)
	}
}

// TestARuleIsCountedOnlyWithItsWayOut: a rule counted for the first time needs
// an owner, a ticket and an end, which are written beside its count, are not
// changed by a later run, and go with its last finding.
// Risk: old findings nobody owns, or an end put off by recording again.
func TestARuleIsCountedOnlyWithItsWayOut(t *testing.T) {
	t.Parallel()
	c := countedProject(t)
	bare := c.report([]string{"std.errors.1 pkg/a.go 2", "std.errors.4 pkg/a.go 1"})
	bare.Owner, bare.Ticket, bare.ZeroBy = "", "", ""
	if ch, r := c.baseline(t, bare); ch != nil || r == nil || !strings.Contains(r.Observed(), "2 rules newly counted with no owner, ticket and end: std.errors.1, std.errors.4") {
		t.Fatalf("no way out: change %t, refusal %v", ch != nil, r)
	}
	for name, edit := range map[string]func(*model.CountReport){
		"a ticket of words": func(r *model.CountReport) { r.Ticket = "soon" },
		"no such day":       func(r *model.CountReport) { r.ZeroBy = "2027-02-30" },
		"no such stage":     func(r *model.CountReport) { r.ZeroBy = "v1" },
		"an owner alone":    func(r *model.CountReport) { r.Ticket, r.ZeroBy = "", "" },
	} {
		req := c.report([]string{"std.errors.1 pkg/a.go 2"})
		edit(&req)
		if ch, r := c.baseline(t, req); ch != nil || r == nil {
			t.Errorf("%s: change %t, refusal %v", name, ch != nil, r)
		}
	}
	c.record(t, c.report([]string{"std.errors.1 pkg/a.go 2", "std.errors.4 pkg/a.go 1"}))
	later := c.report([]string{"std.errors.1 pkg/a.go 1"})
	later.Owner, later.ZeroBy = "bo", "2030-01-01"
	c.record(t, later)
	got := c.recorded(t)
	want := `{"format":2,"kind":"findings-exit","owner":"ana","rule":"std.errors.1","ticket":"acme/app#1","tool":"golangci-lint","zero_by":"2027-06-30"}`
	if !strings.Contains(got, want) || strings.Count(got, "findings-exit") != 1 {
		t.Errorf("after a later run the record holds:\n%s", got)
	}
}
