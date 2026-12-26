package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	// tabledTool is a tool the stand-in book's rules bind, so an upgrade plans its line.
	tabledTool = "golangci-lint"
	tabledLine = "runner node_modules/{build}/checks/start.x --table {table}"
	// tabledWiring is what a shipped plugin holds beside its own keys so that
	// its run line takes the release's words.
	tabledWiring = places + `, "resolve_from": "node_modules", "locate": {"manifest": "package.json", "name": "/name", "version": "/version"}, "wiring": {"run_line": "` + tabledLine + `"}`
)

// filledLine is the line of tabledWiring in a release published as
// @example/rulebook whose checkers.jsonl is table.
func filledLine(table string) string {
	return "runner node_modules/@example/rulebook/checks/start.x --table " + digest.Prefixed([]byte(table))
}

// TestARunLineWithTheTableGetsNoHook: the line of a CI job goes into no hook,
// filled or not. Planted failure: the line offered to the pre-commit hook.
func TestARunLineWithTheTableGetsNoHook(t *testing.T) {
	t.Parallel()
	line, from := tabledLine, "node_modules"
	m := plugin.Tool{
		Tool: "alpha", ResolveFrom: &from, Wiring: &plugin.Wiring{RunLine: &line},
		Locate: &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}},
	}
	for name, c := range map[string]struct {
		table string
		runs  int
		why   string
	}{
		"filled":   {"sha256:22", 1, "a CI job"},
		"no table": {"", 0, "no run line: "},
	} {
		w := porttest.NewWorld(t)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: w.Seed("proj", nil), Tools: []string{"alpha"}, Released: map[string]plugin.Tool{"alpha": m}, Line: markedLine,
			Hooks: map[string]string{"alpha": model.TierPreCommit}, Table: c.table,
			Package: func(plugin.LocateNpm) (string, error) { return "rules", nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		var runs, hooked int
		for _, l := range got.Lines {
			if l.Tool == "alpha" && l.Kind == model.WiringRun {
				runs++
			}
			if l.Tool == "alpha" && l.Kind == model.WiringHook {
				hooked++
			}
		}
		if runs != c.runs || hooked != 0 || len(got.NoHook) != 1 || !strings.Contains(got.NoHook[0].Why, c.why) {
			t.Errorf("%s: %d run lines, %d hook lines, no hook %+v", name, runs, hooked, got.NoHook)
		}
	}
}

// TestInitFillsTheRunLineFromTheRelease: init's line holds the package and the
// table of the release it reads. Planted failure: the release's words not asked.
func TestInitFillsTheRunLineFromTheRelease(t *testing.T) {
	t.Parallel()
	const table = ""
	tree, _ := parentRelease(followed(t))
	shipsPlugin(t, tree, "standin", tabledWiring)
	tree["presets/standin/standin.conf"], tree["checkers.jsonl"] = placedText, table
	tree["package.json"] = `{"name":"@example/rulebook","version":"1.0.0"}` + "\n"
	w, root, f := projectInitWorldOf(t, tree, "")
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	ask := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{Root: root, Tools: []string{"standin"}, Line: markedLine})
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Lines, func(l model.WiringLine) bool { return l.Kind == model.WiringRun && l.Text == filledLine(table) }) {
		t.Errorf("lines %+v, no hook %+v; want the run line %q", got.Lines, got.NoHook, filledLine(table))
	}
}

// pinnedToStd is u with its pin on part:std, the part of the stand-in book's
// rules: a tool is in use only where a rule of the pin's parts holds it.
func pinnedToStd(t *testing.T, u upProject) upProject {
	t.Helper()
	sum := porttest.TreeSum(u.release(t, "1.0.0"))
	u.files = map[string]string{pinFile: strings.Replace(upPin("1.0.0", sum), "part:base", "part:std", 1)}
	return u
}

// TestUpgradePlansTheFilledRunLine: the plan of an upgrade says the line of the
// release it moves to, each release with a table of its own. Planted failure:
// the line of the old release, or none.
func TestUpgradePlansTheFilledRunLine(t *testing.T) {
	t.Parallel()
	var table string
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", ships: func(files map[string]string) {
		shipsPlugin(t, files, tabledTool, strings.ReplaceAll(tabledWiring, "standin", tabledTool))
		files["presets/"+tabledTool+"/"+tabledTool+".conf"], files["checkers.jsonl"] = placedText, ""
		if strings.Contains(files["package.json"], `"1.1.0"`) {
			withChecks(t, files, bookCheck{name: "no-dots", publisher: "birch", text: "b"})
			table = files["checkers.jsonl"]
		}
	}}
	_, plan, refused, err := upgraded(t, pinnedToStd(t, u))
	if refused != nil || err != nil {
		t.Fatalf("%+v, %v", refused, err)
	}
	if table == "" {
		t.Fatal("release 1.1.0 holds no table of its own")
	}
	want := tabledTool + ": " + filledLine(table)
	if !slices.ContainsFunc(plan.Sections, func(s model.Section) bool { return slices.Equal(s.Lines, []string{want}) }) {
		t.Errorf("sections %+v; want one holding %q", plan.Sections, want)
	}
}

// TestTheApprovalShowsTheWordsItCannotFill: an approval has no release, so it
// shows the line as the plugin writes it. Planted failure: a filler word, or an
// empty line.
func TestTheApprovalShowsTheWordsItCannotFill(t *testing.T) {
	t.Parallel()
	line := tabledLine
	if shown := coreapi.ApprovalLines(plugin.Tool{Tool: "alpha", Wiring: &plugin.Wiring{RunLine: &line}})[0]; shown != tabledLine {
		t.Errorf("the approval shows %q, want %q", shown, tabledLine)
	}
}

// TestUpgradeRefusesTwoVersionsOfOnePlugin: a release with two versions of one
// tool's plugin is refused and the plan is not made, so no line of the two is
// chosen. Planted failure: the second folder taken as a plugin of its own.
func TestUpgradeRefusesTwoVersionsOfOnePlugin(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", ships: func(files map[string]string) {
		shipsPlugin(t, files, tabledTool, strings.ReplaceAll(tabledWiring, "standin", tabledTool))
		at, presets := "plugins/"+tabledTool+"/", "presets/"+tabledTool+"/"
		files[presets+tabledTool+".conf"], files["checkers.jsonl"] = placedText, ""
		if !strings.Contains(files["package.json"], `"1.1.0"`) {
			return // the release the project is at ships one, or its lock would not read
		}
		// the second places a file of another name: two that place one path are refused
		files[at+"2.0.0/plugin.json"] = strings.ReplaceAll(strings.Replace(files[at+"1.0.0/plugin.json"], `"version": "1.0.0"`, `"version": "2.0.0"`, 1), tabledTool+".conf", "other.conf")
		files[at+"2.0.0/plugin.wasm"], files[presets+"other.conf"] = files[at+"1.0.0/plugin.wasm"], placedText
	}}
	_, _, refused, err := upgraded(t, pinnedToStd(t, u))
	const want = "another folder of the release ships a plugin of the name"
	if err != nil || refused == nil || refused.Word() != model.Refused || !strings.Contains(refused.Observed(), want) {
		t.Errorf("the upgrade ends with %+v, %v; want a refusal that says %q", refused, err, want)
	}
}

// TestCheckHoldsTheLineOfAToolNoRuleBinds: the whole check judges the place of
// an approved plugin's line though no rule of the book binds its tool.
// Risk: the plugin is dropped before CI is read, so a line left behind runs the
// release's code unheld.
func TestCheckHoldsTheLineOfAToolNoRuleBinds(t *testing.T) {
	t.Parallel()
	const flow, table = ".github/workflows/ci.yml", ""
	top := "on: [push]\npermissions:\n  contents: read\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n"
	step := "      - run: " + filledLine(table) + "\n"
	for name, c := range map[string]struct {
		steps string
		want  int
	}{
		"an unsafe place": {step, 1},
		"a safe place":    {"      - run: gragas check\n" + step, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := linterPinned(t, "ts", map[string]string{"a.ts": "x\n", flow: top + c.steps}, false, releaseShape{beside: map[string]string{
				"checkers.jsonl": table, "package.json": `{"name":"@example/rulebook","version":"0.9.0"}` + "\n",
			}})
			a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			line, from := tabledLine, "node_modules"
			p := servedBy(w.World, l.Root, "left-lint", "1.0.0", "left")
			p.Facts.ResolveFrom, p.Facts.Wiring = &from, &plugin.Wiring{RunLine: &line}
			p.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
			out, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			got := slices.DeleteFunc(ofKind(out, model.GateWiringMissing), func(f model.GateFinding) bool {
				return !strings.Contains(f.Msg+f.Fix, "checks/start.x")
			})
			if len(got) != c.want || c.want == 1 && (!got[0].Fails() || got[0].Rule != "" || got[0].File != flow) {
				t.Errorf("findings %+v, want %d; all of them %+v, rows %+v", got, c.want, out.Findings, out.NotChecked)
			}
		})
	}
}
