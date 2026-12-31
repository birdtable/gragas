package coreapi_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// changePin is the pin of root with a line that gives std.errors.1 the value
// false, where its release has true.
func (l *levelledInit) changePin(t *testing.T, pin string) string {
	t.Helper()
	out := strings.Replace(pin, `"tags":`, `"change":[{"rule":"std.errors.1","tool":"standin","key":"a","value":false,"reason":"r"}],"tags":`, 1)
	if out == pin {
		t.Fatalf("the pin took no line: %s", pin)
	}
	return out
}

// changedIs ends the test unless every build since was handed the line.
func (l *levelledInit) changedIs(t *testing.T) {
	t.Helper()
	want := []plugin.RuleChange{{Rule: "std.errors.1", Key: "a", Target: plugin.Target("source"), Value: canon.Bool(false), Folders: []string{}}}
	if len(l.built) == 0 {
		t.Fatal("nothing was built")
	}
	for _, in := range l.built {
		if !reflect.DeepEqual(in.Changed, want) {
			t.Errorf("the build is handed %+v, want %+v", in.Changed, want)
		}
	}
}

// TestInitMovesPartsWithThePinsChanges: a move of the parts builds the placed
// files with the pin's lines of change.
// Planted failure: the build is handed none.
func TestInitMovesPartsWithThePinsChanges(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	root := l.w.Seed("proj", gitDir())
	l.host(root)
	l.apply(t, root)
	pin, _ := l.w.File(root, ".gragas/pin.json")
	if err := l.w.Ports().Writer.Replace(root, ".gragas/pin.json", []byte(l.changePin(t, pin))); err != nil {
		t.Fatal(err)
	}
	l.f.Parts, l.f.Moves = []string{"base", "std"}, true
	l.built = nil
	l.apply(t, root)
	l.changedIs(t)
}

// TestInitComparesByTheChangedValue: the lines a project holds are compared
// with the entries that hold the value the pin's change gives.
// Planted failure: compare is handed the release's value.
func TestInitComparesByTheChangedValue(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	root := l.w.Seed("proj", gitDir())
	l.host(root)
	l.f.Parts = []string{"base", "std"}
	l.apply(t, root)
	pin, _ := l.w.File(root, ".gragas/pin.json")
	kept := l.w.Seed("kept", map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": l.changePin(t, pin), ownAt: "a on\n"})
	l.host(kept)
	l.built, l.values = nil, nil
	l.apply(t, kept)
	l.changedIs(t)
	if !slices.Equal(l.values, []any{canon.Bool(false)}) {
		t.Errorf("compare is handed the values %v, want false", l.values)
	}
}

// TestInitSaysWhereAChangeIsNotCompared: the plan says a folder of a line of
// change that compare can be told nothing of.
// Planted failure: nothing is said.
func TestInitSaysWhereAChangeIsNotCompared(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	root := l.w.Seed("proj", gitDir())
	l.host(root)
	l.f.Parts = []string{"base", "std"}
	l.apply(t, root)
	pin, _ := l.w.File(root, ".gragas/pin.json")
	pin = strings.Replace(l.changePin(t, pin), `"reason":"r"`, `"reason":"r","in":["a/b"]`, 1)
	kept := l.w.Seed("kept", map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": pin})
	l.host(kept)
	out := newProjectInit(t, l.w, kept, l.f, true).Apply(t.Context(), "")
	if said := fmt.Sprintf("%+v", out.Plan.Sections); !strings.Contains(said, "in a/b are not compared with the value") {
		t.Errorf("the plan does not say it: %s", said)
	}
}

// TestCheckBuildsAndComparesByThePinsChange: check's build is handed the pin's
// line, and its compare the entry with the line's value, so a file that is what
// was built is clean. In a folder inside a package compare is told the
// release's value, and check says so.
// Planted failure: either is handed the release's value, or nothing is said.
func TestCheckBuildsAndComparesByThePinsChange(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in      string
		folders []string
		max     int64
		unsaid  bool
	}{
		"the whole project is told the value": {``, []string{}, 5, false},
		"a folder inside a package is not":    {`,"in":["a/b"]`, []string{"a/b"}, 3, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var built []plugin.BuildRequest
			var compared []plugin.CompareRequest
			bundle := oneStandinRule(t)
			p := placedProject{
				own: "d on\n", have: "d on\n", tags: `,"kind:cli"`, files: map[string]string{"a/b/x.go": "package x\n"},
				changes: `{"rule":"go.errors.1","tool":"standin","key":"b","value":{"max":5},"reason":"r"` + c.in + `}`,
				bundle: func(book string) string {
					return strings.Replace(bundle(book), `"key": "a", "target": "source"`, `"key": "b", "options": {"max": 3}, "target": "source"`, 1)
				},
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := reads(w, root)
					p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
						return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
					}
					p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
						built = append(built, in)
						out := builtConf("d on\n")
						if len(in.Changed) > 0 && len(in.Changed[0].Folders) > 0 {
							out.NotDone = []plugin.NotDone{{Rule: "go.errors.1", What: "change-folder", Folders: []string{"a/b"}, Why: "one value a config"}}
						}
						return out, nil
					}
					p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
						compared = append(compared, in)
						return plugin.CompareResponse{}, nil
					}
					return p
				},
			}
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if len(built) == 0 || len(compared) == 0 {
				t.Fatalf("built %d times and compared %d times: %q %+v", len(built), len(compared), placedSaid(got), got.NotChecked)
			}
			for _, in := range built {
				if len(in.Changed) != 1 || !slices.Equal(in.Changed[0].Folders, c.folders) || in.Changed[0].Key != "b" {
					t.Errorf("the build is handed %+v", in.Changed)
				}
			}
			seen := 0
			for _, in := range compared {
				for _, pkg := range in.Packages {
					for _, e := range pkg.Entries {
						if e.Key != "b" {
							continue
						}
						seen++
						if want := canon.Value(canon.Object{"max": canon.Int(c.max)}); !reflect.DeepEqual(e.Options, want) {
							t.Errorf("compare is handed %#v, want %#v", e.Options, want)
						}
					}
				}
			}
			if seen == 0 {
				t.Errorf("compare is handed no entry of the rule: %+v", compared)
			}
			said := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				return strings.Contains(n.Msg, "not compared with the value the pin's change gives")
			})
			// a must rule whose value the plugin can't give is not judged, which ends the run
			ends := slices.ContainsFunc(got.Unjudged(), func(n model.NotChecked) bool {
				return strings.Contains(n.Msg, "go.errors.1 is not checked at the pin's value") && strings.HasSuffix(n.Msg, "not judged: go.errors.1")
			})
			if ends != c.unsaid {
				t.Errorf("the run is ended over the value: %t: %+v", ends, got.NotChecked)
			}
			if said != c.unsaid {
				t.Errorf("said not compared: %t: %+v", said, got.NotChecked)
			}
			cannot := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				return strings.HasPrefix(n.Msg, "go.errors.1 is not checked at the pin's value")
			})
			if cannot != c.unsaid {
				t.Errorf("said not checked at the value: %t: %+v", cannot, got.NotChecked)
			}
		})
	}
}

// changedUpgrade is upgradeThatWaits with a line of change for the rule whose
// limit waits, and the builds its stand-in is asked from here on.
func changedUpgrade(t *testing.T, cannot ...plugin.NotDone) (upProject, *[]plugin.BuildRequest) {
	t.Helper()
	u, to := upgradeThatWaits(t)
	u.files[pinFile] = strings.Replace(u.files[pinFile], `"tags":`,
		`"change": [{"rule": "std.errors.1", "value": 5, "reason": "r"}], "tags":`, 1)
	built := &[]plugin.BuildRequest{}
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		p := joins(w, rootOf(t, w))
		answer := p.OnBuild
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			*built = append(*built, in)
			out, err := answer(in)
			if len(in.Changed) > 0 {
				out.NotDone = cannot
			}
			return out, err
		}
		approvesShipped(w, to)
	}
	return u, built
}

// handedTheChange says whether some build of built was handed the line, and
// none of them a second value that waits for its setting.
func handedTheChange(t *testing.T, built []plugin.BuildRequest) {
	t.Helper()
	want := []plugin.RuleChange{{Rule: "std.errors.1", Key: "max-std.errors.1", Target: plugin.Target("source"), Value: canon.Int(5), Folders: []string{}}}
	if !slices.ContainsFunc(built, func(in plugin.BuildRequest) bool { return reflect.DeepEqual(in.Changed, want) }) {
		t.Errorf("no build of %d is handed %+v: %+v", len(built), want, built)
	}
	for _, in := range built {
		if len(in.Changed) > 0 && len(in.Shown) > 0 {
			t.Errorf("a second file is asked for a value the project has its own of: %+v", in.Shown)
		}
	}
}

// TestAnUpgradeBuildsWithThePinsChange: an upgrade's build is handed the pin's
// line, over a value of the rule that waits.
// Planted failure: the build is handed none, or the value that waits beside it.
func TestAnUpgradeBuildsWithThePinsChange(t *testing.T) {
	t.Parallel()
	u, built := changedUpgrade(t)
	w := upWorld(t, u)
	out, ok := planned(t, w, u).Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	handedTheChange(t, *built)
}

// TestPresetBuildsWithThePinsChange: preset's build is handed the pin's line.
// Planted failure: the build is handed none.
func TestPresetBuildsWithThePinsChange(t *testing.T) {
	t.Parallel()
	u, built := changedUpgrade(t)
	u.bare = true // the stand-in the plant joins is the one that builds
	_, _, _, change := presetIn(t, u)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	// a preset that has nothing to write has built its files all the same
	ch.Preview(t.Context())
	handedTheChange(t, *built)
}

// cannotChangeIt is a plugin's answer that it can't give the rule the value.
func cannotChangeIt(what, rule string) plugin.NotDone {
	return plugin.NotDone{Rule: rule, What: what, Folders: []string{"a/b"}, Why: "one value a config"}
}

// TestInitWritesNoUnmadeChangeUnasked: the plan says a change its plugin can't
// make, with the two ways out, and nothing is written where nobody was asked;
// a person who says yes to the plan has it written.
// Planted failure: the plan does not say it, or it is written unasked.
func TestInitWritesNoUnmadeChangeUnasked(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ what, way string }{
		"a value the plugin can't give": {"change", "take the line out, or leave the rule out with a line of skip"},
		"a folder it can't give it in":  {"change-folder", "give the value for the whole project, or leave the rule out in a/b with a line of skip"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := levelledWorld(t)
			l.cannot = []plugin.NotDone{cannotChangeIt(c.what, "std.errors.1")}
			root := l.w.Seed("proj", gitDir())
			l.host(root)
			l.f.Parts = []string{"base", "std"}
			l.apply(t, root)
			pin, _ := l.w.File(root, ".gragas/pin.json")
			kept := l.w.Seed("kept", map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": l.changePin(t, pin)})
			l.host(kept)
			out := newProjectInit(t, l.w, kept, l.f, true).Apply(t.Context(), "")
			want := "standin can't give std.errors.1 another value in a/b: one value a config; " + c.way
			if out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), want) {
				t.Errorf("init ends %s: %+v, want a refusal saying %q", out.Word, out.Refusal, want)
			}
			if _, ok := l.w.File(kept, ".gragas/lock.json"); ok {
				t.Error("the lock is written")
			}
			asked, ok := newProjectInit(t, l.w, kept, l.f, true).Preview(t.Context())
			if said := fmt.Sprintf("%+v", asked.Plan.Sections); !ok || !strings.Contains(said, want) {
				t.Fatalf("the plan does not say %q: %s", want, said)
			}
			if done := newProjectInit(t, l.w, kept, l.f, true).Apply(t.Context(), asked.Plan.Digest); done.Word != model.Done {
				t.Errorf("after a yes init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
			}
		})
	}
}

// refusedUnasked holds a change nobody was asked about to the refusal of an
// unmade change, its plan saying it too.
func refusedUnasked(t *testing.T, plan, apply coreapi.Outcome) {
	t.Helper()
	const want = "can't give std.errors.1 another value in a/b"
	if said := fmt.Sprintf("%+v", plan.Plan.Sections); !strings.Contains(said, want) {
		t.Errorf("the plan does not say it: %s", said)
	}
	if apply.Refusal == nil || !strings.Contains(apply.Refusal.Observed(), want) {
		t.Errorf("the apply ends %s: %+v, %v; want the refusal", apply.Word, apply.Refusal, apply.Cause)
	}
}

// TestAnUpgradeWritesNoUnmadeChangeUnasked: an upgrade says it too, and writes
// nothing where nobody was asked.
// Planted failure: the plan does not say it.
func TestAnUpgradeWritesNoUnmadeChangeUnasked(t *testing.T) {
	t.Parallel()
	u, _ := changedUpgrade(t, cannotChangeIt("change-folder", "std.errors.1"))
	w := upWorld(t, u)
	plan, _ := planned(t, w, u).Preview(t.Context())
	refusedUnasked(t, plan, planned(t, w, u).Apply(t.Context(), ""))
}

// TestPresetWritesNoUnmadeChangeUnasked: preset says it too, and writes nothing
// where nobody was asked.
// Planted failure: the plan does not say it.
func TestPresetWritesNoUnmadeChangeUnasked(t *testing.T) {
	t.Parallel()
	u, _ := changedUpgrade(t, cannotChangeIt("change-folder", "std.errors.1"))
	u.bare = true
	delete(u.files, placedAt) // so that preset has a file to write
	_, _, _, change := presetIn(t, u)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	plan, _ := ch.Preview(t.Context())
	again, err := change()
	if err != nil {
		t.Fatal(err)
	}
	refusedUnasked(t, plan, again.Apply(t.Context(), ""))
}
