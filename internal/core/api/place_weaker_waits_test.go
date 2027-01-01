package coreapi_test

// A tool whose own config still stands is not named in the record of weaker
// lines, and a weaker line of no rule is recorded.

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	// ownStep is init's step for standin.yml, without the command that records
	ownStep = "standin takes standin.yml when it runs without --config; " +
		"move its lines to .gragas/presets/standin/project.json and delete it, then type gragas preset --apply"
	noRuleLine = `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"","text":"b on {\"max\":9}","theirs":"\"none\"","tool":"standin"}` + "\n"
	noRuleHeld = standinRow + noRuleLine
)

// ownConfigured is comparingBound whose plugin says standin.yml is a config of
// its own, over ownThree.
func ownConfigured(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	p := comparingBound(w, root)
	// a changed release has no stand-in of its own for the other tool
	servedBy(w, root, "other", "1.0.0", "other")
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"standin.yml"}, Beside: []string{"package.json"}}
	return p
}

// configuredRelease has the release's manifest of standin say that it compares,
// and that standin.yml is a config of its own.
func configuredRelease(t *testing.T, release map[string]string) {
	t.Helper()
	at := "plugins/standin/1.0.0/plugin.json"
	// a release that places nothing ships no plugin of it
	if release[at] == "" {
		return
	}
	for _, changed := range [][]string{ownConfig(), {`"build"]`, `"build", "compare"]`}} {
		if !strings.Contains(release[at], changed[0]) {
			t.Fatalf("the plant %q is not in the manifest", changed[0])
		}
		release[at] = strings.Replace(release[at], changed[0], changed[1], 1)
	}
}

// TestAToolIsNotNamedWhileItsOwnConfigStands: where the project's own config
// of a tool still stands and no line was named weaker, init does not name the
// tool in the record, and its step ends on the upgrade that does. A weaker line
// that was named is recorded as before.
// Risk: the tool is named over a file nobody compared, and its lines then fail
// for good once they are moved.
func TestAToolIsNotNamedWhileItsOwnConfigStands(t *testing.T) {
	t.Parallel()
	const upgrades = ", add the placed files to git and then gragas upgrade --apply"
	for name, c := range map[string]struct {
		files map[string]string
		named bool
		step  string
	}{
		"its config stands":       {files: map[string]string{"standin.yml": "a off\n"}, step: ownStep + upgrades},
		"and a weaker line":       {files: map[string]string{"standin.yml": "a off\n", ownAt: ownThree}, named: true, step: ownStep},
		"no config of its own":    {named: true},
		"weaker lines, no config": {files: map[string]string{ownAt: ownThree}, named: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{".git": "gitdir: elsewhere\n"}
			maps.Copy(files, c.files)
			got := placersShipping(configuredRelease)["init"](t, files, ownConfigured)
			if got.word != model.Done {
				t.Fatalf("init: %s %s", got.word, got.why)
			}
			have, _ := got.w.File(got.root, weakerFile)
			if strings.Contains(have, `"tool":"standin"`) != c.named {
				t.Errorf("the record %q, want standin named %v", have, c.named)
			}
			notes := got.notes
			at := slices.IndexFunc(notes, func(n string) bool { return strings.HasPrefix(n, "standin takes") })
			switch {
			case c.step == "" && at >= 0:
				t.Errorf("a step for no config: %q", notes[at])
			case c.step != "" && (at < 0 || notes[at] != c.step):
				t.Errorf("the notes %q, want the step %q", notes, c.step)
			}
		})
	}
}

// TestAnUpgradeNamesTheToolOnceItsOwnConfigIsGone: an upgrade typed while the
// config stands names no tool, and the one typed after the move records the
// lines. A tool the record at hand names gains nothing by a new config.
// Risk: the upgrade before the move closes the door that init left open.
func TestAnUpgradeNamesTheToolOnceItsOwnConfigIsGone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files  map[string]string
		record string // what it holds after the upgrade, "" for none
	}{
		"before the move": {files: map[string]string{"standin.yml": "a off\n", ownAt: ""}},
		"after the move":  {files: map[string]string{ownAt: ownThree}, record: recordedOff},
		"a tool already named gains nothing": {
			files:  map[string]string{ownAt: ownThree, "standin.yml": "a off\n", weakerFile: standinRow},
			record: standinRow,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := placersShipping(configuredRelease)["upgrade"](t, c.files, ownConfigured)
			if got.word != model.Done {
				t.Fatalf("upgrade: %s %s", got.word, got.why)
			}
			have, _ := got.w.File(got.root, weakerFile)
			if c.record == "" && strings.Contains(have, `"tool":"standin"`) {
				t.Errorf("standin is named: %q", have)
			}
			if c.record != "" && have != c.record {
				t.Errorf("the record holds %q, want %q", have, c.record)
			}
		})
	}
}

// TestAWeakerLineOfNoRuleIsRecorded: init records a weaker line that belongs to
// no rule, by its tool, file, text and value.
// Risk: a setting such as a linter set's default fails a project that did
// every step, and no command records it.
func TestAWeakerLineOfNoRuleIsRecorded(t *testing.T) {
	t.Parallel()
	got := placers()["init"](t, map[string]string{".git": "gitdir: elsewhere\n", ownAt: weakerText + "\n"}, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := comparingBound(w, root)
		p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: in.Own[0].Path, Line: 1, EndLine: 1, Rule: "",
				Verdict: plugin.VerdictWeaker, Looser: new(true), Theirs: canon.String("none"), Folders: []string{}}}}, nil
		}
		return p
	})
	if got.word != model.Done {
		t.Fatalf("init: %s %s", got.word, got.why)
	}
	if have, _ := got.w.File(got.root, weakerFile); have != noRuleHeld {
		t.Errorf("the record holds %q, want %q", have, noRuleHeld)
	}
}

// TestARecordedLineOfNoRuleExcusesItsOwnLineOnly: a recorded line of no rule is
// listed and fails nothing while its value is as recorded; another value fails;
// one added since the merge base is a finding; and a must rule that the config
// leaves out stays a finding of its own.
// Risk: a record of no rule clears more than its line, or is a way to add one.
func TestARecordedLineOfNoRuleExcusesItsOwnLineOnly(t *testing.T) {
	t.Parallel()
	const gained = "that it had not at the merge base"
	for name, c := range map[string]struct {
		record  string
		base    map[string]string
		theirs  string
		missing bool // go.errors.9 is left out too
		fails   bool // the line
		gained  bool
	}{
		"no record":                {fails: true},
		"recorded":                 {record: noRuleHeld},
		"another value":            {record: noRuleHeld, theirs: "fast", fails: true},
		"added since the base":     {record: noRuleHeld, base: map[string]string{weakerFile: standinRow}, gained: true},
		"held at the base":         {record: noRuleHeld, base: map[string]string{weakerFile: noRuleHeld}},
		"a must rule left out too": {record: noRuleHeld, missing: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			if c.record != "" {
				files[weakerFile] = c.record
			}
			theirs := c.theirs
			if theirs == "" {
				theirs = "none"
			}
			line := plugin.CompareLine{File: ownAt, Line: 1, EndLine: 1, Verdict: plugin.VerdictWeaker, Looser: new(true), Theirs: canon.String(theirs), Folders: []string{}}
			var missing []plugin.Missing
			if c.missing {
				missing = []plugin.Missing{{Rule: "go.errors.9", Folders: []string{}}}
			}
			got := comparedWith(t, files, c.base, plugin.CompareResponse{Lines: []plugin.CompareLine{line}, Missing: missing})
			at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "is weaker than release") })
			if at < 0 {
				t.Fatalf("no finding of the line: %+v rows %+v", got.Findings, got.NotChecked)
			}
			if got.Findings[at].Fails() != c.fails {
				t.Errorf("the line: %+v, want failing %v", got.Findings[at], c.fails)
			}
			added := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, gained) })
			if (added >= 0) != c.gained {
				t.Errorf("a finding of a gained line %v, want %v: %+v", added >= 0, c.gained, got.Findings)
			} else if added >= 0 && !got.Findings[added].Fails() {
				t.Errorf("the gained line does not fail: %+v", got.Findings[added])
			}
			if c.missing && !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
				return f.Rule == "go.errors.9" && f.Fails() && strings.Contains(f.Msg, "without what")
			}) {
				t.Errorf("the missing must rule is excused: %+v", got.Findings)
			}
		})
	}
}

// comparedWith is weakerChecked of a comparison that answers got whole.
func comparedWith(t *testing.T, files, base map[string]string, got plugin.CompareResponse) model.ProjectCheck {
	t.Helper()
	var world *porttest.World
	var at0 model.Root
	out, _, err := placedProject{own: weakerText + "\n", files: files, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		world, at0 = w, root
		p := readsPlaced(w, root)
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) { return got, nil }
		w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
		return p
	}, manifest: ownConfig(), wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
		readsScratch(p, a)
		if base != nil {
			a.BaseRef = "main"
			commit := strings.Repeat("a", 40)
			world.SeedRepo(at0, porttest.Repo{Tags: map[string]porttest.Rev{"main": {Commit: commit, Files: base}}, Bases: map[[2]string]string{{"main", "HEAD"}: commit, {"HEAD", "HEAD"}: commit}})
		}
	}, bundle: boundStandin(t)}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
