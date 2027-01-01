package coreapi_test

import (
	"encoding/json"
	"errors"
	"fmt"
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

// folderProject is a project whose packages may keep a config of standin each,
// and a plugin of it that is handed what standin prints.
type folderProject struct {
	// lock has the rulebook lock go.errors.9.
	lock     bool
	files    map[string]string // the configs, by path; each package is named by packages
	packages []string          // the folders with a manifest, below the pin's
	unbound  bool              // the release binds no rule to standin
	same     bool              // the plugin needs no built-results
	links    map[string]string
	folder   string
	built    string // the lines the build adds to the release's file
	key      string // the key the release's rule binds, "" for a
	should   bool   // the release's rule is a should rule, not a must one
	// answer is the plugin's, nil for judgesFirst.
	answer func(plugin.CompareRequest) (plugin.CompareResponse, error)
	// refused is the text of a config that standin does not print.
	refused string
	silent  bool   // the plan prints nothing of the placed file
	names   string // the listed names
	halt    error  // what ends the check, nil for nothing
	// lacking, when set, is the sandbox that links the packages standin's configs
	// load, and some folder has none.
	lacking port.Sandbox
	unread  bool // standin's manifest names no config, so the audit reads none
	// second, when set, is the one package that is of a second part and not of the
	// first, and whose must rule ts.style.1 standin holds by the same entry.
	second string
	// codes is the manifest's code_configs, as JSON, "" for none.
	codes string
	// project says standin's config files are a project's, one a project, and
	// gives it the run line "standin check".
	project bool
	// perTree says standin's configs are not each a project's, which the
	// stand-in else says they are.
	perTree bool
	// ownFile says standin's config takes no file in: the project's lines are
	// built into the placed one from project.json.
	ownFile bool
}

// folderAsk is one comparison that was asked.
type folderAsk struct{ req plugin.CompareRequest }

// said is a as a test names it: the files, then the folders they were held for.
func (a folderAsk) said() string {
	var own, of []string
	for _, f := range a.req.Own {
		own = append(own, f.Path)
	}
	for _, p := range a.req.Packages {
		of = append(of, "<"+p.Folder+">")
	}
	return strings.Join(own, " ") + " for " + strings.Join(of, " ")
}

// judgesFirst answers as a plugin does that takes the first file handed over as
// the config of every package: with "a off" the rule is missing, else covered.
func judgesFirst(in plugin.CompareRequest) (plugin.CompareResponse, error) {
	first := in.Own[0]
	folders := make([]string, len(in.Packages))
	for i, p := range in.Packages {
		folders[i] = p.Folder
	}
	if strings.Contains(*first.Data.Text, "a off") {
		return plugin.CompareResponse{Missing: []plugin.Missing{{Rule: "go.errors.9", Folders: folders}}}, nil
	}
	return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: first.Path, Line: 1, EndLine: 1, Rule: "go.errors.9", Folders: folders, Verdict: plugin.VerdictCovered}}}, nil
}

// declare sets what s says of standin, as p asks.
func (p folderProject) declare(s *porttest.StandinPlugin) {
	s.Facts.Build.Own = nil
	if p.unread {
		s.Facts.Setting, s.Facts.Config = nil, nil
	}
	if p.perTree {
		s.Facts.Config.Project = nil
	}
	if p.project {
		s.Facts.Extends = true
		s.Facts.Wiring = &plugin.Wiring{RunLine: new("node_modules/.bin/standin --noEmit")}
	}
	if p.ownFile {
		own := "project.json"
		s.Facts.Extends, s.Facts.Build.Own = false, &own
	}
	if p.lacking != nil {
		s.Facts.ConfigLoadsCode, s.Facts.ResolveFrom = new(true), new("node_modules")
	}
}

// check runs gragas check in the project, and gives every comparison asked and
// how often the placed file was read by a plan.
func (p folderProject) check(t *testing.T) (got model.ProjectCheck, asked []folderAsk, placedRuns int) {
	t.Helper()
	files := map[string]string{"a.cfg": "x"}
	maps.Copy(files, p.files)
	for _, dir := range p.packages {
		files[dir+"/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [go]\n")
	}
	if p.second != "" {
		files[p.second+"/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [ts]\n")
	}
	tracked := map[string]string{}
	for at, text := range files {
		if p.folder != "" {
			at = p.folder + "/" + at
		}
		tracked[at] = text
	}
	refused := p.refused
	if refused == "" {
		refused = "never written"
	}
	with := readsProjectFile("*.cfg", "never written", tracked)
	codes := ""
	if p.codes != "" {
		codes = `"code_configs": ` + p.codes + `, `
	}
	config := ""
	if p.project {
		config, codes = `, "project": true`, codes+`"wiring": {"run_line": "node_modules/.bin/standin --noEmit"}, `
	}
	extends := `"extends": false`
	if p.project && !p.ownFile {
		extends = `"extends": true`
	}
	var world *porttest.World
	project := placedProject{files: files, links: p.links, names: p.names, folder: p.folder, have: presetKeys + p.built,
		manifest: []string{`"warning": false, `, `"warning": false, ` + codes + `"config": {"files": ["standin.yml", "package.json", ".config/standin.yml", "cfg/standin.yml"]` + config + `}, `,
			`, "own": "project.json"`, "", `"extends": false`, extends, `"provides": ["entries", "build"]`, `"provides": ["entries", "build", "compare"]`},
		wrap: func(ports *port.Ports, a *coreapi.ProjectAsk) {
			readsScratch(ports, a)
			a.Files.Manifest = ".gragas/manifest.json"
			if p.project {
				a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
				a.OpenHistory = func() (port.History, error) { return world.Ports().History, nil }
			}
			if p.lacking != nil {
				a.Plugins.Sandbox = p.lacking
			}
		},
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			world = w
			s := with(w, root)
			if p.project {
				w.SeedRepo(root, porttest.Repo{Index: tracked, Bases: noBases()})
			}
			p.declare(s)
			s.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
				return builtConf(releaseAndOwn(in) + p.built), nil
			}
			s.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "standin-config", Version: "version"}}
			if !p.same {
				s.Facts.Needs = append(s.Facts.Needs, plugin.FeatureBuiltResults)
			}
			plan := s.OnPlan
			s.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
				for _, f := range in.Config {
					if len(in.Have) == 0 && f.Path == "standin.conf" {
						placedRuns++
						if p.silent {
							return plugin.PlanResponse{Final: true}, nil
						}
					}
					if f.Data != nil && f.Data.Text != nil && strings.Contains(*f.Data.Text, refused) {
						return plugin.PlanResponse{}, errors.New("standin prints nothing of " + f.Path)
					}
				}
				return plan(in)
			}
			entries := s.OnEntries
			s.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				if strings.HasPrefix(*in.Config[0].Data.Text, "{") { // a package manifest
					return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "a", On: true}}}, nil
				}
				return entries(in)
			}
			answer := p.answer
			if answer == nil {
				answer = judgesFirst
			}
			s.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
				asked = append(asked, folderAsk{in})
				return answer(in)
			}
			return s
		}}
	if p.second != "" {
		project.tags = `, "part:ts"`
	}
	if !p.unbound {
		project.bundle = func(book string) string {
			book = boundStandin(t)(book)
			if p.key != "" {
				book = strings.Replace(book, `"key": "a"`, `"key": "`+p.key+`"`, 1)
			}
			if p.should {
				book = strings.Replace(book, `"strength": "must"`, `"strength": "should"`, 1)
			}
			if p.lock {
				book = strings.Replace(book, `"identity": {`, `"identity": {"lock": ["go.errors.9"], `, 1)
			}
			if p.second != "" {
				book = ofSecondPart(t, book)
			}
			return book
		}
	}
	got, _, err := project.check(t)
	if !errors.Is(err, p.halt) {
		t.Fatalf("the check ends %v, want %v", err, p.halt)
	}
	return got, asked, placedRuns
}

// ofSecondPart is book, which boundStandin made, with the part ts and a must
// rule of it, ts.style.1, that standin holds by the entry of go.errors.9.
func ofSecondPart(t *testing.T, book string) string {
	t.Helper()
	var release map[string]any
	if err := json.Unmarshal([]byte(book), &release); err != nil {
		t.Fatal(err)
	}
	doc := release["book"].(map[string]any)
	layer := doc["structure"].(map[string]any)["layers"].([]any)[0].(map[string]any)
	layer["parts"] = append(layer["parts"].([]any), map[string]any{"concerns": []any{}, "layer": "language", "name": "TypeScript", "order": 2, "slug": "ts"})
	rules := doc["rules"].([]any)
	second := maps.Clone(rules[0].(map[string]any))
	second["id"], second["scope"] = "ts.style.1", map[string]any{"parts": []any{"ts"}}
	doc["rules"] = append([]any{second}, rules...)
	out, err := json.Marshal(release)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// rowsWith are the rows of got that hold text.
func rowsWith(got model.ProjectCheck, text string) []model.NotChecked {
	var out []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, text) {
			out = append(out, n)
		}
	}
	return out
}

// blamed are the files got's findings of a missing rule name.
func blamed(got model.ProjectCheck) []string {
	out := []string{}
	for _, f := range got.Findings {
		if f.Kind == model.GateToolConfig && strings.Contains(f.Msg, " leaves standin without ") {
			out = append(out, f.File)
		}
	}
	return out
}

// TestEachFolderWithAConfigIsComparedAlone: a tool takes the nearest config, so
// each folder that holds one is compared by its own files for the packages it
// governs, a finding blames that folder's file, and a package that no config
// governs is a row and never covered.
// Planted: one comparison of all the files (every row but the one of a config
// at the root alone red).
func TestEachFolderWithAConfigIsComparedAlone(t *testing.T) {
	t.Parallel()
	const on, off = "a on\n", "a off\n"
	for name, c := range map[string]struct {
		files   map[string]string
		folder  string
		asked   []string
		blamed  []string // the files of the findings
		covered []string // the files of the covered lines
		none    []string // the folders with no config
	}{
		"the root alone": {files: map[string]string{"standin.yml": on},
			asked: []string{"standin.yml for <> <packages/a> <packages/a/sub> <packages/b>"}, covered: []string{"standin.yml"}},
		"the root and a package that turns it off": {files: map[string]string{"standin.yml": on, "packages/a/standin.yml": off},
			asked:  []string{"standin.yml for <> <packages/b>", "packages/a/standin.yml for <packages/a> <packages/a/sub>"},
			blamed: []string{"packages/a/standin.yml"}, covered: []string{"standin.yml"}},
		"two siblings, the first off": {files: map[string]string{"packages/a/standin.yml": off, "packages/b/standin.yml": on},
			asked:  []string{"packages/a/standin.yml for <packages/a> <packages/a/sub>", "packages/b/standin.yml for <packages/b>"},
			blamed: []string{"packages/a/standin.yml"}, covered: []string{"packages/b/standin.yml"}, none: []string{"the root"}},
		"two siblings, the second off": {files: map[string]string{"packages/a/standin.yml": on, "packages/b/standin.yml": off},
			asked:  []string{"packages/a/standin.yml for <packages/a> <packages/a/sub>", "packages/b/standin.yml for <packages/b>"},
			blamed: []string{"packages/b/standin.yml"}, covered: []string{"packages/a/standin.yml"}, none: []string{"the root"}},
		"one package alone": {files: map[string]string{"packages/b/standin.yml": on},
			asked: []string{"packages/b/standin.yml for <packages/b>"}, covered: []string{"packages/b/standin.yml"}, none: []string{"the root", "packages/a", "packages/a/sub"}},
		"a name below the folder": {files: map[string]string{"packages/a/.config/standin.yml": on},
			asked: []string{"packages/a/.config/standin.yml for <packages/a> <packages/a/sub>"}, covered: []string{"packages/a/.config/standin.yml"}, none: []string{"the root", "packages/b"}},
		"two files of one folder": {files: map[string]string{"standin.yml": on, ".config/standin.yml": off},
			asked: []string{"standin.yml .config/standin.yml for <> <packages/a> <packages/a/sub> <packages/b>"}, covered: []string{"standin.yml"}},
		"a project in a folder": {folder: "app", files: map[string]string{"standin.yml": on, "packages/a/standin.yml": off},
			asked:  []string{"app/standin.yml for <app> <app/packages/b>", "app/packages/a/standin.yml for <app/packages/a> <app/packages/a/sub>"},
			blamed: []string{"app/packages/a/standin.yml"}, covered: []string{"app/standin.yml"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, asked, _ := folderProject{files: c.files, folder: c.folder, packages: []string{"packages/a", "packages/a/sub", "packages/b"}}.check(t)
			said := []string{}
			for _, a := range asked {
				said = append(said, a.said())
				if len(a.req.Results) == 0 || len(a.req.BuiltResults) == 0 {
					t.Errorf("%s was handed %d results and %d built results", a.said(), len(a.req.Results), len(a.req.BuiltResults))
				}
			}
			if !slices.Equal(said, c.asked) {
				t.Errorf("asked %q, want %q; rows %+v", said, c.asked, got.NotChecked)
			}
			if at := blamed(got); !slices.Equal(at, c.blamed) {
				t.Errorf("the findings blame %q, want %q: %+v", at, c.blamed, got.Findings)
			}
			covered := []string{}
			for _, o := range got.Own {
				covered = append(covered, o.File)
			}
			if !slices.Equal(covered, c.covered) {
				t.Errorf("covered in %q, want %q", covered, c.covered)
			}
			none := []string{}
			for _, n := range rowsWith(got, "no config of standin was found for ") {
				if n.Tool != "" {
					t.Errorf("the row names the tool: %+v", n)
				}
				none = append(none, strings.TrimPrefix(n.Msg, "no config of standin was found for "))
			}
			if !slices.Equal(none, c.none) {
				t.Errorf("no config was found for %q, want %q", none, c.none)
			}
		})
	}
}

// TestALooserConfigInAnotherLetterCaseIsFound: a spelling the manifest's
// code_configs gives is compared as the listed one is, under its own name, and
// one it does not give is not read where the disk keeps case. Planted failure:
// the listed spelling alone looked for. Risk: a looser config passes beside a
// good one.
func TestALooserConfigInAnotherLetterCaseIsFound(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		codes  string
		at     string
		blamed []string
	}{
		"a spelling the tool reads":   {`["Standin.yml"]`, "packages/a/Standin.yml", []string{"packages/a/Standin.yml"}},
		"a spelling it does not read": {`["Standin.yml"]`, "packages/a/STANDIN.yml", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, _ := folderProject{codes: c.codes, files: map[string]string{"standin.yml": "a on\n", c.at: "a off\n"}, packages: []string{"packages/a"}}.check(t)
			if at := blamed(got); !slices.Equal(at, c.blamed) {
				t.Errorf("the findings blame %q, want %q; rows %+v", at, c.blamed, got.NotChecked)
			}
		})
	}
}

// TestThePlacedFilesArePrintedOnceForEveryFolder: one folder more costs one
// print of its own files and none of the placed ones.
// Planted: the placed files printed in each folder's turn.
func TestThePlacedFilesArePrintedOnceForEveryFolder(t *testing.T) {
	t.Parallel()
	one := map[string]string{"standin.yml": "a on\n"}
	two := map[string]string{"standin.yml": "a on\n", "packages/a/standin.yml": "a on\n"}
	_, first, once := folderProject{files: one, packages: []string{"packages/a"}}.check(t)
	_, both, twice := folderProject{files: two, packages: []string{"packages/a"}}.check(t)
	if len(first) != 1 || len(both) != 2 || once == 0 || once != twice {
		t.Errorf("%d comparisons read the placed file %d times, %d read it %d times", len(first), once, len(both), twice)
	}
}

// TestAPluginThatIsHandedNoPrintsIsAskedOnce is the control: every other plugin
// gets all the configs in one request, as before.
func TestAPluginThatIsHandedNoPrintsIsAskedOnce(t *testing.T) {
	t.Parallel()
	got, asked, _ := folderProject{same: true, perTree: true, files: map[string]string{"packages/a/standin.yml": "a on\n", "packages/b/standin.yml": "a off\n", "package.json": "{}"},
		packages: []string{"packages/a", "packages/b"}}.check(t)
	const want = "package.json packages/a/standin.yml packages/b/standin.yml for <> <packages/a> <packages/b>"
	if len(asked) != 1 || asked[0].said() != want || len(rowsWith(got, "no config of standin")) != 0 {
		t.Errorf("asked %+v, want %q once; rows %+v", asked, want, got.NotChecked)
	}
}

// TestAPackageManifestIsAConfigOnlyWithTheToolsKey: the package manager's
// manifest governs a folder where it holds the tool's name at its top. Without
// it it is not handed over, and is never the file a finding blames. One that
// can't be read as JSON may hold the key, so its folder isn't compared.
// Planted: every manifest a config; the key looked for anywhere in the text.
func TestAPackageManifestIsAConfigOnlyWithTheToolsKey(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		manifest string
		with     string // the package's other config
		asked    []string
		none     int
		failed   bool
	}{
		"with the key":        {manifest: `{"name": "x", "standin": {"a": true}}`, asked: []string{"package.json for <>", "packages/a/package.json for <packages/a>"}},
		"without it":          {manifest: `{"name": "x"}`, asked: []string{"package.json for <> <packages/a>"}},
		"below the top":       {manifest: `{"devDependencies": {"standin": "1.0.0"}}`, asked: []string{"package.json for <> <packages/a>"}},
		"another case":        {manifest: `{"Standin": {}}`, asked: []string{"package.json for <> <packages/a>"}},
		"beside a config":     {manifest: `{"name": "x"}`, with: "a off\n", asked: []string{"package.json for <>", "packages/a/standin.yml for <packages/a>"}},
		"no JSON":             {manifest: `{"name": `, asked: []string{"package.json for <>"}, failed: true},
		"a list":              {manifest: `["standin"]`, asked: []string{"package.json for <>"}, failed: true},
		"no JSON by a config": {manifest: `{"name": `, with: "a on\n", asked: []string{"package.json for <>"}, failed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"package.json": `{"standin": {}}`, "packages/a/package.json": c.manifest}
			if c.with != "" {
				files["packages/a/standin.yml"] = c.with
			}
			got, asked, _ := folderProject{files: files, packages: []string{"packages/a"}}.check(t)
			said := []string{}
			for _, a := range asked {
				said = append(said, a.said())
			}
			if !slices.Equal(said, c.asked) {
				t.Errorf("asked %q, want %q", said, c.asked)
			}
			if c.with == "a off\n" && !slices.Equal(blamed(got), []string{"packages/a/standin.yml"}) {
				t.Errorf("the findings blame %q", blamed(got))
			}
			rows := rowsWith(got, "packages/a/package.json is not a JSON object")
			if (len(rows) == 1 && rows[0].Tool == "standin" && slices.Contains(got.Unread, "go.errors.9")) != c.failed {
				t.Errorf("rows %+v, unread %v, want one of the tool: %v", got.NotChecked, got.Unread, c.failed)
			}
		})
	}
}

// TestNoConfigButAPackageManifestIsSaid: a manifest with no key of the tool is
// no config, so every folder is without one.
func TestNoConfigButAPackageManifestIsSaid(t *testing.T) {
	t.Parallel()
	got, asked, _ := folderProject{files: map[string]string{"package.json": `{"name": "x"}`}, packages: []string{"packages/a"}}.check(t)
	if rows := rowsWith(got, "no config of standin was found for "); len(asked) != 0 || len(rows) != 2 {
		t.Errorf("asked %+v, rows %+v", asked, got.NotChecked)
	}
}

// TestAToolThatExtendsAndHasNoConfigIsSaid: a tool that is compared a folder at
// a time and has no config anywhere is a row, though its config extends what is
// placed. One that is handed no prints is asked as before, and says nothing.
func TestAToolThatExtendsAndHasNoConfigIsSaid(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		needs string
		rows  int
	}{"needs built-results": {`"built-results"`, 1}, "needs nothing (a control)": {"", 0}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{noMerge: true, manifest: []string{`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"]}, `, `"needs": []`, `"needs": [` + c.needs + `]`,
				`"extends": false`, `"extends": true`, `"provides": ["entries"]`, `"provides": ["entries", "build", "compare"], "build": {"names": ["standin.conf"], "inputs": ["standin.conf"], "mark": false}`}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if rows := rowsWith(got, "no config of standin was found"); len(rows) != c.rows || c.rows == 1 && rows[0].Tool != "" {
				t.Errorf("rows %+v, want %d of no tool", got.NotChecked, c.rows)
			}
		})
	}
}

// TestAPackageWithoutARuleOfTheToolNeedsNoConfig: where the rulebook gives the
// tool nothing in a package, a config that isn't there is no row.
func TestAPackageWithoutARuleOfTheToolNeedsNoConfig(t *testing.T) {
	t.Parallel()
	got, asked, _ := folderProject{unbound: true, files: map[string]string{"packages/a/standin.yml": "a on\n"}, packages: []string{"packages/a", "packages/b"}}.check(t)
	if len(asked) != 1 || len(rowsWith(got, "no config of standin")) != 0 {
		t.Errorf("asked %+v, rows %+v", asked, got.NotChecked)
	}
}

// TestAFolderThatFailsCostsItsOwnRow: what one folder's files can't be compared
// for is a row of the tool that names the folder, and the others' answers stand.
// Planted: the first failure ends the tool; the row left out.
func TestAFolderThatFailsCostsItsOwnRow(t *testing.T) {
	t.Parallel()
	refuses := func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		if in.Own[0].Path == "packages/a/standin.yml" {
			return plugin.CompareResponse{}, errors.New("standin can't be compared")
		}
		return judgesFirst(in)
	}
	names := func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		if in.Own[0].Path == "packages/a/standin.yml" {
			return plugin.CompareResponse{Unread: []plugin.Unread{{File: "standin.yml", Why: "x"}}}, nil
		}
		return judgesFirst(in)
	}
	for name, c := range map[string]struct {
		p    folderProject
		text string
		want string
	}{
		"its compare fails":           {folderProject{answer: refuses}, "a on\n", "standin can't be compared"},
		"its print fails":             {folderProject{refused: "a broken"}, "a broken\n", "standin prints nothing of"},
		"it names another folder's":   {folderProject{answer: names}, "a on\n", "which it was not given"},
		"its config is a broken link": {folderProject{links: map[string]string{"packages/a/standin.yml": "../../a.cfg"}}, "", "packages/a/standin.yml"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.p.files = map[string]string{"standin.yml": "a on\n", "packages/b/standin.yml": "a off\n"}
			if c.text != "" {
				c.p.files["packages/a/standin.yml"] = c.text
			}
			c.p.packages = []string{"packages/a", "packages/b"}
			got, asked, _ := c.p.check(t)
			rows := rowsWith(got, c.want)
			if len(rows) != 1 || rows[0].Tool != "standin" || !strings.Contains(rows[0].Msg, "packages/a") || !slices.Contains(got.Unread, "go.errors.9") {
				t.Errorf("rows %+v, unread %v", got.NotChecked, got.Unread)
			}
			if !slices.Equal(blamed(got), []string{"packages/b/standin.yml"}) || len(got.Own) != 1 || got.Own[0].File != "standin.yml" {
				t.Errorf("the other folders' answers: findings %+v, own %+v", got.Findings, got.Own)
			}
			for _, a := range asked {
				if strings.HasPrefix(a.said(), "standin.yml for") && strings.Contains(a.said(), "packages/a") {
					t.Errorf("the root's config was held for a package with its own: %s", a.said())
				}
			}
		})
	}
}

// TestACheckComparesNoMoreFoldersThanItsCap: 48 folders with a config are
// compared, and one more is a row of the tool that says how many were not.
//
// boundary: maxFolders
func TestACheckComparesNoMoreFoldersThanItsCap(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		folders int
		row     string
	}{"at the cap": {48, ""}, "one over": {49, "1 folder with a config of standin was not compared"}, "two over": {50, "2 folders with a config of standin were not compared"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files, packages := map[string]string{"standin.yml": "a on\n"}, []string{}
			for i := 1; i < c.folders; i++ {
				dir := fmt.Sprintf("p%02d", i)
				files[dir+"/standin.yml"] = "a on\n"
				packages = append(packages, dir)
			}
			got, asked, _ := folderProject{files: files, packages: packages}.check(t)
			if len(asked) != 48 {
				t.Errorf("%d folders were compared, want 48", len(asked))
			}
			rows := rowsWith(got, "with a config of standin w")
			if c.row == "" && len(rows) != 0 || c.row != "" && (len(rows) != 1 || !strings.Contains(rows[0].Msg, c.row) || rows[0].Tool != "standin" || !slices.Contains(got.Unread, "go.errors.9")) {
				t.Errorf("rows %+v, want %q", rows, c.row)
			}
		})
	}
}

// TestAStricterLineOfOneFolderHidesNoOther: a rule the release's file differs
// in is the project's own only where no folder's lines make it looser.
// Planted: each folder's lines taken alone.
func TestAStricterLineOfOneFolderHidesNoOther(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	for name, c := range map[string]struct {
		second  *plugin.CompareLine // nil for none
		missing bool
		fails   error
		unread  bool   // the plugin did not read the second's file
		beside  string // the second folder's package manifest
		asked   int
		differs bool
	}{
		"stricter in both":            {second: &plugin.CompareLine{Verdict: plugin.VerdictStricter, Looser: &no}, asked: 2},
		"weaker in the second":        {second: &plugin.CompareLine{Verdict: plugin.VerdictWeaker, Looser: &yes}, asked: 2, differs: true},
		"missing in the second":       {missing: true, asked: 2, differs: true},
		"the second was not compared": {fails: errors.New("no"), asked: 2, differs: true},
		"the second was not read":     {unread: true, asked: 2, differs: true},
		"the second is not known":     {beside: "{", asked: 1, differs: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"standin.yml": "b on\n", "packages/a/standin.yml": "b on\n"}
			if c.beside != "" {
				files["packages/a/package.json"] = c.beside
			}
			got, asked, _ := folderProject{built: "b on {\"max\":2}\n", key: "b", packages: []string{"packages/a"}, files: files,
				answer: func(in plugin.CompareRequest) (out plugin.CompareResponse, err error) {
					line := &plugin.CompareLine{Verdict: plugin.VerdictStricter, Looser: &no}
					if in.Own[0].Path != "standin.yml" {
						line, err = c.second, c.fails
						if c.missing {
							out.Missing = []plugin.Missing{{Rule: "go.errors.9", Folders: []string{}}}
						}
						if c.unread {
							out.Unread = []plugin.Unread{{File: in.Own[0].Path, Why: "no"}}
						}
					}
					if line != nil {
						l := *line
						l.File, l.Line, l.EndLine, l.Rule, l.Folders = in.Own[0].Path, 1, 1, "go.errors.9", []string{}
						out.Lines = []plugin.CompareLine{l}
					}
					return out, err
				}}.check(t)
			said := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "differs from the rulebook's rule") })
			if len(asked) != c.asked || said != c.differs {
				t.Errorf("asked %d times, the difference is said: %v, want %v; %+v rows %+v", len(asked), said, c.differs, got.Findings, got.NotChecked)
			}
			// a weaker or missing rule was compared, so the lines were counted
			if counted := c.fails == nil && !c.unread && c.beside == ""; got.OwnCounted != counted {
				t.Errorf("own lines counted %v, want %v", got.OwnCounted, counted)
			}
		})
	}
}

// TestAWeakerLineOfAFoldersOwnConfigFailsUntilUpgradeRecordsIt: a tool that is
// compared by what it prints has its lines in the record as any other, so a
// weaker line in the config of a folder below the pin's fails as a new one,
// for a should rule too, and its finding names the command that records it.
// Risk: a weaker line of a package is listed and ends nothing, with a command
// there that records it.
func TestAWeakerLineOfAFoldersOwnConfigFailsUntilUpgradeRecordsIt(t *testing.T) {
	t.Parallel()
	yes := true
	for name, should := range map[string]bool{"a should rule": true, "a must rule": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, asked, _ := folderProject{should: should, packages: []string{"packages/a"},
				files: map[string]string{"standin.yml": "a on\n", "packages/a/standin.yml": "a on\n"},
				answer: func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
					line := plugin.CompareLine{File: in.Own[0].Path, Line: 1, EndLine: 1, Rule: "go.errors.9", Folders: []string{}, Verdict: plugin.VerdictCovered}
					if line.File != "standin.yml" {
						line.Verdict, line.Looser, line.Theirs = plugin.VerdictWeaker, &yes, canon.String("9")
					}
					return plugin.CompareResponse{Lines: []plugin.CompareLine{line}}, nil
				}}.check(t)
			var weaker []model.GateFinding
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "is weaker than release") {
					weaker = append(weaker, f)
				}
			}
			if len(asked) != 2 || len(weaker) != 1 {
				t.Fatalf("asked %d times, weaker lines %+v, want one of the second folder; rows %+v", len(asked), weaker, got.NotChecked)
			}
			if f := weaker[0]; f.File != "packages/a/standin.yml" || !f.New || !f.Fails() || !strings.Contains(f.Fix, "type gragas upgrade") {
				t.Errorf("the line: %+v, want it of the folder's file, new, failing, its fix naming gragas upgrade", f)
			}
		})
	}
}

// TestAFolderThatWasNotComparedLeavesItsMissingRuleFailing: with the lines
// recorded, the missing rule of a must rule is listed only where every folder
// was compared. A folder that was not may be why the rule is missing.
// Risk: a check ends 0 over a folder nobody read.
func TestAFolderThatWasNotComparedLeavesItsMissingRuleFailing(t *testing.T) {
	t.Parallel()
	yes := true
	recorded := standinRow + `{"file":"standin.yml","folder":"","format":1,"kind":"weaker","rule":"go.errors.9","text":"a off","theirs":"\"off\"","tool":"standin"}` + "\n"
	for name, fails := range map[string]bool{"one folder fails": true, "each folder compared (a control)": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, _ := folderProject{packages: []string{"packages/a"},
				files: map[string]string{weakerFile: recorded, "standin.yml": "a off\n", "packages/a/standin.yml": "a on\n"},
				answer: func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
					if in.Own[0].Path != "standin.yml" {
						if fails {
							return plugin.CompareResponse{}, errors.New("standin can't be compared")
						}
						return plugin.CompareResponse{}, nil
					}
					return plugin.CompareResponse{
						Lines: []plugin.CompareLine{{File: "standin.yml", Line: 1, EndLine: 1, Rule: "go.errors.9", Verdict: plugin.VerdictWeaker,
							Looser: &yes, Theirs: canon.String("off"), Folders: []string{""}}},
						Missing: []plugin.Missing{{Rule: "go.errors.9", Folders: []string{""}}},
					}, nil
				}}.check(t)
			at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "leaves standin without") })
			if at < 0 || got.Findings[at].Fails() != fails {
				t.Errorf("the missing rule, want failing %v: %+v rows %+v", fails, got.Findings, got.NotChecked)
			}
		})
	}
}

// TestAFolderWhoseRunIsNotHeldEndsTheCheck: a run that this machine can neither
// hold nor read halts the check, and no later folder is asked.
func TestAFolderWhoseRunIsNotHeldEndsTheCheck(t *testing.T) {
	t.Parallel()
	_, asked, _ := folderProject{halt: port.ErrNotHeld, packages: []string{"packages/a"},
		files: map[string]string{"standin.yml": "a on\n", "packages/a/standin.yml": "a on\n"},
		answer: func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{}, port.ErrNotHeld
		}}.check(t)
	if len(asked) != 1 {
		t.Errorf("%d folders were asked, want 1", len(asked))
	}
}

// TestNoFolderIsComparedWithNoPrintOfThePlacedFiles: with nothing printed of
// the placed files each folder would be held to nothing, so none is asked and
// the tool has one row.
func TestNoFolderIsComparedWithNoPrintOfThePlacedFiles(t *testing.T) {
	t.Parallel()
	got, asked, _ := folderProject{silent: true, packages: []string{"packages/a"},
		files: map[string]string{"standin.yml": "a on\n", "packages/a/standin.yml": "a on\n"}}.check(t)
	if rows := rowsWith(got, "printed nothing of the placed files"); len(asked) != 0 || len(rows) != 1 || rows[0].Tool != "standin" || !slices.Contains(got.Unread, "go.errors.9") {
		t.Errorf("asked %d times, rows %+v, unread %v", len(asked), got.NotChecked, got.Unread)
	}
}

// TestARowOfAFolderHidesAListedName: the rows of a folder without a config, of
// one whose manifest is not JSON and of one that fails hold no listed name.
func TestARowOfAFolderHidesAListedName(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ at, text, row string }{
		"no config":    {"packages/a/standin.yml", "a on\n", "no config of standin was found for packages/"},
		"no JSON":      {"packages/quuxname/package.json", "{", "is not a JSON object"},
		"not compared": {"packages/quuxname/standin.yml", "a broken\n", "the own lines of standin in packages/"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, _ := folderProject{names: "quuxname\n", refused: "a broken", files: map[string]string{c.at: c.text},
				packages: []string{"packages/a", "packages/quuxname"}}.check(t)
			if len(rowsWith(got, c.row)) == 0 || len(rowsWith(got, "quuxname")) != 0 {
				t.Errorf("rows %+v", got.NotChecked)
			}
		})
	}
}

// TestARowOfAFolderEscapesItsName: a folder's name with a control character is
// escaped in its row.
func TestARowOfAFolderEscapesItsName(t *testing.T) {
	t.Parallel()
	got, _, _ := folderProject{files: map[string]string{"packages/a/standin.yml": "a on\n"}, packages: []string{"packages/a", "packages/b\x1b[2J"}}.check(t)
	rows := rowsWith(got, "no config of standin was found for packages/b")
	if len(rows) != 1 || strings.Contains(rows[0].Msg, "\x1b") {
		t.Errorf("rows %+v", got.NotChecked)
	}
}

// TestAPackageNoConfigOfAProjectToolGovernsIsSaid: a tool whose configs are a
// project's, one a project, checks nothing of a package that no config is at or
// above, so check says which. It says nothing where a config above governs the
// package or one could not be read. A config that a command of the project's
// names counts in its own folder, and where that is neither the root nor a
// package's, check says nothing of the tool.
// Planted: the row asked of a tool that needs built-results alone (the case with
// no config of its own red); folders above that are no package left out.
func TestAPackageNoConfigOfAProjectToolGovernsIsSaid(t *testing.T) {
	t.Parallel()
	const workflow = ".github/workflows/ci.yml"
	script := func(line string) string { return `{"scripts": {"types": "` + line + `"}}` }
	for name, c := range map[string]struct {
		files map[string]string
		links map[string]string
		none  []string
	}{
		"a package with none":                        {files: map[string]string{"packages/a/standin.yml": "a on\n"}, none: []string{"the root", "packages/b"}},
		"the root's governs all":                     {files: map[string]string{"standin.yml": "a on\n"}},
		"a folder above that is no package":          {files: map[string]string{"packages/standin.yml": "a on\n"}, none: []string{"the root"}},
		"one that could not be read":                 {files: map[string]string{"packages/a/standin.yml": "a on\n"}, links: map[string]string{"standin.yml": "a.cfg"}},
		"one above that could not be read":           {files: map[string]string{"packages/a/standin.yml": "a on\n"}, links: map[string]string{"packages/standin.yml": "../a.cfg"}, none: []string{"the root"}},
		"a command names another at the root":        {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": script("standin -p standin.build.yml")}},
		"a command names another, joined by =":       {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": script("npx standin --project=cfg/other.yml && echo")}},
		"a package's command names another":          {files: map[string]string{"packages/a/standin.yml": "a on\n", "packages/b/package.json": script("standin -b ../../build.yml")}},
		"a package's command names one of its own":   {files: map[string]string{"packages/a/standin.yml": "a on\n", "packages/b/package.json": script("standin -p standin.build.yml")}, none: []string{"the root"}},
		"a command names one in a package's folder":  {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": script("standin -p packages/b/standin.build.yml")}, none: []string{"the root"}},
		"a command names one in no package's folder": {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": script("standin -p configs/standin.yml")}},
		"a command names one that is looked for":     {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": script("standin -p packages/a/standin.yml")}, none: []string{"the root", "packages/b"}},
		"a command names a folder that has one":      {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": script("standin -p packages/a")}, none: []string{"the root", "packages/b"}},
		"another program's -p":                       {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": script("mkdir -p dist && standin --noEmit")}, none: []string{"the root", "packages/b"}},
		"a list after -b":                            {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": script("standin -b packages/a/build.yml packages/b/build.yml > log.txt")}, none: []string{"the root"}},
		"a command over two lines":                   {files: map[string]string{"packages/a/standin.yml": "a on\n", workflow: "steps:\n  - run: |\n      standin --noEmit \\\n        -p standin.build.yml\n"}},
		"a command in a comment":                     {files: map[string]string{"packages/a/standin.yml": "a on\n", workflow: "steps:\n  # - run: standin -p standin.old.yml\n  - run: make # standin -p standin.older.yml\n"}, none: []string{"the root", "packages/b"}},
		"a script after one that runs it":            {files: map[string]string{"packages/a/standin.yml": "a on\n", "package.json": `{"scripts":{"types":"standin -b","clean":"mkdir -p dist"}}`}, none: []string{"the root", "packages/b"}},
		"a file of commands that is not read":        {files: map[string]string{"packages/a/standin.yml": "a on\n", "a.sh": "x"}, links: map[string]string{workflow: "../../a.sh"}},
		"no config anywhere":                         {files: map[string]string{}, none: []string{"the root", "packages/a", "packages/b"}},
		"none anywhere and a command names one":      {files: map[string]string{"package.json": script("standin -p standin.build.yml")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, _ := folderProject{same: true, project: true, files: c.files, links: c.links, packages: []string{"packages/a", "packages/b"}}.check(t)
			var none []string
			for _, n := range rowsWith(got, "no config of standin was found") {
				if n.Tool != "" {
					t.Errorf("the row names the tool: %+v", n)
				}
				none = append(none, strings.TrimPrefix(strings.TrimPrefix(n.Msg, "no config of standin was found"), " for "))
			}
			if !slices.Equal(none, c.none) {
				t.Errorf("no config was found for %q, want %q; rows %+v", none, c.none, got.NotChecked)
			}
		})
	}
}

// A tool that takes no file in has one config, which the project's lines are
// built into: no package is without one.
func TestNoPackageIsSaidWithoutTheConfigOfAToolThatExtendsNothing(t *testing.T) {
	t.Parallel()
	got, _, _ := folderProject{
		same: true, project: true, ownFile: true, packages: []string{"packages/a"},
		files: map[string]string{"project.json": "{}\n"},
	}.check(t)
	if rows := rowsWith(got, "no config of standin was found for"); len(rows) > 0 {
		t.Errorf("rows %+v", rows)
	}
}

// noBases seeds that HEAD shares no commit with any branch a base is looked for
// at, as a check that loads the tiers asks.
func noBases() map[[2]string]string {
	out := map[[2]string]string{}
	for _, ref := range []string{"origin/HEAD", "origin/main", "origin/master", "main", "master"} {
		out[[2]string{ref, "HEAD"}] = ""
	}
	return out
}
