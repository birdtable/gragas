package coreapi_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// execHistory is a history in which the exec bit of one file was another at the merge base.
type execHistory struct {
	port.History
	path string
}

func (h execHistory) HeadTree(ctx context.Context, root model.Root) (model.HeadTree, error) {
	of, ok := h.History.(interface {
		HeadTree(context.Context, model.Root) (model.HeadTree, error)
	})
	if !ok {
		panic("the seeded history answers no HEAD")
	}
	return of.HeadTree(ctx, root)
}

func (h execHistory) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	files, err := h.History.Files(ctx, root, rev)
	for i := range files {
		files[i].Exec = rev == "c0" && files[i].Path == h.path
	}
	return files, err
}

// waiveBut is a waiver that stands for the case's rule, but for what is changed in it.
func waiveBut(but func(*model.Skip, *waived)) func(*porttest.World, *model.HeldCheck, *waived) {
	return func(_ *porttest.World, _ *model.HeldCheck, more *waived) {
		w := skipAt("go.errors.1", checksPath, "2027-01-01")
		but(&w, more)
		more.waivers = []model.Skip{w}
	}
}

// floors asks for a run on each of the engines.
func floors(of map[string]int64) func(*porttest.World, *model.HeldCheck, *waived) {
	return func(_ *porttest.World, row *model.HeldCheck, _ *waived) {
		row.Recorded = &model.HeldRecorded{Floors: of}
	}
}

// storeItems is a record of engine-a at 40200, in which 400 rows were written and found were found.
func storeItems(found int) []string {
	a, b := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	return []string{
		`{"item":"engine","engine":"engine-a","version":40200,"floor":40200}`,
		`{"item":"writers","sessions":8,"wrote":400,"found":` + strconv.Itoa(found) + `}`,
		`{"item":"retry","conflicts":1,"landed":true}`,
		`{"item":"order","want":"` + a + `","got":"` + a + `"}`,
		`{"item":"time","want":"` + b + `","got":"` + b + `"}`,
		`{"item":"width","want":"9223372036854775807","got":"9223372036854775807"}`,
	}
}

// TestAWaiverForAnotherThingStandsForNoRecordedRun checks a rule with no run and a waiver that is not for it. Risk: a
// run nobody made is excused by a waiver written for something else, or by one that is over.
func TestAWaiverForAnotherThingStandsForNoRecordedRun(t *testing.T) {
	t.Parallel()
	for name, but := range map[string]func(*model.Skip, *waived){
		"another path":      func(w *model.Skip, _ *waived) { w.In = []string{"a.go"} },
		"another rule":      func(w *model.Skip, _ *waived) { w.Rule = "go.errors.2" },
		"the whole project": func(w *model.Skip, _ *waived) { w.In = nil },
		"past its until":    func(w *model.Skip, _ *waived) { w.Until = "2020-01-01" },
		"no date was given": func(_ *model.Skip, more *waived) { more.undated = true },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := recordedCase{at: model.RunPush, none: true, ask: waiveBut(but)}.check(t)
			if kinds := recordedKinds(got); !slices.Equal(kinds, []model.GateKind{model.GateRecordedRunMissing}) {
				t.Errorf("kinds %v: %+v", kinds, got.Findings)
			}
		})
	}
}

// TestARecordedRunIsHeldToWhatItsRowNames checks a run against the floor and the file its row names. Risk: a run is
// measured against its own word, or against a file of the work tree nobody committed.
func TestARecordedRunIsHeldToWhatItsRowNames(t *testing.T) {
	t.Parallel()
	const load = "test/load.txt"
	workload := func(of string) recordedCase {
		return recordedCase{judge: "crash-restart", items: []string{
			`{"item":"workload","path":"` + load + `","file":"` + digest.Prefixed([]byte(of)) + `","operations":12}`,
			`{"item":"kill","at":3,"restarted":true,"asserted":4,"broken":0}`,
			`{"item":"kill","at":9,"restarted":true,"asserted":4,"broken":0}`,
			`{"item":"planted-fault","broken":1}`,
		}, index: map[string]string{load: "twelve\n"}, beside: map[string]string{load: "changed\n"},
			ask: func(_ *porttest.World, row *model.HeldCheck, _ *waived) {
				row.Recorded = &model.HeldRecorded{Workload: load}
			}}
	}
	floor := func(least int64) recordedCase {
		return recordedCase{judge: "store-port", items: storeItems(400), ask: floors(map[string]int64{"engine-a": least})}
	}
	const parts = "design/parts.json"
	// design is a run whose one part is on the page as its list says; named is the design the row names, if any.
	design := func(of, named string) recordedCase {
		c := recordedCase{judge: "design-parts", items: []string{
			`{"item":"design-list","path":"` + parts + `","file":"` + digest.Prefixed([]byte(of)) + `"}`,
			`{"item":"design-part","part":"topbar","width":390}`,
			`{"item":"part-look","part":"topbar","found":1,"width":390,"height":48}`,
		}, index: map[string]string{parts: "one\n"}, beside: map[string]string{parts: "two\n"}}
		if named != "" {
			c.ask = func(_ *porttest.World, row *model.HeldCheck, _ *waived) {
				row.Recorded = &model.HeldRecorded{Design: named}
			}
		}
		return c
	}
	const forbidding = "arch/forbidden.txt"
	// linking is a run of a part's own build that links one package, list the file of the forbidden ones at HEAD.
	linking := func(list string) recordedCase {
		return recordedCase{judge: "separable-link", items: []string{
			`{"item":"subset-build","part":"ledger","linked":["app/ledger"]}`,
			`{"item":"whole-build","linked":["app/ledger","app/billing"]}`,
		}, index: map[string]string{forbidding: list}, beside: map[string]string{forbidding: "app\n"},
			ask: func(_ *porttest.World, row *model.HeldCheck, _ *waived) {
				row.Recorded = &model.HeldRecorded{Forbidden: forbidding}
			}}
	}
	unlisted := linking("app/billing\n")
	unlisted.index = nil
	lost := design("one\n", parts)
	lost.index = nil
	gone, linked := workload("twelve\n"), workload("twelve\n")
	gone.index = nil
	linked.index, linked.links = nil, map[string]string{load: "a.go"}
	for name, c := range map[string]struct {
		in    recordedCase
		state model.RecordedState
		said  string
		// always is refused with no run point named too.
		always bool
	}{
		"the workload HEAD holds":   {workload("twelve\n"), model.RecordedIsShown, "", false},
		"another workload":          {workload("changed\n"), model.RecordedIsRefused, "not the project's workload file", false},
		"a workload HEAD lacks":     {gone, model.RecordedIsRefused, "is no file of HEAD's tree", true},
		"a workload that is a link": {linked, model.RecordedIsRefused, "is a link", true},
		"the design HEAD holds":     {design("one\n", parts), model.RecordedIsShown, "", false},
		"another design":            {design("two\n", parts), model.RecordedIsRefused, "not the project's list", false},
		"no design named":           {design("one\n", ""), model.RecordedIsRefused, "not the project's list", false},
		"a design HEAD lacks":       {lost, model.RecordedIsRefused, "is no file of HEAD's tree", true},
		"no forbidden package":      {linking("app/billing\n"), model.RecordedIsShown, "", false},
		"a forbidden package":       {linking("app/ledger\n"), model.RecordedIsFault, "links a forbidden package", false},
		"a list HEAD lacks":         {unlisted, model.RecordedIsRefused, "is no file of HEAD's tree", true},
		"an engine at its floor":    {floor(40200), model.RecordedIsShown, "", false},
		"an engine under its floor": {floor(40300), model.RecordedIsFault, "the engine is under the floor", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, at := range []model.RunPoint{model.RunPush, ""} {
				c.in.at = at
				got := c.in.check(t)
				if len(got.Recorded) != 1 || got.Recorded[0].State != c.state || !strings.Contains(everyWord(t, got), c.said) {
					t.Errorf("at %q: rows %+v, want one that is %s and says %q", at, got.Recorded, c.state, c.said)
				}
				want := c.always || at != "" && c.state != model.RecordedIsShown
				if red := len(recordedKinds(got)) > 0; red != want {
					t.Errorf("at %q: red is %v, want %v: %+v", at, red, want, got.Findings)
				}
			}
		})
	}
}

// TestARecordedSelectionIsHeldToWhatGitCounts checks a selection in a change that adds a file, takes one out, moves
// one and turns an exec bit. Risk: a selector that never saw a changed file reads as shown.
func TestARecordedSelectionIsHeldToWhatGitCounts(t *testing.T) {
	t.Parallel()
	// now-link holds as a file what it names as a link, so git keeps one object for both
	all := []string{"new.go", "old.go", "from/moved.go", "to/moved.go", "run.sh", "edited.go", "now-link"}
	selected := func(changed []string) recordedCase {
		list := `["` + strings.Join(changed, `","`) + `"`
		return recordedCase{at: model.RunPush, judge: "selection", exec: "run.sh",
			items: []string{
				`{"item":"selection","changed":` + list + `],"unplaced":[],"chosen":["t1"],"all":["t1","t2"],"reasons":[]}`,
				`{"item":"planted","changed":` + list + `,"zz"],"unplaced":["zz"],"chosen":["t2","t1"],"all":["t1","t2"],"reasons":["zz"]}`,
			},
			index: map[string]string{"new.go": "package n\n", "to/moved.go": "package m\n", "run.sh": "true\n", "edited.go": "package e\n\nvar N int\n"},
			links: map[string]string{"now-link": "a.go"},
			base: map[string]string{"a.go": "package p\n", ".husky/pre-push": "shelf prove\n", "old.go": "package o\n",
				"from/moved.go": "package m\n", "run.sh": "true\n", "edited.go": "package e\n", "now-link": "a.go"},
		}
	}
	state := func(t *testing.T, c recordedCase, want model.RecordedState, said string) {
		t.Helper()
		got := c.check(t)
		if len(got.Recorded) != 1 || got.Recorded[0].State != want || !strings.Contains(everyWord(t, got), said) {
			t.Errorf("rows %+v, want one that is %s and says %q", got.Recorded, want, said)
		}
	}
	state(t, selected(all), model.RecordedIsShown, "")
	more := selected(all)
	more.items[0] = strings.Replace(more.items[0], `["new.go"`, `["a.go","new.go"`, 1)
	state(t, more, model.RecordedIsRefused, "not what git counts as changed")
	state(t, selected(append([]string{"a.go"}, all...)), model.RecordedIsRefused, "the planted path is a file of HEAD's tree")
	for i, left := range all {
		t.Run("without "+left, func(t *testing.T) {
			t.Parallel()
			state(t, selected(slices.Delete(slices.Clone(all), i, i+1)), model.RecordedIsRefused, "not what git counts as changed")
		})
	}
	unbased := selected(all)
	unbased.base = nil
	state(t, unbased, model.RecordedIsNotChecked, "no base ref is named")
}

// TestAProjectBelowTheRootLooksPastItsOwnRunsAlone checks a project in a folder of its repository. Risk: a file beside
// HEAD's tree is looked past since it lies in a folder with the same name.
func TestAProjectBelowTheRootLooksPastItsOwnRunsAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		untracked string
		kinds     []model.GateKind
		state     model.RecordedState
	}{
		"its own runs":    {"sub/.gragas/runs/first/run.json", nil, model.RecordedIsShown},
		"the root's runs": {".gragas/runs/first/run.json", []model.GateKind{model.GateRecordedRunRefused, model.GateRecordedRunMissing}, model.RecordedIsNotChecked},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := recordedCase{at: model.RunPush, folder: "sub", head: func(h *model.HeadTree) { h.Untracked = []string{c.untracked} }}.check(t)
			if kinds := recordedKinds(got); !slices.Equal(kinds, c.kinds) {
				t.Errorf("kinds %v, want %v: %+v", kinds, c.kinds, got.Findings)
			}
			if len(got.Recorded) != 1 || got.Recorded[0].State != c.state {
				t.Errorf("rows %+v, want one that is %s", got.Recorded, c.state)
			}
		})
	}
}
