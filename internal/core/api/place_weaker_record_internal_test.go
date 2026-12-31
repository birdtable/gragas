package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPlanOverAnUnapprovedPluginSeesNoLines: no plugin of a release is run
// before all of them are approved, so nothing was compared and no record may
// be written from it, and the plan says of each tool why it is left out.
// Risk: a tool is named with no line, which no later upgrade adds a line to.
func TestAPlanOverAnUnapprovedPluginSeesNoLines(t *testing.T) {
	t.Parallel()
	seen := &weakerSeen{}
	world := porttest.NewWorld(t)
	w := weakerLines{own: ownSettings{tree: world.Ports().Tree, say: asIs, release: &pluginsYes{open: []model.PluginRef{{Name: "standin", Version: "1.0.0"}}}}, seen: seen, from: toPlace{builds: []string{"standin"}}}
	w.l.Root = world.Seed("own", nil)
	got := w.section(t.Context())
	want := "standin: a plugin is not approved yet, so your files were not compared"
	if len(got) != 1 || got[0].Title != unmadeTitle || !slices.Equal(got[0].Lines, []string{want}) || len(seen.done) > 0 {
		t.Errorf("the section %+v, done %v; want the tool left out and why", got, seen.done)
	}
}

// TestAToolWithAConfigThatWasNotReadIsNotNamed: a config that is a link is not
// read, so what it says is not known, and its tool is left out of the record.
// Risk: the tool is named without that config's lines, which then fail for good.
func TestAToolWithAConfigThatWasNotReadIsNotNamed(t *testing.T) {
	t.Parallel()
	world := porttest.NewWorld(t)
	root := world.Seed("own", map[string]string{"elsewhere.conf": "x\n"})
	world.Link(root, "lint.conf", "elsewhere.conf")
	seen := &weakerSeen{}
	from := toPlace{builds: []string{"standin"}, linters: map[string][]string{"standin": {"lint.conf"}}}
	w := weakerLines{own: ownSettings{tree: world.Ports().Tree, say: asIs}, seen: seen, from: from, in: []unit{{}}}
	w.l.Root = root
	w.compared(t.Context(), &placedCheck{tree: w.own.tree, l: w.l, from: from, units: w.in, read: &pinnedRelease{}, rulesOf: func(string) (int, []model.RuleID) { return 0, nil }}, "standin")
	if got := seen.unwritten(project.WeakerRecord{}); len(got) > 0 || seen.failed["standin"] == "" {
		t.Errorf("written for %v, the reason %q", got, seen.failed["standin"])
	}
}

// TestThePlanTakesNoFileAtTheRootForTheProjectsOwn: init, preset and upgrade
// compare no file gragas places at the root. Risk: its lines are recorded as
// the project's.
func TestThePlanTakesNoFileAtTheRootForTheProjectsOwn(t *testing.T) {
	t.Parallel()
	world := porttest.NewWorld(t)
	root := world.Seed("own", map[string]string{"lint.conf": "x\n"})
	seen := &weakerSeen{}
	from := toPlace{builds: []string{"standin"}, linters: map[string][]string{"standin": {"lint.conf"}},
		rooted: []project.PlaceFile{{Tool: "standin", Name: "lint.conf", Root: true}}}
	w := weakerLines{own: ownSettings{tree: world.Ports().Tree, say: asIs, release: &pluginsYes{}}, seen: seen, from: from, in: []unit{{}}}
	w.l.Root = root
	w.compared(t.Context(), &placedCheck{tree: w.own.tree, l: w.l, from: from, units: w.in, read: &pinnedRelease{}, rulesOf: func(string) (int, []model.RuleID) { return 0, nil }}, "standin")
	if seen.failed["standin"] != "" {
		t.Errorf("the root file is compared as the project's own: %q", seen.failed["standin"])
	}
}

// TestOneToolThatFailsHoldsBackNoOther: of two tools, the one whose comparison
// failed is left out of the record and said, and the other is written with its
// lines.
// Risk: one broken plugin leaves every tool's old lines failing.
func TestOneToolThatFailsHoldsBackNoOther(t *testing.T) {
	t.Parallel()
	world := porttest.NewWorld(t)
	root := world.Seed("own", nil)
	line := project.WeakerLine{Tool: "one", Rule: "r", File: "a.conf", Text: "a off", Theirs: `"off"`}
	seen := &weakerSeen{}
	seen.take([]project.WeakerLine{line}, 1, true)
	seen.ran("one")
	seen.ran("two")
	seen.fail("two", "it broke")
	w := weakerLines{own: ownSettings{tree: world.Ports().Tree, say: asIs}, seen: seen}
	w.l.Root = root
	target, _, _, ok, _ := seen.weakerRecordWrite(w.own.tree, root, "", asIs)
	record, err := project.ParseWeakerRecord("r", target.Data)
	if !ok || err != nil || !slices.Equal(record.Tools, []string{"one"}) || !slices.Equal(record.Lines, []project.WeakerLine{line}) {
		t.Errorf("written %v: %+v, %v", ok, record, err)
	}
	if got := w.unmadeSection(); len(got) != 1 || !slices.Equal(got[0].Lines, []string{"two: it broke"}) {
		t.Errorf("said %+v", got)
	}
}

// TestInitNamesAValueByTheRepositorysRoot: in a project in svc/, a recorded
// value of a config that is code names its file and its folders from the
// repository's root, and no folder where the comparison named none.
// Risk: check asks again of what init recorded.
func TestInitNamesAValueByTheRepositorysRoot(t *testing.T) {
	t.Parallel()
	seen := &weakerSeen{below: "svc"}
	for folders, want := range map[bool][]project.WeakerLine{
		true:  {{File: "svc/a.conf", Folder: "svc/web"}, {File: "svc/a.conf", Folder: "svc"}},
		false: {{File: "svc/a.conf", Folder: "web"}, {File: "svc/a.conf"}},
	} {
		got := seen.fromTop([]project.WeakerLine{{File: "a.conf", Folder: "web"}, {File: "a.conf"}}, folders)
		if !slices.Equal(got, want) {
			t.Errorf("folders %v: %+v, want %+v", folders, got, want)
		}
	}
}
