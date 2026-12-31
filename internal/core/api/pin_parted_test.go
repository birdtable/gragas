package coreapi_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	liftsWeb  = `{"format": 1, "skip": [{"rule": "go.errors.1", "lift": true, "reason": "web holds it"}]}` + "\n"
	webPin    = "web/.gragas/pin.json"
	liftedOne = "go.errors.1"
)

// atRoot is the root folder among the folders that are built.
const atRoot = ""

// TestALiftedRuleIsBuiltInItsPackageAlone: the build is not told to leave a
// lifted rule out of the project, hands it in the package's entries and in no
// other, and says of a tool with one config that it can't part folders.
// Planted failures: the rule is left out for the whole project, or built
// everywhere, or nothing is said of one config.
func TestALiftedRuleIsBuiltInItsPackageAlone(t *testing.T) {
	t.Parallel()
	const all = `{"rule": "go.errors.1","reason":"r"}`
	for name, c := range map[string]struct {
		one          bool
		skips, lifts string
		left         []string
		holds        map[string]bool
	}{
		"by package": {},
		"one config": {one: true},
		"a skip of two folders, one lifted": {
			skips: `{"rule": "go.errors.1","in":["api","web"],"reason":"r"}`,
			left:  []string{"api"}, holds: map[string]bool{atRoot: true, "web": true},
		},
		"a skip of a folder, lifted below it": {
			skips: `{"rule": "go.errors.1","in":["web"],"reason":"r"}`, lifts: "web/src",
			holds: map[string]bool{atRoot: true, "web": false, "web/src": true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var built []plugin.BuildRequest
			if c.skips == "" {
				c.skips, c.holds = all, map[string]bool{atRoot: false, "web": true}
			}
			lifts := "web"
			if c.lifts != "" {
				lifts = c.lifts
			}
			p := placedProject{
				own: "d on\n", skips: c.skips, tags: `,"kind:cli","kind:service"`,
				bundle: oneStandinRule(t),
				files:  map[string]string{lifts + "/.gragas/pin.json": liftsWeb, lifts + "/a.go": "package a\n", "api/a.go": "package a\n"},
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := reads(w, root)
					if scope := "repository"; c.one {
						p.Facts.Build.Readback = &plugin.PresetReadback{Scope: &scope}
					}
					p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
						return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
					}
					p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
						built = append(built, in)
						return builtConf(presetKeys), nil
					}
					return p
				},
				wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
					a.Today, a.OpenHistory = func() string { return "2027-01-01" }, nil
					a.Files.Manifest = ".gragas/manifest.json"
				},
			}
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if len(built) == 0 {
				t.Fatalf("never built: %q %+v", placedSaid(got), got.NotChecked)
			}
			for _, in := range built {
				holds := map[string]bool{}
				for _, pkg := range in.Packages {
					holds[pkg.Folder] = slices.ContainsFunc(pkg.Entries, func(e plugin.BuildEntry) bool { return slices.Contains(e.Rules, liftedOne) })
				}
				var left []string
				for _, l := range in.LeftOut {
					left = append(left, l.Folders...)
				}
				if !slices.Equal(left, c.left) {
					t.Errorf("left_out %+v, want the folders %q", in.LeftOut, c.left)
				}
				for folder, want := range c.holds {
					if got, ok := holds[folder]; !ok || got != want {
						t.Errorf("the rule by package %v, want %q: %v", holds, folder, want)
					}
				}
			}
			said := placedSaid(got)
			for _, n := range got.NotChecked {
				said += "\n" + n.Msg
			}
			if strings.Contains(said, "one config for the whole repository") != c.one {
				t.Errorf("said of one config: want %v: %s", c.one, said)
			}
		})
	}
}

// TestALiftedRuleIsCountedAndALiftOfNothingIsAFinding: a rule skipped for good
// and lifted in a package is open and counted as required, its row left out
// stays the project's, and a lift that takes back no skip is a finding at its
// pin. Planted failures: the rule is out of the counts, or a lift of nothing
// passes.
func TestALiftedRuleIsCountedAndALiftOfNothingIsAFinding(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		skipped  string
		counted  bool
		finding  bool
		rows     int
		required int
	}{
		"lifted":          {skipped: liftedOne, counted: true, rows: 1, required: 2},
		"nothing to lift": {skipped: "go.errors.2", counted: true, finding: true, rows: 1, required: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l := projectOf(t, goRules(rule(liftedOne, "active", "task", "gate"), rule("go.errors.2", "active", "task", "lint")),
				map[string]string{"Taskfile.yml": taskfileWith, webPin: liftsWeb}, "go")
			l.Pin.Skips = []model.Skip{skipAt(c.skipped, ".", "")}
			a := asked()
			a.Files.Manifest = ".gragas/manifest.json"
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if got.Holds == nil {
				t.Fatalf("no record: %+v", got.NotChecked)
			}
			open := slices.ContainsFunc(got.Holds.Open, func(o model.OpenRuleRecord) bool { return o.Rule == liftedOne })
			if open != c.counted {
				t.Errorf("open: %v, want %v: %+v", open, c.counted, got.Holds)
			}
			if r := got.Holds.Required; r == nil || r.CanFail+r.NoCheck+r.OnlyWarns+r.NoPlugin+r.NotProven+r.Reader+r.NotHeld+r.Waived+r.NotCompared != c.required {
				t.Errorf("required %+v, want %d rules", r, c.required)
			}
			if len(got.Holds.LeftOut) != c.rows || c.rows == 1 && got.Holds.LeftOut[0].Path != "." {
				t.Errorf("left out %+v, want %d row of the project's", got.Holds.LeftOut, c.rows)
			}
			found := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
				return f.File == webPin && strings.Contains(f.Msg, "lifts nothing")
			})
			if found != c.finding {
				t.Errorf("a lift of nothing found: %v, want %v: %+v", found, c.finding, got.Findings)
			}
		})
	}
}

// TestARuleAPackageLostSinceTheMergeBaseIsAFinding: a must rule that a package
// lost by a deleted pin, a deleted lift or a deleted take line is a finding.
// Planted failure: the base's package pins are not read.
func TestARuleAPackageLostSinceTheMergeBaseIsAFinding(t *testing.T) {
	t.Parallel()
	const takesOne = `{"format": 1, "take": [{"rule": "go.errors.1"}]}` + "\n"
	const empty = `{"format": 1}` + "\n"
	root := func(members string) string {
		return `{"format": 1, "rulebooks": [{"name": "example", "source": "book"` + members
	}
	skipped := root(`}], "tags": ["part:go"], "skip": [{"rule": "go.errors.1", "reason": "r"}]}` + "\n")
	taking := root(`, "take": [{"rule": "go.errors.2"}]}], "tags": ["part:go"]}` + "\n")
	for name, c := range map[string]struct {
		pin, was, now, says string
		gone                string
	}{
		"a deleted pin with a lift": {pin: skipped, was: liftsWeb, says: "no longer lifts"},
		"a deleted lift":            {pin: skipped, was: liftsWeb, now: empty, says: "no longer lifts"},
		"a deleted take line":       {pin: taking, was: takesOne, now: empty, says: "no longer takes"},
		"nothing lost":              {pin: taking, was: takesOne, now: takesOne},
		"a lift given up by a skip": {pin: skipped, was: liftsWeb, now: `{"format": 1, "skip": [{"rule": "go.errors.1", "reason": "r"}]}` + "\n"},
		"a folder deleted whole":    {pin: skipped, was: liftsWeb, gone: "web"},
		"a folder that is a project now": {pin: skipped, was: liftsWeb, gone: "project",
			now: root(`}], "tags": ["part:go"]}` + "\n")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := map[string]string{".gragas/pin.json": c.pin, webPin: c.was, "web/a.go": "package a\n"}
			work := map[string]string{".gragas/pin.json": c.pin, "web/a.go": "package a\n"}
			if c.gone == "web" {
				delete(work, "web/a.go")
			}
			if c.now != "" {
				work[webPin] = c.now
			}
			w, l := projectOf(t, goRules(rule(liftedOne, "active", "task", "gate"), rule("go.errors.2", "active", "task", "lint")), work, "go")
			w.SeedRepo(l.Root, porttest.Repo{Index: work,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
			if c.pin == skipped {
				l.Pin.Skips = []model.Skip{skipAt(liftedOne, ".", "")}
			} else {
				l.Pin.Take = []model.Take{{Rule: "go.errors.2"}}
			}
			a := asked()
			a.BaseRef, a.Files.Manifest = "origin/main", ".gragas/manifest.json"
			a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var lost []string
			for _, f := range ofKind(got, model.GateTierContract) {
				lost = append(lost, f.Msg)
				if strings.Contains(f.Msg, "no longer lifts") && !strings.Contains(f.Fix, `{"rule": "go.errors.1", "reason": `) {
					t.Errorf("the fix names no way to give the lift up: %q", f.Fix)
				}
			}
			switch {
			case c.says == "" && len(lost) != 0:
				t.Errorf("found %q, want none", lost)
			case c.says != "" && (len(lost) != 1 || !strings.Contains(lost[0], webPin+" "+c.says) || !strings.Contains(lost[0], liftedOne)):
				t.Errorf("found %q, want one of %s %s: %+v", lost, webPin, c.says, got.NotChecked)
			}
		})
	}
}

// TestExplainNamesThePackageThatDecides: a path of a package that lifts a skip
// lists the rule and names the package, and a path beside it does neither.
// Planted failure: explain reads no package's pin.
func TestExplainNamesThePackageThatDecides(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	files := tableBook("book/", func(b *model.Book) {
		undecidedBook(b)
		b.Rules = goRules(rule(liftedOne, "active", "task", "gate"))
	})
	files[".git"] = "gitdir: elsewhere\n"
	files[".gragas/pin.json"] = `{"format": 1, "rulebooks": [{"name": "example", "source": "book"}], "tags": ["part:go"], "skip": [{"rule": "go.errors.1", "reason": "r"}]}` + "\n"
	files["web/.gragas/pin.json"] = liftsWeb
	files["web/a.go"], files["api/a.go"] = "package a\n", "package a\n"
	root := w.Seed("proj", files)
	for asked, lifted := range map[string]bool{"web/a.go": true, "api/a.go": false} {
		got, err := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), pinFile, []string{asked}, packages())
		if err != nil {
			t.Fatal(err)
		}
		listed := slices.ContainsFunc(got.Rules, func(r model.PathRule) bool { return r.Rule == liftedOne })
		named := slices.Contains(got.Layers, "package web lifts the project's skip of go.errors.1: web holds it")
		if listed != lifted || named != lifted {
			t.Errorf("%s: listed %v and named %v, want %v: %q %+v", asked, listed, named, lifted, got.Layers, got.Rules)
		}
	}
}

// TestALiftedSkipsWordsAreJudgedAlike: a rule the project leaves out and a
// package takes back may be worded and given a value: check and upgrade take
// the line, and verify proves the project's examples of the rule.
// Planted failure: one of them reads the pin without its packages' pins.
func TestALiftedSkipsWordsAreJudgedAlike(t *testing.T) {
	t.Parallel()
	lifts := func(rule string) string {
		return `{"format": 1, "skip": [{"rule": "` + rule + `", "lift": true, "reason": "web holds it"}]}` + "\n"
	}
	const skip = `"skip": [{"rule": "%s", "reason": "r"}]`
	leftOut := func(t *testing.T, got model.ProjectCheck) {
		t.Helper()
		for _, f := range got.Findings {
			if strings.Contains(f.Msg, "left out") {
				t.Errorf("check finds %s", f.Msg)
			}
		}
	}

	files := skipping(t)
	const line = `{"rule": "base.errors.1", "examples": {"good": "ex/good.go", "bad": "ex/bad.go"}, "reason": "r"}`
	files[verifyPin] = strings.TrimSuffix(files[verifyPin], "\n}\n") + ",\n  " + fmt.Sprintf(skip, "base.errors.1") + ",\n  \"change\": [" + line + "]\n}\n"
	files["lint.json"], files["ex/good.go"], files["ex/bad.go"] = "{}\n", "package ours\n", "package ours // bad\n"
	files[webPin], files["web/a.go"] = lifts("base.errors.1"), "package a\n"
	e, steps := verifyWorldOf(t, false, "errors.go:1:wrap-errors:wrap the error\n", verifyChange{files: files})
	e.SeedRepo(e.root, porttest.Repo{Index: files})
	e.ask.OpenHistory = func() (port.History, error) { return steps.ports.History, nil }
	ask := e.ask
	a := asked()
	ask.Readers, ask.Today, ask.NamesFile = a.Readers, a.Today, a.NamesFile
	// the check reads no tool: the pin is what is judged here
	ask.Plugins.Plugins = nil
	checked, err := coreapi.CheckProjectAt(t.Context(), steps.ports, string(e.root), verifyPin, ask)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	leftOut(t, checked)
	proven, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(proven.Rules) != 1 || proven.Rules[0].Answer != model.VerifyHolds || steps.runs == 0 {
		t.Errorf("verify = %+v after %d runs, want the lifted rule to hold", proven.Rules, steps.runs)
	}

	u := limits(t, `{"rule": "std.errors.1", "value": 20, "sentence": "Keep the limit.", "reason": "r"}`, 12)
	ships := u.ships
	u.ships = func(files map[string]string) {
		// check holds the pin's part to the release
		files["rulebook.json"] = withThePart(t, files["rulebook.json"])
		ships(files)
	}
	u.files[pinFile] = strings.Replace(u.files[pinFile], `"change": [`, fmt.Sprintf(skip, "std.errors.1")+",\n  \"change\": [", 1)
	u.files[webPin], u.files["web/a.go"] = lifts("std.errors.1"), "package a\n"
	u.ask = func(a *coreapi.ProjectAsk) { a.Files.Manifest, a.OpenHistory = upManifest, nil }
	w := upWorld(t, u)
	ch := planned(t, w, u)
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
	}
	after, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, u.asked(w))
	if err != nil {
		t.Fatalf("check after the upgrade: %v", err)
	}
	leftOut(t, after)
}

// TestALiftedSkipsLineIsTakenWithAHarness: a project opted in to a harness holds
// words or a value for a rule it skips and a package lifts. The upgrade, the
// opt-in and explain take the line as check does.
func TestALiftedSkipsLineIsTakenWithAHarness(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"words":   `{"rule": "std.errors.1", "sentence": "Hold the house limit.", "reason": "r"}`,
		"a value": `{"rule": "std.errors.1", "value": 20, "reason": "r"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := limits(t, line, 12)
			ships := u.ships
			u.ships = func(files map[string]string) {
				files["rulebook.json"] = withThePart(t, files["rulebook.json"])
				files["plugins/fixture/1.0.0/plugin.json"], files["plugins/fixture/1.0.0/plugin.wasm"] = string(harnessManifest("fixture", "1.0.0")), string(listWasm())
				ships(files)
			}
			u.files[pinFile] = strings.Replace(u.files[pinFile], `"change": [`, `"skip": [{"rule": "std.errors.1", "reason": "r"}],`+"\n  "+`"change": [`, 1)
			u.files[webPin], u.files["web/a.go"] = `{"format": 1, "skip": [{"rule": "std.errors.1", "lift": true, "reason": "web holds it"}]}`+"\n", "package a\n"
			from := u.release(t, "1.0.0")
			u.files[upLock] = upLockOf("1.0.0", porttest.TreeSum(from), from)
			optedInto(t)(u.files)
			to := u.release(t, "1.2.0")
			u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				t.Helper()
				// the store holds the one rule for the agent files
				w.SeedStore(porttest.StoreSeed{Others: func(q string) model.StoreRows {
					if !strings.Contains(q, "AS statement") || !strings.Contains(q, "g.excluded") {
						return model.StoreRows{}
					}
					return model.StoreRows{Columns: []string{"rulebook", "part", "tags", "excluded", "patterns", "rule_id", "statement", "page"},
						Rows: [][]any{{"fixture", "std", "", "", "**/*.go", "std.errors.1", "Theirs.", ""}}}
				}})
				w.SeedAssets(withTheQueries(t))
				approvesShipped(w, to)
			}
			u.ask = func(a *coreapi.ProjectAsk) { a.Files.Manifest, a.OpenHistory = upManifest, nil }
			w := upWorld(t, u)
			if done := planned(t, w, u).Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
			}
			want := map[string]string{"words": "Hold the house limit.", "a value": "[this project: "}[name]
			said := func() {
				t.Helper()
				index, _ := w.File(upRepo, ".harness/rules/INDEX.md")
				rules, _ := w.File(upRepo, ".harness/rules/fixture-std.md")
				if !strings.Contains(index+rules, want) {
					t.Errorf("no file for agents says %q:\n%s\n%s", want, index, rules)
				}
			}
			said()

			var b porttest.Bundles
			b.Put(upRepo, model.PluginRef{Name: "fixture", Version: "1.0.0"}, harnessManifest("fixture", "1.0.0"), listWasm())
			optIn := coreapi.AgentsIn(t.Context(), withBundles(w.Ports(), &b), upRepo, []string{"fixture"}, u.asked(w))
			lines := coreapi.Lines{Command: "gragas init --agents", Applies: "gragas init --agents --apply", Who: "gragas init"}
			// the upgrade wrote the files, so the opt-in finds nothing to write
			if out, ok := optIn(lines, "run-2", "v1.0.0").Preview(t.Context()); !ok && !out.Nothing {
				t.Errorf("the opt-in was refused: %v (%v)", out.Refusal, out.Cause)
			}

			got, err := coreapi.ExplainProject(t.Context(), w.Ports(), upRepo, pinFile, []string{"std.errors.1"}, u.asked(w))
			if err != nil {
				t.Fatalf("explain: %v", err)
			}
			if name == "words" && (got.Says == nil || !strings.Contains(fmt.Sprintf("%+v", *got.Says), "Hold the house limit.")) {
				t.Errorf("explain says %+v, want the project's sentence", got.Says)
			}
		})
	}
}

// TestInitAndAClaimTakeALiftedSkipsLine: init over a pin that has no lock, and
// the commands of a claim, take a line of a rule the pin skips and a package
// lifts, as check does.
func TestInitAndAClaimTakeALiftedSkipsLine(t *testing.T) {
	t.Parallel()
	const lift = `{"format": 1, "skip": [{"rule": "go.errors.1", "lift": true, "reason": "web holds it"}]}` + "\n"
	t.Run("init", func(t *testing.T) {
		t.Parallel()
		pin := strings.TrimSuffix(strings.TrimRight(builtPin(), "\n"), "}") + `,
  "skip": [{"rule": "std.errors.1", "reason": "r"}],
  "change": [{"rule": "std.errors.1", "sentence": "Hold the house limit.", "reason": "r"}]}` + "\n"
		w, root, f := unlocked(t, func() map[string]string {
			return map[string]string{".gragas/pin.json": pin, "web/.gragas/pin.json": strings.ReplaceAll(lift, "go.errors.1", "std.errors.1")}
		})
		f.Files.Manifest = ".gragas/manifest.json"
		if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
			t.Errorf("init ended %s: %v, %v", out.Word, out.Refusal, out.Cause)
		}
	})
	t.Run("claim", func(t *testing.T) {
		t.Parallel()
		w, ports, ask, start := plainCommand().read(t)
		pin, _ := w.File(model.Root(start), ".gragas/pin.json")
		pin = strings.Replace(pin, `"change":`, `"skip": [{"rule": "go.errors.1", "reason": "r"}], "change":`, 1)
		for at, data := range map[string]string{".gragas/pin.json": pin, "web/.gragas/pin.json": lift, "web/a.go": "package a\n"} {
			if err := ports.Writer.Replace(model.Root(start), at, []byte(data)); err != nil {
				t.Fatal(err)
			}
		}
		ask.Files.Manifest, ask.OpenHistory = ".gragas/manifest.json", nil
		got, err := coreapi.ShowClaimCommands(t.Context(), ports, start, ".gragas/pin.json", ask)
		if err != nil || len(got) != 1 {
			t.Errorf("%d commands are shown: %v", len(got), err)
		}
	})
}

// TestOnCIAClaimOfALiftedSkipsRuleReadsThePackagesAtTheBase: CI judges the
// claim's line over the packages the merge base holds, wherever the change has
// put or taken them since.
// Planted failure: the base's lines are judged over no package's pin, or over
// today's, and nothing runs.
func TestOnCIAClaimOfALiftedSkipsRuleReadsThePackagesAtTheBase(t *testing.T) {
	t.Parallel()
	const lift = `{"format": 1, "skip": [{"rule": "go.errors.1", "lift": true, "reason": "web holds it"}]}` + "\n"
	skipped := func(pin string) string {
		return strings.Replace(pin, `"change":`, `"skip": [{"rule": "go.errors.1", "reason": "r"}], "change":`, 1)
	}
	for name, c := range map[string]struct {
		now  bool // the project of today holds the skip and the package
		base func(files map[string]string)
	}{
		"as at the base": {now: true, base: func(map[string]string) {}},
		"the package's pin moved since": {now: true, base: func(files map[string]string) {
			files["old/.gragas/pin.json"], files["old/a.go"] = files["web/.gragas/pin.json"], files["web/a.go"]
			delete(files, "web/.gragas/pin.json")
			delete(files, "web/a.go")
		}},
		"the skip and the package gone since": {base: func(files map[string]string) {
			files[".gragas/pin.json"] = skipped(files[".gragas/pin.json"])
			files["web/.gragas/pin.json"], files["web/a.go"] = lift, "package a\n"
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := ranClaim(t, plainCommand())
			r.ask.CI, r.ask.Files.Manifest = true, ".gragas/manifest.json"
			if c.now {
				root, files := r.files(t)
				for at, data := range map[string]string{".gragas/pin.json": skipped(files[".gragas/pin.json"]), "web/.gragas/pin.json": lift, "web/a.go": "package a\n"} {
					if err := r.ports.Writer.Replace(root, at, []byte(data)); err != nil {
						t.Fatal(err)
					}
				}
			}
			r.atBase(t, c.base)
			// the repository tracks today's files, as atBase seeds none
			root, today := r.files(t)
			base := maps.Clone(today)
			c.base(base)
			commit := strings.Repeat("b", 40)
			r.world.SeedRepo(root, porttest.Repo{
				Heads: map[string]porttest.Rev{"main": {Commit: commit, Files: base}},
				Bases: map[[2]string]string{{"main", "HEAD"}: commit},
				Index: today,
			})
			if got := r.claim(t); got.Answer != model.ClaimProven {
				t.Errorf("%+v", got)
			}
		})
	}
}
