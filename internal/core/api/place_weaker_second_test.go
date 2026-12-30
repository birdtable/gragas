package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	otherRow  = `{"format":1,"kind":"tool","tool":"other"}` + "\n"
	otherOwn  = "other.yml"
	otherText = "a off\n"
)

// secondShips has the release ship the tool other, which extends an installed
// build, its manifest listing the config other.yml and comparing as said.
func secondShips(config, compares bool) func(*testing.T, map[string]string) {
	return func(t *testing.T, tree map[string]string) {
		t.Helper()
		provides := `"provides": ["entries", "build"], "build": {"names": ["other.conf"], "inputs": ["other.conf"], "mark": false}`
		if compares {
			provides = strings.Replace(provides, `"build"]`, `"build", "compare"]`, 1)
		}
		replace := []string{`"provides": ["entries"]`, provides}
		if config {
			replace = append(replace, `"warning": false, `, `"warning": false, "config": {"files": ["`+otherOwn+`"]}, `)
		}
		shipsPlugin(t, tree, "other", extending, replace...)
		tree["presets/other/other.conf"] = "other lines\n"
	}
}

// secondInstalled installs standin as comparingBound does, and other, which
// finds one line weaker than a should rule in each file it is handed.
func secondInstalled(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	first, _ := bothInstalled(w, root)
	return first
}

// bothInstalled is secondInstalled with other's stand-in as well.
func bothInstalled(w *porttest.World, root model.Root) (*porttest.StandinPlugin, *porttest.StandinPlugin) {
	first := comparingBound(w, root)
	o := servedBy(w, root, "other", "1.0.0", "other")
	o.Facts.Build = &plugin.ManifestBuild{Names: []string{"other.conf"}, Inputs: []string{"other.conf"}}
	o.Facts.Provides = append(o.Facts.Provides, plugin.OpBuild, plugin.OpCompare)
	o.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "other.conf", Text: *in.Inputs[0].Data.Text, Role: plugin.RoleBuilt}}}, nil
	}
	o.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
		for _, f := range in.Own {
			loose := true
			out.Lines = append(out.Lines, plugin.CompareLine{File: f.Path, Line: 1, EndLine: 1, Rule: "base.errors.7", Verdict: plugin.VerdictWeaker, Looser: &loose, Theirs: canon.String("off"), Folders: []string{}})
		}
		return out, nil
	}
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Structure.Layers = []model.Layer{{Slug: "core", Parts: []model.Part{{Slug: "base"}}}}
		for _, r := range []struct {
			id       model.RuleID
			tool     string
			strength model.Strength
		}{{"base.errors.9", "standin", model.Must}, {"base.errors.7", "other", model.Should}} {
			book.Rules = append(book.Rules, model.Rule{ID: r.id, Status: model.Active, Strength: r.strength,
				Bindings: []model.Binding{{Tool: r.tool, Target: "source", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{}, Options: map[string]any{}}}})
		}
		return book, ok
	})
	return first, o
}

// TestALinterConfigThatIsALinkStopsNoPlan: a config that is a link is not
// read; init and upgrade make their plan, say why of its tool, leave it out of
// the record and record the others.
// Risk: the command dies on a nil function, or names a tool it did not read.
func TestALinterConfigThatIsALinkStopsNoPlan(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"init", "upgrade"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			got := placersShipping(secondShips(true, true))[command](t, map[string]string{ownAt: ownThree, "elsewhere": otherText},
				func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := secondInstalled(w, root)
					w.Link(root, otherOwn, "elsewhere")
					return p
				})
			if have, there := got.w.File(got.root, weakerFile); got.word != model.Done || !there || have != recordedOff {
				t.Errorf("%s %s: the record holds %q, there %v", got.word, got.why, have, there)
			}
			var said []string
			for _, s := range got.plan.Sections {
				if strings.HasPrefix(s.Title, "Tools left out") {
					said = append(said, s.Lines...)
				}
			}
			if len(said) != 1 || !strings.HasPrefix(said[0], "other: a config of other was not compared: "+otherOwn) {
				t.Errorf("the plan says %q", said)
			}
		})
	}
}

// TestAToolIsNamedOnlyWhereItsLinesCanBeRecorded: a tool whose manifest
// lists no file of the project's, or whose plugin does not compare, is not
// named in the record.
// Risk: it is named with no line, and its old lines fail for good once a
// release reads them.
func TestAToolIsNamedOnlyWhereItsLinesCanBeRecorded(t *testing.T) {
	t.Parallel()
	for name, ships := range map[string]func(*testing.T, map[string]string){
		"no file listed": secondShips(false, true),
		"no comparison":  secondShips(true, false),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := placersShipping(ships)["init"](t, map[string]string{ownAt: ownThree}, secondInstalled)
			if have, there := got.w.File(got.root, weakerFile); got.word != model.Done || !there || have != recordedOff {
				t.Errorf("%s %s: the record holds %q, there %v", got.word, got.why, have, there)
			}
		})
	}
}

// TestTheHeldReleaseRecordsASecondToolOnce: at the held release, with a record
// that names one tool, a weaker should line of a second one fails check;
// upgrade records it and check passes it. A second tool that cannot be
// recorded is owed nothing. A tool compared by what it prints is run by
// upgrade, under the lock too, and recorded the same way.
// Risk: the second tool's line fails for good, or an upgrade is owed for ever.
func TestTheHeldReleaseRecordsASecondToolOnce(t *testing.T) {
	t.Parallel()
	held := func(t *testing.T, config, prints bool) (upProject, *porttest.World) {
		t.Helper()
		compares := mergesOwn()
		compares[1] = strings.Replace(compares[1], `"build"]`, `"build", "compare"]`, 1)
		ships := secondShips(config, true)
		u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: compares}
		u.ships = func(release map[string]string) { ships(t, release) }
		u.files = map[string]string{upLock: presetHolds(t, u, ""), ownAt: "", otherOwn: otherText, weakerFile: standinRow}
		u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			_, o := bothInstalled(w, rootOf(t, w))
			if prints {
				runsToPrint(w, o, "other")
				w.SeedTool("other", model.Found{Path: "/tools/other", Version: "1.0.0"})
				w.SeedStep("other", plugin.Result{Kind: plugin.KindRun})
			}
			approvesShipped(w, u.release(t, "1.0.0"))
		}
		var w *porttest.World
		if prints {
			u.ask = func(a *coreapi.ProjectAsk) { runsTools(w, a) }
		}
		w = upWorld(t, u)
		return u, w
	}
	apply := func(t *testing.T, w *porttest.World, u upProject) {
		t.Helper()
		ch, refusal, err := upgradeIn(t, w, u)
		if refusal != nil || err != nil {
			t.Fatalf("got %+v, %v; want a plan", refusal, err)
		}
		if got := ch.Apply(t.Context(), ""); got.Word != model.Done {
			t.Fatalf("not applied: %+v", got)
		}
	}
	nothing := func(t *testing.T, w *porttest.World, u upProject) {
		t.Helper()
		if _, refusal, err := upgradeIn(t, w, u); refusal != nil || !errors.Is(err, coreapi.ErrNothingToUpgrade) {
			t.Errorf("got %+v, %v; want nothing to upgrade", refusal, err)
		}
	}
	for name, prints := range map[string]bool{"a file listed": false, "compared by its prints": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u, w := held(t, true, prints)
			root := rootOf(t, w)
			// a plan reads the release into the cache, which check reads it from
			if _, refusal, err := upgradeIn(t, w, u); refusal != nil || err != nil {
				t.Fatalf("got %+v, %v; want a plan", refusal, err)
			}
			if before := weakerFindings(t, w, root); len(before) != 1 || before[0].Advisory || !before[0].Fails() {
				t.Fatalf("before: %+v", before)
			}
			apply(t, w, u)
			if have, _ := w.File(root, weakerFile); !strings.Contains(have, otherRow) || !strings.Contains(have, `"rule":"base.errors.7"`) {
				t.Errorf("the record holds %q", have)
			}
			if after := weakerFindings(t, w, root); len(after) != 1 || !after[0].Advisory || after[0].Fails() {
				t.Errorf("after: %+v", after)
			}
			nothing(t, w, u)
		})
	}
	t.Run("no file listed", func(t *testing.T) {
		t.Parallel()
		u, w := held(t, false, false)
		nothing(t, w, u)
	})
}
