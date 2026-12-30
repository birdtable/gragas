package coreapi_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// runs is the wiring of a tool that places a file, names it in its setting and
// has the command line of its own.
func runs(line string) string { return places + `, "wiring": {"run_line": "` + line + `"}` }

// judges is runs for a tool that judges the files of glob alone.
func judges(line, glob string) string {
	return places + `, "wiring": {"run_line": "` + line + `", "judges": ["` + glob + `"]}`
}

// alsoBinds gives the stand-in book of files a rule in force on the tool
// other-lint, whose binding holds more too.
func alsoBinds(files map[string]string, more string) {
	const rule = `"statement": "Name the operation that failed in the message.",`
	files[format.RulebookFile] = strings.Replace(files[format.RulebookFile], rule, rule+
		`"bindings": [{"tool": "other-lint", "target": "source", "key": "deny", "value": true, "severity": "error", "rung": 1, "run_point": "commit"`+more+`}],`, 1)
}

// betweenReleases is a project of the stand-in's part std whose lock holds release 1.0.0,
// with what was lays in it, and whose source has 1.2.0 with what now does.
func betweenReleases(t *testing.T, was, now func(files map[string]string)) upProject {
	t.Helper()
	return upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0",
		files: map[string]string{pinFile: strings.Replace(upPin("1.0.0"), "part:base", "part:std", 1)},
		ships: func(files map[string]string) {
			if strings.Contains(files["package.json"], `"version":"1.0.0"`) {
				was(files)
				return
			}
			now(files)
		}}
}

// movedBy is what the upgrade of u says of the lines, and its plan. With sums, a
// file of gragas' own, it gives the lock its first gragas row.
func movedBy(t *testing.T, u upProject, sums ...byte) (coreapi.AskedLines, model.Plan) {
	t.Helper()
	tiers := coreapi.LoadTiers(embedded(t).Ports().Assets)
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) {
		a.Tiers = tiers
		if ask != nil {
			ask(a)
		}
	}
	w := wordedWorld(t, u)
	w.SeedOutside("/names", "zorbquux\n")
	ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
		coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Checksums: sums, Build: "v9.0.0", Project: u.asked(w)})
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want a plan", r, err)
	}
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	return ch.Moved(), out.Plan
}

// shipsWired lays the plugin of tool with wiring in a release, and the preset
// file it places, conf.
func shipsWired(t *testing.T, tool, conf, wiring string, replace ...string) func(files map[string]string) {
	t.Helper()
	return func(files map[string]string) {
		shipsPlugin(t, files, tool, strings.ReplaceAll(wiring, "standin.conf", conf), replace...)
		files["presets/"+tool+"/"+conf] = placedText
	}
}

// besides is first and then the plugin of other-lint, bound by a rule.
func besides(t *testing.T, first func(map[string]string), wiring string, replace ...string) func(files map[string]string) {
	t.Helper()
	return func(files map[string]string) {
		first(files)
		alsoBinds(files, "")
		shipsWired(t, "other-lint", "other.conf", wiring, replace...)(files)
	}
}

// shortly is each of lines as its kind, tool, hook and text.
func shortly(lines ...model.WiringLine) []string {
	var out []string
	for _, l := range lines {
		out = append(out, strings.Join(strings.Fields(string(l.Kind)+" "+l.Tool+" "+l.Tier+" "+l.Text), " "))
	}
	return out
}

// TestAnUpgradeSaysWhichLinesOfTheProjectChange: the lines init prints over the
// release a lock holds are compared with those of the target. A tool that comes
// gives its lines, one that goes has them named, a line that reads otherwise or
// moves to another hook is one changed line, and releases that ask alike give none.
// Risk: a project moves on, and its hook runs a command the release no longer knows.
func TestAnUpgradeSaysWhichLinesOfTheProjectChange(t *testing.T) {
	t.Parallel()
	one := shipsWired(t, "golangci-lint", "standin.conf", runs("{tool} ./..."))
	two := besides(t, one, runs("{tool} --all"))
	pushed := func(files map[string]string) {
		one(files)
		files[format.RulebookFile] = strings.ReplaceAll(files[format.RulebookFile], `"run_point": "commit"`, `"run_point": "push"`)
	}
	others := []string{"setting other-lint --config .gragas/presets/other-lint/other.conf", "run other-lint other-lint --all", "hook other-lint pre-commit other-lint --all"}
	for name, c := range map[string]struct {
		was, now       func(map[string]string)
		added, changed []string
		gone           []string
	}{
		"nothing differs": {was: two, now: two},
		"a tool comes":    {was: one, now: two, added: others},
		"a tool goes":     {was: two, now: one, gone: others},
		// init asks for no run line and no hook line of such a tool, and check for none
		"a tool comes with nothing to judge here": {was: one, now: besides(t, one, judges("{tool} --all", "**/*.absent"), `"needs": []`, `"needs": ["judges"]`), added: others[:1]},
		"a tool comes and has a file to judge":    {was: one, now: besides(t, one, judges("{tool} --all", "**/pin.json"), `"needs": []`, `"needs": ["judges"]`), added: others},
		"a command reads otherwise": {was: one, now: shipsWired(t, "golangci-lint", "standin.conf", runs("{tool} --all")), changed: []string{
			"run golangci-lint golangci-lint ./...", "run golangci-lint golangci-lint --all",
			"hook golangci-lint pre-commit golangci-lint ./...", "hook golangci-lint pre-commit golangci-lint --all"}},
		"a setting names another file": {was: one, now: shipsWired(t, "golangci-lint", "next.conf", runs("{tool} ./...")), changed: []string{
			"setting golangci-lint --config .gragas/presets/golangci-lint/standin.conf", "setting golangci-lint --config .gragas/presets/golangci-lint/next.conf"}},
		"the hook is another": {was: one, now: pushed, changed: []string{
			"hook golangci-lint pre-commit golangci-lint ./...", "hook golangci-lint pre-push golangci-lint ./..."}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := betweenReleases(t, c.was, c.now)
			u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				w.SeedRepo(model.Root(upRepo), porttest.Repo{Index: map[string]string{pinFile: "{}"}})
			}
			got, _ := movedBy(t, u)
			var changed []string
			for _, l := range got.Changed {
				changed = append(changed, shortly(*l.Was, l)...)
			}
			if added, gone := shortly(got.New...), shortly(got.Gone...); !slices.Equal(added, c.added) || !slices.Equal(changed, c.changed) || !slices.Equal(gone, c.gone) {
				t.Errorf("new %q\nchanged %q\ngone %q\nwant %q\n%q\n%q", added, changed, gone, c.added, c.changed, c.gone)
			}
			if got.None() != (len(c.added)+len(c.changed)+len(c.gone) == 0) || got.From != "1.0.0" || got.To != "1.2.0" || got.Unknown != "" {
				t.Errorf("none: %v, from %q to %q, unknown %q", got.None(), got.From, got.To, got.Unknown)
			}
		})
	}
}

// builtOther is betweenReleases for a tool other-lint whose files are built. The
// lock and the project hold its file where held says so, and with off the pin
// leaves out its one rule, so its plugin answers no file to load. With waits no
// plugin is approved, so none is built.
func builtOther(t *testing.T, was, now func(files map[string]string), held, off, waits bool) upProject {
	t.Helper()
	const at = ".gragas/presets/other-lint/other.conf"
	u := betweenReleases(t, was, now)
	if held {
		r := u.release(t, "1.0.0")
		u.files[upLock] = strings.Replace(upLockOf("1.0.0", porttest.TreeSum(r), r), `"tools":[]`, `"tools":[{"digest":"`+digest.Prefixed([]byte(placedText))+`","path":"`+at+`"}]`, 1)
		u.files[at] = placedText
	}
	answer := plugin.BuiltFile{Path: "other.conf", Role: plugin.RoleBuilt, Text: placedText}
	if off {
		u.files[pinFile] = strings.Replace(u.files[pinFile], `"tags"`, `"skip": [{"rule": "std.errors.2","reason":"r"}], "tags"`, 1)
		answer = plugin.BuiltFile{Path: "shown.json", Role: plugin.RoleShown, Text: "{}\n"}
	}
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		servedBy(w, rootOf(t, w), "golangci-lint", "1.0.0", "golangci-lint")
		s, own := servedBy(w, rootOf(t, w), "other-lint", "1.0.0", "other-lint"), "project.json"
		s.Facts.Build = &plugin.ManifestBuild{Names: []string{"other.conf", "shown.json"}, Inputs: []string{"other.conf"}, Own: &own}
		s.Facts.Provides = append(s.Facts.Provides, plugin.OpBuild)
		s.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{Files: []plugin.BuiltFile{answer}}, nil
		}
		if !waits {
			approvesShipped(w, u.release(t, "1.2.0"))
		}
	}
	return u
}

// TestAToolBuiltToNoFileHasNoLinesInAnUpgrade: a tool with nothing on has no file
// and nothing runs it, in the release moved to by what its build made and in the
// held one by the files the lock holds. So one that comes with nothing on brings no
// line, one that goes off has its lines named as gone, one that comes on has them
// as new, and one that is off in both has none. While the release's plugins wait
// for their approval nothing is built, so no line of a tool the lock holds no file
// of is new, and the plan says that they come after it.
// Risk: a person wires a command of a tool that has no file, and the hook is red.
func TestAToolBuiltToNoFileHasNoLinesInAnUpgrade(t *testing.T) {
	t.Parallel()
	one := shipsWired(t, "golangci-lint", "standin.conf", runs("{tool} ./..."))
	two := besides(t, one, runs("{tool} --all"), `"provides": ["entries"]`,
		`"provides": ["entries", "build"], "build": {"names": ["other.conf", "shown.json"], "inputs": ["other.conf"], "mark": false, "own": "project.json"}`)
	lines := []string{"run other-lint other-lint --all", "hook other-lint pre-commit other-lint --all"}
	setting := []string{"setting other-lint --config .gragas/presets/other-lint/other.conf"}
	// which lines its build asked for is not known without a run of it
	folder := append(slices.Clone(lines), "setting other-lint .gragas/presets/other-lint/")
	for name, c := range map[string]struct {
		was, now         func(map[string]string)
		held, off, waits bool
		later            bool
		added, gone      []string
	}{
		"it comes with nothing on":    {was: one, now: two, off: true},
		"it comes with something on":  {was: one, now: two, added: append(slices.Clone(setting), lines...)},
		"on before, nothing on now":   {was: two, now: two, held: true, off: true, gone: folder},
		"nothing on in both":          {was: two, now: two, off: true},
		"nothing on before, on now":   {was: two, now: two, added: append(slices.Clone(setting), lines...)},
		"on in both":                  {was: two, now: two, held: true},
		"it goes, and was on":         {was: two, now: one, held: true, gone: folder},
		"it goes, and nothing was on": {was: two, now: one},
		"waits, nothing on in both":   {was: two, now: two, off: true, waits: true, later: true},
		"waits, it comes":             {was: one, now: two, waits: true, later: true},
		"waits, on in both":           {was: two, now: two, held: true, waits: true},
		"waits, it goes, and was on":  {was: two, now: one, held: true, waits: true, gone: folder},
		// its lines were there with no build, so they are not new
		"waits, on in both and built from now": {was: besides(t, one, runs("{tool} --all")), now: two, waits: true, later: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, plan := movedBy(t, builtOther(t, c.was, c.now, c.held, c.off, c.waits))
			said := placedLines(plan)
			for _, s := range plan.Sections {
				said += "\n" + strings.Join(s.Lines, "\n")
			}
			if off := strings.Contains(said, "no file is placed for other-lint"); off != (c.off && !c.waits) {
				t.Fatalf("the tool built to no file: %v, want %v: %s", off, c.off && !c.waits, said)
			}
			if later := strings.Contains(said, "the lines that run it come then too"); later != c.later {
				t.Errorf("the plan says that lines come after the approval: %v, want %v: %s", later, c.later, said)
			}
			if added, gone := shortly(got.New...), shortly(got.Gone...); !slices.Equal(added, c.added) || !slices.Equal(gone, c.gone) || len(got.Changed) != 0 {
				t.Errorf("new %q\ngone %q\nchanged %+v\nwant %q\n%q and none", added, gone, got.Changed, c.added, c.gone)
			}
		})
	}
}

// TestAnUpgradeGivesTheCIStepsOfTheFirstToolThatRunsAsNode: the steps come with
// the first such tool, a second brings none, and they go with the last. A CI on
// GitLab is told in words. Where the plan says of the CI what init says, the steps
// are among those lines and not said again. Risk: the check ends red in CI after an
// upgrade, since nothing there starts node.
func TestAnUpgradeGivesTheCIStepsOfTheFirstToolThatRunsAsNode(t *testing.T) {
	t.Parallel()
	script := func(tool string) []string {
		return []string{`"path": "bin/` + tool + `"`, `"interpreter": "node", "manifest": "node_modules/lint/package.json", "script_at": "/cli/lint"`}
	}
	plain := shipsWired(t, "golangci-lint", "standin.conf", places)
	first := shipsWired(t, "golangci-lint", "standin.conf", places, script("golangci-lint")...)
	second := besides(t, first, places, script("other-lint")...)
	const workflow, gitlab = ".github/workflows/test.yml", ".gitlab-ci.yml"
	for name, c := range map[string]struct {
		was, now        func(map[string]string)
		ci, text        string
		come, goes, say bool
		sums            []byte
	}{
		"the first":                             {was: plain, now: first, ci: workflow, text: "on: push\njobs: {}\n", come: true},
		"a second":                              {was: first, now: second, ci: workflow, text: "on: push\njobs: {}\n"},
		"the last goes":                         {was: first, now: plain, ci: workflow, text: "on: push\njobs: {}\n", goes: true},
		"the first, GitLab":                     {was: plain, now: first, ci: gitlab, text: "stages: [test]\n", say: true},
		"a second, on GitLab":                   {was: first, now: second, ci: gitlab, text: "stages: [test]\n"},
		"the first, with the first row":         {was: plain, now: first, ci: workflow, text: "on: push\njobs: {}\n", sums: fourSums()},
		"the first, with the first row, GitLab": {was: plain, now: first, ci: gitlab, text: "stages: [test]\n", sums: fourSums()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := betweenReleases(t, c.was, c.now)
			u.files[c.ci] = c.text
			got, _ := movedBy(t, u, c.sums...)
			node := func(lines []model.WiringLine) bool {
				return slices.ContainsFunc(lines, func(l model.WiringLine) bool {
					return l.Kind == model.WiringCI && strings.Contains(l.Text, "command -v node")
				})
			}
			if node(got.New) != c.come || node(got.Gone) != c.goes || (got.CIStep != "") != c.say {
				t.Errorf("new %q, gone %q, said %q; want the steps new %v, gone %v, said %v", shortly(got.New...), shortly(got.Gone...), got.CIStep, c.come, c.goes, c.say)
			}
			if c.say && got.None() {
				t.Error("it counts as saying nothing, though it says what the CI needs")
			}
		})
	}
}

// TestAnUpgradeAwayFromLinesItCannotReadGivesEachLineOfTheTarget: a manifest the
// held release ships and gragas refuses stops no move away from it, and the lines
// of the target are given with the words that say why. Risk: a project cannot leave
// a broken release, or is told that lines it has are new.
func TestAnUpgradeAwayFromLinesItCannotReadGivesEachLineOfTheTarget(t *testing.T) {
	t.Parallel()
	refused := func(files map[string]string) { shipsPlugin(t, files, "golangci-lint", `"nothing": true`) }
	got, _ := movedBy(t, betweenReleases(t, refused, shipsWired(t, "golangci-lint", "standin.conf", runs("{tool} ./..."))))
	if len(got.New) != 3 || len(got.Changed)+len(got.Gone) != 0 || got.Unknown != "the lines release 1.0.0 asked for could not be read" {
		t.Errorf("got %+v; want the three lines of the target and why the others are not known", got)
	}
}

// TestTheProjectsOwnFilesLeaveTheDigestOfAnUpgrade: the lines are made from the
// project's files as they are, and the plan's digest is not. Risk: a person adds a
// line the dry run gave, and the yes to that dry run is refused.
func TestTheProjectsOwnFilesLeaveTheDigestOfAnUpgrade(t *testing.T) {
	t.Parallel()
	one := shipsWired(t, "golangci-lint", "standin.conf", runs("{tool} ./..."))
	before := betweenReleases(t, one, besides(t, one, runs("{tool} --all")))
	after := betweenReleases(t, one, besides(t, one, runs("{tool} --all")))
	after.files["lefthook.yml"] = "pre-commit:\n  commands:\n    other:\n      run: other-lint --all\n"
	first, plan := movedBy(t, before)
	second, again := movedBy(t, after)
	if plan.Digest == "" || plan.Digest != again.Digest {
		t.Errorf("the digest is %q, and %q with the line added", plan.Digest, again.Digest)
	}
	if a, b := first.New[2].Place, second.New[2].Place; a == b || b.File != "lefthook.yml" {
		t.Errorf("the hook line goes in %+v and %+v, want the project's own file read", a, b)
	}
}

// TestAnUpgradeHidesAListedNameOfALine: a listed name in a line that comes, that
// changes or that goes is hidden. Risk: a release's command that names a customer
// is printed below the plan and kept in its document.
func TestAnUpgradeHidesAListedNameOfALine(t *testing.T) {
	t.Parallel()
	one, named := shipsWired(t, "golangci-lint", "standin.conf", runs("{tool} ./...")), runs("{tool} zorbquux")
	listed := shipsWired(t, "golangci-lint", "standin.conf", named)
	for name, u := range map[string]upProject{
		"new": betweenReleases(t, one, besides(t, one, named)), "gone": betweenReleases(t, besides(t, one, named), one),
		"changed to": betweenReleases(t, one, listed), "changed from": betweenReleases(t, listed, one),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			said := func() string {
				got, _ := movedBy(t, u)
				lines := append(shortly(got.New...), shortly(got.Gone...)...)
				for _, l := range got.Changed {
					lines = append(lines, shortly(*l.Was, l)...)
				}
				return strings.Join(lines, "\n")
			}
			if open := said(); !strings.Contains(open, "zorbquux") {
				t.Fatalf("with no names list it says %q, want the name", open)
			}
			u.ask = func(a *coreapi.ProjectAsk) { a.NamesFile = "/names" }
			if hidden := said(); strings.Contains(hidden, "zorbquux") || !strings.Contains(hidden, "it holds a listed name") {
				t.Errorf("it says %q, want the name hidden", hidden)
			}
		})
	}
}

// TestAnUpgradeHoldsBackALineWithALogin: a line of either release that holds a
// login is not given, with a names list and with none, new or gone or on either
// side of a changed one. The two releases are compared before that, so a line whose
// login alone differs is still a changed one. Risk: the password of a release's
// plugin stands in the log of the weekly workflow, or a change of it goes unsaid.
func TestAnUpgradeHoldsBackALineWithALogin(t *testing.T) {
	t.Parallel()
	from := func(secret string) string { return runs("{tool} --from https://me:" + secret + "@host.example/x") }
	one := shipsWired(t, "golangci-lint", "standin.conf", runs("{tool} ./..."))
	first, second := shipsWired(t, "golangci-lint", "standin.conf", from("zq12pw")), shipsWired(t, "golangci-lint", "standin.conf", from("zq34pw"))
	for name, c := range map[string]struct {
		u                    upProject
		added, changed, gone int
		held                 int
	}{
		"new":          {betweenReleases(t, one, besides(t, one, from("zq12pw"))), 3, 0, 0, 2},
		"gone":         {betweenReleases(t, besides(t, one, from("zq12pw")), one), 0, 0, 3, 2},
		"changed to":   {betweenReleases(t, one, first), 0, 2, 0, 2},
		"changed from": {betweenReleases(t, first, one), 0, 2, 0, 2},
		"its login":    {betweenReleases(t, first, second), 0, 2, 0, 4},
	} {
		for _, list := range []string{"", "/names"} {
			t.Run(name+" with the list "+list, func(t *testing.T) {
				t.Parallel()
				u := c.u
				u.ask = func(a *coreapi.ProjectAsk) { a.NamesFile = list }
				got, plan := movedBy(t, u)
				if len(got.New) != c.added || len(got.Changed) != c.changed || len(got.Gone) != c.gone {
					t.Errorf("%d new, %d changed, %d gone; want %d, %d, %d", len(got.New), len(got.Changed), len(got.Gone), c.added, c.changed, c.gone)
				}
				doc, err := json.Marshal([]any{got, plan})
				if err != nil {
					t.Fatal(err)
				}
				if said := string(doc); strings.Contains(said, "zq12pw") || strings.Contains(said, "zq34pw") || strings.Count(said, "it may hold a login") != c.held {
					t.Errorf("want the login nowhere and %d lines held back: %s", c.held, said)
				}
			})
		}
	}
}

// fillsFrom gives the stand-in book of files a rule in force on other-lint that
// fills from each place of ids.
func fillsFrom(ids ...string) func(files map[string]string) {
	return func(files map[string]string) {
		var nulls, fills []string
		for i, id := range ids {
			nulls, fills = append(nulls, "null"), append(fills, `"/deny/`+strconv.Itoa(i)+`": "`+id+`"`)
		}
		alsoBinds(files, `, "options": {"deny": [`+strings.Join(nulls, ", ")+`]}, "fills": {`+strings.Join(fills, ", ")+`}`)
	}
}

// declaresFilled has each release w holds declare the places its rules fill from.
func declaresFilled(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		for _, r := range book.Rules {
			for _, b := range r.Bindings {
				fills, _ := b.Fills.(map[string]any)
				for _, id := range fills {
					book.Vocabulary.Places = append(book.Vocabulary.Places, model.Place{ID: id.(string), Shape: "paths", Line: "where they lie", Example: `["a/**"]`})
				}
			}
		}
		return book, ok
	})
}

// TestAnUpgradesPlanSaysWhichPlacesOpen: a place of the target that the pin names
// nothing for is said with the rules that wait for it, one that was open before on
// a line of its own, and with none open the plan has no such section. A listed name
// is hidden on the screen. Risk: a rule comes that holds nothing, and nobody is told.
func TestAnUpgradesPlanSaysWhichPlacesOpen(t *testing.T) {
	t.Parallel()
	const way = "to name them, after the yes: gragas init --places, with a JSON file of the places"
	none := func(map[string]string) {}
	for name, c := range map[string]struct {
		was, now func(map[string]string)
		named    string
		want     []string
		shown    string
	}{
		"none":              {was: none, now: none},
		"one comes":         {was: none, now: fillsFrom("views"), want: []string{"new: views: std.errors.2 waits for it", way}},
		"one was, one more": {was: fillsFrom("views"), now: fillsFrom("models", "views"), want: []string{"new: models: std.errors.2 waits for it", "open before too: views", way}},
		"it goes":           {was: fillsFrom("views"), now: none},
		"it is named":       {was: fillsFrom("views"), now: fillsFrom("views"), named: `"places": {"views": ["a/**"]}, `},
		"a listed name":     {was: none, now: fillsFrom("zorbquux"), want: []string{"new: zorbquux: std.errors.2 waits for it", way}, shown: "new: <name>: std.errors.2 waits for it"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := betweenReleases(t, c.was, c.now)
			u.files[pinFile] = strings.Replace(u.files[pinFile], `"source"`, c.named+`"source"`, 1)
			u.ask = func(a *coreapi.ProjectAsk) { a.NamesFile = "/names" }
			u.plant = declaresFilled
			_, plan := movedBy(t, u)
			at := slices.IndexFunc(plan.Sections, func(s model.Section) bool { return s.Title == "places the project has not named" })
			if at < 0 {
				if c.want != nil {
					t.Errorf("the plan says nothing of the places, want %q", c.want)
				}
				return
			}
			got := plan.Sections[at]
			if !slices.Equal(got.Lines, c.want) {
				t.Errorf("the plan says %q, want %q", got.Lines, c.want)
			}
			if c.shown != "" && (got.Shown == nil || got.Shown.Lines[0] != c.shown) {
				t.Errorf("the screen shows %+v, want %q first", got.Shown, c.shown)
			}
		})
	}
}
