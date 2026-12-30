package coreapi

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

func TestAConfigThatDroppedThePlacedLineIsAFinding(t *testing.T) {
	t.Parallel()
	const placed = ".gragas/presets/x/base.json"
	line := plugin.AddLine{File: "x.json", At: "/extends", Form: plugin.LineFormString, Target: "./" + placed}
	list := plugin.AddLine{File: "x.yml", At: "/dirs", Form: plugin.LineFormList, Target: ".gragas/presets/x"}
	program := plugin.AddLine{File: "x.json", Form: plugin.LineFormModule, Target: "./" + placed}
	for _, c := range []struct {
		name              string
		line              plugin.AddLine
		files             map[string]string
		findings, unknown int
	}{
		{"loaded", line, map[string]string{"x.json": `{"extends": "./` + placed + `"}`}, 0, 0},
		{"loaded in a list", line, map[string]string{"x.json": `{"extends": ["a", "./` + placed + `"]}`}, 0, 0},
		{"empty, with comments", line, map[string]string{"x.json": "// see https://a\n{\n\t/* x */ \"a\": 1, // y\n}"}, 1, 0},
		{"a package, which may be the project's own", line, map[string]string{"x.json": `{"extends": "@a/b"}`}, 0, 1},
		{"gone", line, nil, 1, 0},
		{"a file of its own", line, map[string]string{"x.json": `{"extends": "./base.json"}`}, 0, 1},
		{"another config", line, map[string]string{"x.other.json": `{}`}, 1, 0},
		{"both empty", line, map[string]string{"x.json": `{}`, "x.other.json": `{}`}, 1, 0},
		{"the other unreadable", line, map[string]string{"x.json": `{}`, "x.other.json": `{`}, 0, 1},
		{"the other a program", line, map[string]string{"x.json": `{}`, "x.other.mjs": `export default []`}, 0, 1},
		{"another config loads it", line, map[string]string{"x.other.json": `{"config": {"extends": "./` + placed + `"}}`}, 0, 0},
		{"a solution file", line, map[string]string{"x.json": `{"files": [], "references": [{"path": "a"}]}`}, 0, 1},
		{"unreadable", line, map[string]string{"x.json": `{`}, 0, 1},
		{"gone, a config of the tool elsewhere", line, map[string]string{"a/x.build.json": `{}`}, 0, 1},
		{"gone, only what is placed is named alike", line, map[string]string{".gragas/presets/x/x.json": `{}`}, 1, 0},
		{"the other's config is our path, not a mapping", line, map[string]string{"x.json": `{}`, "x.other.json": `{"config": "./` + placed + `"}`}, 0, 1},
		{"only references, an empty include", line, map[string]string{"x.json": `{"include": [], "references": [{"path": "a"}]}`}, 0, 1},
		{"a comment ended by a lone return", line, map[string]string{"x.json": "{ // a\r\"extends\": \"./" + placed + "\"}"}, 0, 0},
		{"a comment ended by a line separator", line, map[string]string{"x.json": "{ // a\u2028\"extends\": \"./" + placed + "\"}"}, 0, 0},
		{"both, ours in the named one", line, map[string]string{"x.json": `{"extends": "./` + placed + `"}`, "x.other.json": `{}`}, 0, 1},
		{"a program, the other config alone", program, map[string]string{"x.other.json": `export default []`}, 0, 1},
		{"a program, both", program, map[string]string{"x.json": `import a from "./` + placed + `"`, "x.other.json": `x`}, 0, 1},
		{"a program, the named config alone", program, map[string]string{"x.json": `x`}, 0, 0},
		{"a program, the other alone imports ours", program, map[string]string{"x.other.json": `import a from "./` + placed + `"`}, 0, 0},
		{"gone, a hook file that cannot be read", line, map[string]string{"hook.yml/x": ``}, 0, 1},
		{"gone, the tracked files not listed", line, nil, 0, 1},
		{"a line that points where nothing is placed", plugin.AddLine{File: "x.json", At: "/extends", Form: plugin.LineFormString, Target: "./.gragas/presets/y/base.json"}, map[string]string{"x.json": `{}`}, 1, 0},
		{"our folder dropped from a list", list, map[string]string{"x.yml": "dirs: [rules]\n"}, 1, 0},
	} {
		repo := fstest.MapFS{placed: {Data: []byte("{}")}}
		for name, text := range c.files {
			repo[name] = &fstest.MapFile{Data: []byte(text)}
		}
		check := placedCheck{
			lines:   map[string][]plugin.AddLine{"x": {c.line}},
			sources: []audit.Source{{Tool: "x", Files: []string{"x.json", "x.other.json", "x.other.mjs"}}},
			rulesOf: func(string) (int, []model.RuleID) { return 1, []model.RuleID{"a"} },
			tracked: trackedIn(repo),
			built:   map[string][]project.PlaceFile{"x": {{Tool: "x", Name: "base.json"}}},
		}
		if c.name == "gone, the tracked files not listed" {
			check.tracked = nil
		}
		if check.judgeLines(repo, []string{"hook.yml"}, "x") == (c.line.Form == plugin.LineFormModule) {
			t.Fatalf("%s: judged the wrong way", c.name)
		}
		if len(check.out.Findings) != c.findings || len(check.out.NotChecked) != c.unknown {
			t.Errorf("%s: findings %v, rows %v", c.name, check.out.Findings, check.out.NotChecked)
		}
		for _, row := range check.out.NotChecked {
			if row.Tool != "x" || !strings.HasSuffix(row.Msg, "; not judged: a") || !slices.Equal(check.out.Unread, []model.RuleID{"a"}) {
				t.Errorf("%s: row %v, unread %v", c.name, row, check.out.Unread)
			}
		}
	}
}

// Planted failure: a value or a tracked path a row quotes is escaped before the
// row is, so the screen shows it escaped twice.
func TestARowOfAPlacedLineEscapesWhatItQuotesOnce(t *testing.T) {
	t.Parallel()
	const placed = ".gragas/presets/x/base.json"
	line := plugin.AddLine{File: "x.json", At: "/extends", Form: plugin.LineFormString, Target: "./" + placed}
	for _, c := range []struct {
		name  string
		files map[string]string
		shown string
	}{
		{"a value of the config", map[string]string{"x.json": `{"extends": "@a/b\u001b"}`}, ` names @a/b\x1b, which may load `},
		{"another tracked config", map[string]string{"a/x.\x1b.json": `{}`}, `; a/x.\x1b.json may be a config of x`},
	} {
		repo := fstest.MapFS{placed: {Data: []byte("{}")}}
		for name, text := range c.files {
			repo[name] = &fstest.MapFile{Data: []byte(text)}
		}
		check := placedCheck{
			lines:   map[string][]plugin.AddLine{"x": {line}},
			sources: []audit.Source{{Tool: "x", Files: []string{"x.json"}}},
			rulesOf: func(string) (int, []model.RuleID) { return 1, []model.RuleID{"a"} },
			tracked: trackedIn(repo),
			built:   map[string][]project.PlaceFile{"x": {{Tool: "x", Name: "base.json"}}},
		}
		check.judgeLines(repo, nil, "x")
		showRows(check.out.NotChecked, maskedShown(nil))
		if len(check.out.NotChecked) != 1 || !strings.Contains(check.out.NotChecked[0].Msg, c.shown) {
			t.Errorf("%s: rows %v, want one holding %q", c.name, check.out.NotChecked, c.shown)
		}
	}
}

// Every part of a row or a finding of a line that a config or a plugin chose is
// escaped once.
// Risk: a backslash doubled, so what is printed is not what was sent.
func TestAPlacedLinesOwnPartsAreEscapedOnce(t *testing.T) {
	t.Parallel()
	const base, odd = "./.gragas/presets/x/base.json", "./.gragas/presets/x/b\x1b.json"
	for _, c := range []struct {
		name, at, target string
		form             plugin.LineForm
		files            map[string]string
	}{
		{"no mapping above the place", "/a\x1b/b", base, plugin.LineFormString, map[string]string{"x.json": `{"a\u001b": "s"}`}},
		{"no path at the place", "/a\x1b", base, plugin.LineFormString, map[string]string{"x.json": `{"a\u001b": 5}`}},
		{"a pattern at the place", "/a\x1b", base, plugin.LineFormString, map[string]string{"x.json": `{"a\u001b": "./.gragas/**"}`}},
		{"a name at the place", "/a\x1b", base, plugin.LineFormString, map[string]string{"x.json": `{"a\u001b": "@a/b"}`}},
		{"a second config", "/a\x1b", odd, plugin.LineFormString, map[string]string{"x.json": `{}`, "x.yml": `a: 1`}},
		{"a second program", "", odd, plugin.LineFormModule, map[string]string{"x.json": `{}`, "x.yml": `a: 1`}},
		{"a finding", "/a\x1b", odd, plugin.LineFormString, map[string]string{"x.json": `{}`}},
	} {
		line := plugin.AddLine{File: "x.json", At: c.at, Form: c.form, Target: c.target}
		placed := strings.TrimPrefix(c.target, "./")
		repo := fstest.MapFS{placed: {Data: []byte("{}")}}
		for name, text := range c.files {
			repo[name] = &fstest.MapFile{Data: []byte(text)}
		}
		check := placedCheck{
			lines:   map[string][]plugin.AddLine{"x": {line}},
			sources: []audit.Source{{Tool: "x", Files: []string{"x.json", "x.yml"}}},
			rulesOf: func(string) (int, []model.RuleID) { return 1, []model.RuleID{"a"} },
			tracked: trackedIn(repo),
			built:   map[string][]project.PlaceFile{"x": {{Tool: "x", Name: path.Base(placed)}}},
		}
		check.judgeLines(repo, nil, "x")
		showRows(check.out.NotChecked, maskedShown(nil))
		var said []string
		for _, r := range check.out.NotChecked {
			said = append(said, r.Msg)
		}
		for _, f := range check.out.Findings {
			said = append(said, f.Msg)
		}
		if got := strings.Join(said, "\n"); !strings.Contains(got, `\x1b`) || strings.Contains(got, `\`+`\x1b`) || strings.Contains(got, "\x1b") {
			t.Errorf("%s: said %q, want each escape written once", c.name, got)
		}
	}
}

func trackedIn(repo fstest.MapFS) func() audit.TrackedFiles {
	return func() audit.TrackedFiles {
		return audit.TrackedFiles{Known: true, Paths: slices.Sorted(maps.Keys(repo))}
	}
}

func TestALineIsJudgedByItsPackageBelowAProjectsFolder(t *testing.T) {
	t.Parallel()
	const placed = "svc/.gragas/presets/x/base.json"
	const loads = `{"extends": "../.gragas/presets/x/base.json"}`
	line := func(folder string) plugin.AddLine {
		return plugin.AddLine{Folder: folder, File: folder + "/x.json", At: "/extends", Form: plugin.LineFormString, Target: "../.gragas/presets/x/base.json"}
	}
	for _, c := range []struct {
		name              string
		api               []string
		files             map[string]string
		findings, unknown int
	}{
		{"loaded, and no entry in the other package", nil, map[string]string{"svc/web/x.json": loads}, 0, 0},
		{"the line taken out", nil, map[string]string{"svc/web/x.json": `{}`}, 1, 0},
		{"no config at all", nil, nil, 1, 0},
		{"no must rule in the other package", []string{"b"}, map[string]string{"svc/web/x.json": `{}`, "svc/api/x.json": `{}`}, 1, 1},
	} {
		repo := fstest.MapFS{placed: {Data: []byte("{}")}}
		for name, text := range c.files {
			repo[name] = &fstest.MapFile{Data: []byte(text)}
		}
		check := placedCheck{
			l:       project.Loaded{Folder: "svc"},
			built:   map[string][]project.PlaceFile{"x": {{Tool: "x", Name: "base.json"}}},
			lines:   map[string][]plugin.AddLine{"x": {line("svc/web"), line("svc/api")}},
			ruled:   map[string]map[string][]string{"x": {"svc/web": {"a"}, "svc/api": c.api}},
			rulesOf: func(string) (int, []model.RuleID) { return 1, []model.RuleID{"a"} },
			tracked: trackedIn(repo),
		}
		check.judgeLines(repo, nil, "x")
		if len(check.out.Findings) != c.findings || len(check.out.NotChecked) != c.unknown {
			t.Errorf("%s: findings %v, rows %v", c.name, check.out.Findings, check.out.NotChecked)
		}
	}
}

func TestInitNamesTheOtherConfigOfAProgram(t *testing.T) {
	t.Parallel()
	var to toPlace
	noteOtherConfig(fstest.MapFS{"eslint.config.js": {}}, ".", plugin.Tool{Tool: "eslint"},
		[]audit.Source{{Tool: "eslint", Files: []string{"eslint.config.js", "eslint.config.mjs"}}},
		[]plugin.AddLine{{File: "eslint.config.mjs", Form: plugin.LineFormModule}}, &to)
	if want := otherConfig("eslint.config.js", "eslint"); len(to.notes) != 1 || to.notes[0] != want {
		t.Fatalf("notes %q", to.notes)
	}
}

// A dropped second row leaves its way out on the row that stays, once.
// Risk: the only command that mends it is lost with the row.
func TestADroppedRowLeavesItsWayOut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ stays, way, want string }{
		{"not opened: why", "gragas upgrade", "not opened: why; type gragas upgrade"},
		{"why; run: gragas upgrade", "gragas upgrade", "why; run: gragas upgrade"},
		{"not opened: why", "", "not opened: why"},
	} {
		check := placedCheck{rulesOf: func(string) (int, []model.RuleID) { return 1, []model.RuleID{"a"} }}
		check.out.NotChecked = []model.NotChecked{{Tool: "x", Bindings: 1, Msg: c.stays}}
		if !check.saidOf("x", "why", c.way) || check.out.NotChecked[0].Msg != c.want {
			t.Errorf("%q with the way out %q: the row is %q, want %q", c.stays, c.way, check.out.NotChecked[0].Msg, c.want)
		}
	}
}
