package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// faulty is a record in which each of n mutations answers a stale write with not-found.
func faulty(n int, name func(int) string) []string {
	var out []string
	for i := range n {
		for _, item := range goodItems() {
			item = strings.Replace(item, `"rename"`, fmt.Sprintf("%q", name(i)), 1)
			out = append(out, strings.Replace(item, `"conflict"`, `"not-found"`, 1))
		}
	}
	return out
}

// TestARecordedRunWithManyFaultsSaysEight checks a run with more faults than a finding says. Risk: one record fills a
// log, or the faults past the bound are told to nobody.
func TestARecordedRunWithManyFaultsSaysEight(t *testing.T) {
	t.Parallel()
	got := recordedCase{at: model.RunPush, items: faulty(12, func(i int) string { return fmt.Sprintf("m%02d", i) })}.check(t)
	if len(got.Recorded) != 1 || got.Recorded[0].State != model.RecordedIsFault {
		t.Fatalf("rows %+v", got.Recorded)
	}
	why := got.Recorded[0].Why
	if len(why) != 9 || !strings.HasPrefix(why[8], "and ") || !strings.HasSuffix(why[8], " more") {
		t.Errorf("%d said, want eight and the count of the rest: %q", len(why), why)
	}
}

// TestARecordedRunSaysNoLogin checks an address with a login in a run's label. Risk: a password a record holds reaches
// a public log.
func TestARecordedRunSaysNoLogin(t *testing.T) {
	t.Parallel()
	got := recordedCase{at: model.RunPush,
		items: faulty(1, func(int) string { return "https://someone:hunter2@example.com/rename" })}.check(t)
	if len(got.Recorded) != 1 || got.Recorded[0].State != model.RecordedIsFault {
		t.Fatalf("rows %+v", got.Recorded)
	}
	if said := everyWord(t, got); strings.Contains(said, "hunter2") {
		t.Errorf("the login is said: %s", said)
	}
}

// TestARecordedRunOverTheBoundSaysWhereToLook checks the run that takes all of them over 64 MiB. Risk: a person takes
// good runs out while a refused one still fills the bound.
func TestARecordedRunOverTheBoundSaysWhereToLook(t *testing.T) {
	t.Parallel()
	large := strings.Repeat(" ", 16<<20)
	files := map[string]string{}
	for _, run := range []string{"a", "b", "c"} {
		dir := ".gragas/runs/" + run + "/"
		var outputs []string
		for _, name := range []string{"1", "2"} {
			files[dir+name] = large
			outputs = append(outputs, fmt.Sprintf(`{"name":%q,"size":%d,"sha256":%q}`, name, len(large), digest.Hex([]byte(large))))
		}
		files[dir+"run.json"] = fmt.Sprintf(`{"format":2,"tree":%q,"os":"linux","commands":[{"tool":"shelf","version":"1.0.0","args":["prove"],"exit":0,"env":{},"outputs":[%s]}]}`,
			strings.Repeat("e", 40), strings.Join(outputs, ","))
	}
	got := recordedCase{at: model.RunPush, none: true, beside: files}.check(t)
	if said := everyWord(t, got); !strings.Contains(said, "look at the refused runs first") {
		t.Errorf("the way out is not said: %s", said)
	}
}

// TestEachEngineOfAProjectsFloorsIsAskedFor gives a run of one engine of two, and names the other in an item that the
// row's judge does not read. Risk: an engine nobody ran reads as covered by the runs of another, or by an item nobody
// judged.
func TestEachEngineOfAProjectsFloorsIsAskedFor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		judge string
		items []string
	}{
		"each-engine, and an engine item": {"each-engine", []string{
			`{"item":"port-engines","engines":["engine-a"]}`,
			`{"item":"engine-run","engine":"engine-a","version":40200,"floor":40200,"known_bad":false,"tests":5,"failed":0}`,
			`{"item":"engine","engine":"engine-b","version":2,"floor":1}`,
		}},
		"store-port, and an engine-run item": {"store-port", append(storeItems(400),
			`{"item":"engine-run","engine":"engine-b","version":2,"floor":1,"known_bad":false,"tests":5,"failed":0}`)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := recordedCase{at: model.RunPush, judge: c.judge, items: c.items,
				ask: floors(map[string]int64{"engine-a": 40200, "engine-b": 1})}.check(t)
			want := []string{`no run shows the engine "engine-b"`}
			var lacking []string
			for _, r := range got.Recorded {
				for _, why := range r.Why {
					if strings.HasPrefix(why, "no run shows the engine ") {
						lacking = append(lacking, why)
					}
				}
			}
			if !slices.Equal(lacking, want) {
				t.Errorf("got %q, want %q: %+v", lacking, want, got.Findings)
			}
		})
	}
}

// TestARecordedEngineNoRunShowsIsNamed checks a row with a floor for two engines and one run, on the first, that is
// good or shows a fault. Risk: a rule reads as shown for an engine nobody ran, or a person records an engine again
// that was recorded, and looks past its fault.
func TestARecordedEngineNoRunShowsIsNamed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		found int
		kinds []model.GateKind
	}{
		"a good run":         {400, []model.GateKind{model.GateRecordedRunMissing}},
		"a run with a fault": {399, []model.GateKind{model.GateRecordedRunFault, model.GateRecordedRunMissing}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := recordedCase{at: model.RunPush, judge: "store-port", items: storeItems(c.found),
				ask: floors(map[string]int64{"engine-a": 40200, "engine-b": 1})}.check(t)
			if kinds := recordedKinds(got); !slices.Equal(kinds, c.kinds) {
				t.Errorf("kinds %v, want %v: %+v", kinds, c.kinds, got.Findings)
			}
			var lacking []string
			for _, r := range got.Recorded {
				for _, why := range r.Why {
					if strings.HasPrefix(why, "no run shows the engine ") {
						lacking = append(lacking, why)
					}
				}
			}
			if want := []string{`no run shows the engine "engine-b"`}; !slices.Equal(lacking, want) {
				t.Errorf("got %q, want %q", lacking, want)
			}
		})
	}
}

// TestAnEntryWithNoRunAskedForIsTheProjectsWord checks the entry of a rule that a recorded run shows. Risk: a rule
// nobody showed reads as one a run was asked for.
func TestAnEntryWithNoRunAskedForIsTheProjectsWord(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		given recordedCase
		want  bool
	}{
		{"no run is asked for", recordedCase{silent: true}, true},
		{"a run is asked for", recordedCase{}, false},
		{"the entry holds nothing", recordedCase{silent: true, beside: map[string]string{".husky/pre-push": "echo\n"}}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := c.given.check(t).ProjectChecks
			if len(got) != 1 || got[0].WordAlone != c.want {
				t.Errorf("entries %+v, want one with the project's word alone %v", got, c.want)
			}
		})
	}
}

// TestARecordedRunIsNamedBareInItsRow checks the run's name in the row of a run that shows its rule and of one that is
// refused. Risk: a reader of the document looks for a run by a name with quotes in it, and finds none.
func TestARecordedRunIsNamedBareInItsRow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]recordedCase{
		"shown":   {at: model.RunPush},
		"refused": {at: model.RunPush, exit: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.check(t)
			if len(got.Recorded) != 1 || got.Recorded[0].Run != "first" {
				t.Errorf("rows %+v, want one of the run first", got.Recorded)
			}
		})
	}
}
