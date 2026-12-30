package coreapi_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const checksPath = ".gragas/checks.json"

// recordedCase is a project whose rule go.errors.1 the judge compare-write reads, with one recorded run. The zero value
// is a good run the project asks for, at the rule's run point.
type recordedCase struct {
	// strength and status are the rule's, must and active where empty.
	strength, status string
	// rules are more rules of the book, after the one the row is for.
	rules []model.Rule
	// judge is the one the rule's binding names, compare-write where empty.
	judge string
	// items are the record's, the good ones where nil, and exit the exit of the command that wrote it.
	items []string
	exit  int
	// silent is a project that does not ask for the run, and none one with no run at all.
	silent, none bool
	// tree is the tree the run names, HEAD's where empty.
	tree string
	head func(*model.HeadTree)
	// index is more files that git tracks, and links the symbolic links it tracks, each with the path it names.
	index, links map[string]string
	// base is the files of the merge base, none where nil, and exec the one whose exec bit was another there.
	base map[string]string
	exec string
	// folder is the project's own below the repository's root.
	folder string
	// beside is more files below the project's root, that git does not track.
	beside map[string]string
	ask    func(*porttest.World, *model.HeldCheck, *waived)
	// also is more rows of the project's checks.
	also []model.HeldCheck
	at   model.RunPoint
	// failOn is the kinds the run names with --fail-on.
	failOn []model.GateKind
	// ends is what the error says that ends the check, where one does.
	ends string
}

// waived is what a case may change beside its row.
type waived struct {
	waivers []model.Skip
	noGit   bool
	undated bool
}

func goodItems() []string {
	return []string{
		`{"item":"seeded","mutation":"rename","state":"sha256:` + strings.Repeat("a", 64) + `"}`,
		`{"item":"fresh","mutation":"rename","outcome":"applied","state":"sha256:` + strings.Repeat("b", 64) + `"}`,
		`{"item":"stale","mutation":"rename","outcome":"conflict","would":"sha256:` + strings.Repeat("c", 64) +
			`","state":"sha256:` + strings.Repeat("b", 64) + `"}`,
		`{"item":"missing","mutation":"rename","outcome":"not-found"}`,
	}
}

// recordedFiles is the folder of one run: run.json, and the record its command wrote.
func recordedFiles(tree, commit string, exit int, items []string) map[string]string {
	line := fmt.Sprintf(`{"form":1,"items":%d,"kind":"test","id":"r","commit":%q,"began":"b","ended":"e","result":"pass","where":{"host":"local"}}`,
		len(items), commit)
	record := strings.Join(append([]string{line}, items...), "\n") + "\n"
	const dir = ".gragas/runs/first/"
	return map[string]string{
		dir + "record.jsonl": record,
		dir + "run.json": fmt.Sprintf(`{"format":2,"tree":%q,"os":"linux","commands":[{"tool":"shelf","version":"1.0.0","args":["prove"],"exit":%d,`+
			`"env":{},"outputs":[{"name":"record.jsonl","size":%d,"sha256":%q}]}]}`, tree, exit, len(record), digest.Hex([]byte(record))),
	}
}

func (c recordedCase) check(t *testing.T) model.ProjectCheck {
	t.Helper()
	commit, tree := strings.Repeat("d", 40), strings.Repeat("e", 40)
	tracked := map[string]string{"a.go": "package p\n", ".husky/pre-push": "shelf prove\n"}
	files := maps.Clone(tracked)
	maps.Copy(tracked, c.index)
	maps.Copy(files, c.beside)
	if !c.none {
		named, items := c.tree, c.items
		if named == "" {
			named = tree
		}
		if items == nil {
			items = goodItems()
		}
		for name, data := range recordedFiles(named, commit, c.exit, items) {
			files[path.Join(c.folder, name)] = data
		}
	}
	first := recordedRow("go.errors.1", cmp.Or(c.status, "active"), cmp.Or(c.judge, "compare-write"))
	if c.strength != "" {
		first.Strength = model.Strength(c.strength)
	}
	book := append(goRules(first), c.rules...)
	w, l := projectOf(t, book, files, "go")
	w.SeedAssets(map[string]string{stepsFile: stepsTable(t)})
	row, more := model.HeldCheck{Rule: "go.errors.1", Command: "shelf prove", Wired: model.HeldWired{File: ".husky/pre-push"}}, waived{}
	if !c.silent {
		row.Recorded = &model.HeldRecorded{}
	}
	if c.ask != nil {
		c.ask(w.World, &row, &more)
	}
	l.Folder = c.folder
	l.Records.Checks = &model.HeldChecks{Format: 1, Checks: append([]model.HeldCheck{row}, c.also...)}
	l.Pin.Skips = more.waivers
	head := model.HeadTree{Commit: commit, Tree: tree, Untracked: []string{}}
	if c.head != nil {
		c.head(&head)
	}
	repo := porttest.Repo{Index: tracked, IndexLinks: c.links, Head: &head,
		Heads: map[string]porttest.Rev{"HEAD": {Commit: commit, Files: tracked, Links: c.links}}}
	repo.Bases = map[[2]string]string{{"HEAD", "HEAD"}: commit}
	if c.base != nil {
		repo.Heads["base"] = porttest.Rev{Commit: "c0", Files: c.base}
		repo.Bases[[2]string{"origin/main", "HEAD"}] = "c0"
	}
	w.SeedRepo(l.Root, repo)
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.Files.Checks, a.RunPoint, a.FailOn = checksPath, c.at, c.failOn
	if c.base != nil {
		a.BaseRef = "origin/main"
	}
	if more.undated {
		a.Today = nil
	}
	if !more.noGit {
		a.OpenHistory = func() (port.History, error) { return execHistory{w.Ports().History, c.exec}, nil }
	}
	got, err := checkIn(t, w, l, a)
	if (err != nil) != (c.ends != "") || !strings.Contains(fmt.Sprint(err), c.ends) {
		t.Fatalf("ended with %v, want %q", err, c.ends)
	}
	return got
}

// recordedKinds is the kind of each finding about a recorded run.
func recordedKinds(p model.ProjectCheck) []model.GateKind {
	var out []model.GateKind
	for _, f := range p.Findings {
		if strings.HasPrefix(string(f.Kind), "recorded-") {
			out = append(out, f.Kind)
		}
	}
	return out
}

// everyWord is all a check says, as its reader and its documents get it.
func everyWord(t *testing.T, p model.ProjectCheck) string {
	t.Helper()
	said, err := json.Marshal([]any{p.Findings, p.NotChecked, p.Recorded})
	if err != nil {
		t.Fatal(err)
	}
	return string(said)
}

// TestARecordedRunIsHeldToItsRule checks one project with one run. Risk: a rule reads as shown by a run that does not
// show it, or a project is red for a run it never asked for.
func TestARecordedRunIsHeldToItsRule(t *testing.T) {
	t.Parallel()
	lacking := goodItems()[:3]
	fault := slices.Clone(goodItems())
	fault[2] = strings.Replace(fault[2], "conflict", "not-found", 1)
	waive := func(expiry string) func(*porttest.World, *model.HeldCheck, *waived) {
		return waiveBut(func(w *model.Skip, _ *waived) { w.Until = expiry })
	}
	none := []model.GateKind(nil)
	missing, refused := []model.GateKind{model.GateRecordedRunMissing}, []model.GateKind{model.GateRecordedRunRefused}
	for name, c := range map[string]struct {
		in    recordedCase
		kinds []model.GateKind
		state model.RecordedState
		said  string
	}{
		"a good run":                    {recordedCase{at: model.RunPush}, none, model.RecordedIsShown, "the tool's version"},
		"a good run nobody asked for":   {recordedCase{at: model.RunPush, silent: true}, none, model.RecordedIsShown, ""},
		"an item left out, must":        {recordedCase{at: model.RunPush, items: lacking}, missing, model.RecordedIsNotChecked, "missing"},
		"an item left out, should":      {recordedCase{at: model.RunPush, items: lacking, strength: "should"}, none, model.RecordedIsNotChecked, "missing"},
		"an item left out, on trial":    {recordedCase{at: model.RunPush, items: lacking, status: "trial"}, none, model.RecordedIsNotChecked, "missing"},
		"an item left out, not asked":   {recordedCase{at: model.RunPush, items: lacking, silent: true}, none, model.RecordedIsNotChecked, "missing"},
		"no run":                        {recordedCase{at: model.RunPush, none: true}, missing, model.RecordedIsNotChecked, "no record"},
		"no run, a later point":         {recordedCase{at: model.RunRelease, none: true}, missing, model.RecordedIsNotChecked, "no record"},
		"no run, an earlier point":      {recordedCase{at: model.RunCommit, none: true}, none, model.RecordedIsNotChecked, "no record"},
		"no run, no point named":        {recordedCase{none: true}, none, model.RecordedIsNotChecked, "--run-point"},
		"no run, not asked":             {recordedCase{at: model.RunPush, none: true, silent: true}, none, model.RecordedIsNotChecked, "no record"},
		"no run, a waiver":              {recordedCase{at: model.RunPush, none: true, ask: waive("2027-01-01")}, none, model.RecordedIsNotChecked, "a waiver stands"},
		"no run, a waiver past its day": {recordedCase{at: model.RunPush, none: true, ask: waive("2026-01-01")}, missing, model.RecordedIsNotChecked, "no record"},
		"a fault":                       {recordedCase{at: model.RunPush, items: fault}, []model.GateKind{model.GateRecordedRunFault}, model.RecordedIsFault, "not a conflict"},
		"a fault, a waiver":             {recordedCase{at: model.RunPush, items: fault, ask: waive("2027-01-01")}, none, model.RecordedIsFault, "a waiver stands for it"},
		"a fault nobody asked for":      {recordedCase{at: model.RunPush, items: fault, silent: true}, []model.GateKind{model.GateRecordedRunFault}, model.RecordedIsFault, "not a conflict"},
		"a fault, should":               {recordedCase{at: model.RunPush, items: fault, strength: "should"}, []model.GateKind{model.GateRecordedRunFault}, model.RecordedIsFault, "not a conflict"},
		"a fault, on trial":             {recordedCase{at: model.RunPush, items: fault, status: "trial"}, none, model.RecordedIsFault, "not a conflict"},
		"another tree":                  {recordedCase{at: model.RunPush, tree: strings.Repeat("f", 40)}, refused, model.RecordedIsRefused, "another tree"},
		"a command that did not exit 0": {recordedCase{at: model.RunPush, exit: 1}, refused, model.RecordedIsRefused, "did not exit 0"},
		"a command no row names": {recordedCase{at: model.RunPush, ask: func(_ *porttest.World, row *model.HeldCheck, _ *waived) { row.Command = "shelf show" }},
			[]model.GateKind{model.GateRecordedRunRefused, model.GateRecordedRunMissing}, model.RecordedIsNotChecked, "take the run's folder out, or write its row"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.in.check(t)
			if kinds := recordedKinds(got); !slices.Equal(kinds, c.kinds) {
				t.Errorf("kinds %v, want %v: %+v", kinds, c.kinds, got.Findings)
			}
			if len(got.Recorded) != 1 || got.Recorded[0].State != c.state || got.Recorded[0].Asked == c.in.silent {
				t.Errorf("rows %+v, want one that is %s", got.Recorded, c.state)
			}
			if said := everyWord(t, got); !strings.Contains(said, c.said) || strings.Contains(said, "line 0") {
				t.Errorf("%q is not said, or a line 0 is: %s", c.said, said)
			}
		})
	}
}

// TestARecordedFaultEndsTheCheck checks a project whose one run at its point holds a fault. Risk: the fault is listed
// and the check ends done.
func TestARecordedFaultEndsTheCheck(t *testing.T) {
	t.Parallel()
	items := slices.Clone(goodItems())
	items[2] = strings.Replace(items[2], "conflict", "not-found", 1)
	got := recordedCase{at: model.RunPush, items: items}.check(t)
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
		return f.Kind == model.GateRecordedRunFault && f.Fails()
	}) {
		t.Errorf("no fault that fails the check: %+v", got.Findings)
	}
}

// TestARecordedRunIsRefusedBesideAnotherTree checks a good run in a work tree that is not HEAD's alone. Risk: a run of
// changed files shows a rule for files that were never committed.
func TestARecordedRunIsRefusedBesideAnotherTree(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in   recordedCase
		said string
	}{
		"a changed file":                 {recordedCase{head: func(h *model.HeadTree) { h.Changes = 2 }}, "2 changed; git status names them"},
		"an untracked file":              {recordedCase{head: func(h *model.HeadTree) { h.Untracked = []string{"b.go"} }}, "1 untracked; git status names them"},
		"another runs folder":            {recordedCase{head: func(h *model.HeadTree) { h.Untracked = []string{"sub/.gragas/runs/x/run.json"} }}, "1 untracked"},
		"a tracked run":                  {recordedCase{index: map[string]string{".gragas/runs/old/run.json": "{}"}}, "git tracks a file of the folder"},
		"a tracked run in other letters": {recordedCase{index: map[string]string{".Gragas/Runs/old/run.json": "{}"}}, "take the folder out of git, and have git ignore it"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.in.at = model.RunPush
			got := c.in.check(t)
			if !slices.Contains(recordedKinds(got), model.GateRecordedRunRefused) || !strings.Contains(everyWord(t, got), c.said) {
				t.Errorf("not refused with %q: %+v", c.said, got.Findings)
			}
			if slices.ContainsFunc(got.Recorded, func(r model.RecordedRow) bool { return r.State == model.RecordedIsShown }) {
				t.Errorf("a run is shown: %+v", got.Recorded)
			}
		})
	}
	own := recordedCase{at: model.RunPush, head: func(h *model.HeadTree) { h.Untracked = []string{".gragas/runs/first/run.json"} }}
	if got := own.check(t); len(recordedKinds(got)) != 0 {
		t.Errorf("the project's own runs count as untracked: %+v", got.Findings)
	}
}

// TestARecordedRunIsNotJudgedWithoutGit checks that no run is judged where git gives no answer. Risk: an empty answer
// reads as a tree with nothing changed.
func TestARecordedRunIsNotJudgedWithoutGit(t *testing.T) {
	t.Parallel()
	got := recordedCase{at: model.RunPush, ask: func(_ *porttest.World, _ *model.HeldCheck, more *waived) { more.noGit = true }}.check(t)
	if kinds := recordedKinds(got); !slices.Equal(kinds, []model.GateKind{model.GateRecordedRunMissing}) {
		t.Errorf("kinds %v: %+v", kinds, got.Findings)
	}
	if !strings.Contains(everyWord(t, got), "git gave no answer") {
		t.Errorf("git is not named: %+v", got.Recorded)
	}
}

// TestARecordedRunSaysNoListedName checks that a word of a run is said masked. Risk: a listed name in a record reaches
// a public log.
func TestARecordedRunSaysNoListedName(t *testing.T) {
	t.Parallel()
	items := goodItems()
	for i := range items {
		items[i] = strings.Replace(items[i], `"rename"`, `"zorbquux"`, 1)
	}
	got := recordedCase{at: model.RunPush, items: items[:3]}.check(t)
	if len(got.Recorded) != 1 || got.Recorded[0].State != model.RecordedIsNotChecked {
		t.Fatalf("rows %+v", got.Recorded)
	}
	if said := everyWord(t, got); strings.Contains(said, "zorbquux") {
		t.Errorf("the name is said: %s", said)
	}
}

// TestARecordedRowThatNamesWhatItsRuleDoesNotReadIsRefused checks a name of the row that its judge has no use for.
// Risk: a project believes a number of its own is held.
func TestARecordedRowThatNamesWhatItsRuleDoesNotReadIsRefused(t *testing.T) {
	t.Parallel()
	got := recordedCase{ask: func(_ *porttest.World, row *model.HeldCheck, _ *waived) {
		row.Recorded = &model.HeldRecorded{Minimums: map[string]int64{"parcels": 3}}
	}}.check(t)
	if !strings.Contains(everyWord(t, got), "recorded.minimums is not read for this rule") || len(recordedKinds(got)) != 1 {
		t.Errorf("not refused: %+v", got.Findings)
	}
}

// TestARunOfAFormatThatIsNotReadIsToldWhatToWrite checks the way out of a run.json whose format is refused. Risk: it
// says to make the run again, the same command writes the same file, and the project never gets through.
func TestARunOfAFormatThatIsNotReadIsToldWhatToWrite(t *testing.T) {
	t.Parallel()
	files := recordedFiles(strings.Repeat("e", 40), strings.Repeat("d", 40), 0, goodItems())
	const at = ".gragas/runs/first/run.json"
	files[at] = strings.Replace(files[at], `"format":2`, `"format":1`, 1)
	got := recordedCase{at: model.RunPush, none: true, beside: files}.check(t)
	i := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return f.Kind == model.GateRecordedRunRefused })
	if i < 0 {
		t.Fatalf("the run is not refused: %+v", got.Findings)
	}
	const fix = `have the command write "format": 2 in run.json (gragas's docs/checks.md has the form), take the run's ` +
		`folder out, and make the run again on a clean checkout of HEAD`
	if got.Findings[i].Fix != fix {
		t.Errorf("fix %q, want %q", got.Findings[i].Fix, fix)
	}
}
