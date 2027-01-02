package coreapi_test

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	// presetKeys is the file the release places for standin, one entry a line:
	// its key, on or off, and its options.
	presetKeys = "a on\nb on {\"max\":3}\nc off\n"
	unheldFile = ".gragas/presets/standin/notes.txt"
)

// placedProject is a project at release 1.0.0, which places presetKeys for
// standin, and what a case changes of it.
type placedProject struct {
	tool   string // the tool whose plugin places the file, "" for standin
	preset string // the file the release places, "" for presetKeys
	own    string // the project's own settings, "" for none
	have   string // the placed file the project has, "" for the one that is right
	gone   bool   // the project has no placed file
	held   string // the text whose digest the lock holds for it, "" for have's
	bare   bool   // the lock holds no placed file
	// rooted is the text of standin.conf at the project's root, which the lock
	// holds as rootHeld.
	rooted, rootHeld string
	// shownHeld is the text of a second file, shown.json, which the lock holds
	// beside no placed file (bare).
	shownHeld string
	// byHand is a file the project has and the lock holds with its digest, in a
	// row no release wrote.
	byHand string

	files     map[string]string // laid over the project's own
	unshipped bool              // the release ships no file where its plugin says it places one
	folderPin bool              // the pin names a folder of rules, and there is no lock
	noMerge   bool              // the release's plugin merges nothing
	twoOf     bool              // the release's plugin serves the target config beside source
	install   func(w *porttest.World, root model.Root) *porttest.StandinPlugin
	release   map[string]string // laid over the release's own files
	wrap      func(p *port.Ports, a *coreapi.ProjectAsk)
	manifest  []string                     // changes to the release's manifest, as shipsPlugin takes them
	links     map[string]string            // links of the project, by path, to their targets
	bundle    func(string) string          // changes the release's rulebook file
	shipped   func(tree map[string]string) // sees the release's files
	tags      string                       // the pin's tags after part:go, each with its comma
	folder    string                       // the folder of its repository the project lies in, "" for the root
	top       map[string]string            // files of the repository's root, where folder is set
	members   string                       // members put in the pin, each with its comma
	skips     string                       // the lines of the pin's skip
	pinTop    string                       // members of the pin itself, each with its comma
	same      string                       // the pairs of the pin's same
	levels    string                       // the lines of the pin's level
	changes   string                       // the lines of the pin's change
	locked    []string                     // files of the release the lock holds beside its rulebook file, in order
	// atRef, when set, makes the folder a repository whose tag old holds the
	// project's files as atRef changes them.
	atRef func(files map[string]string)
	names string // the listed names, when the run has a list of them
	// lockPackage is the installed package the lock names, "" for none.
	lockPackage string
	// installedAt are the places the release is installed at, its files with
	// those of changed in their place.
	installedAt []string
	changed     map[string]string
	// after, when set, is run once the check has answered: check makes the same
	// check again, over the same world. home is the folder /kept, made before
	// the first check.
	after func(w *porttest.World, home model.Root, ports port.Ports, first model.ProjectCheck, check func() (model.ProjectCheck, error))
}

// lockHeld is the project's lock of the release tree, whose sum is sum, with
// what c says it holds.
func (c placedProject) lockHeld(t *testing.T, tree map[string]string, sum, placedAt, have string) string {
	t.Helper()
	lock := lockOfRelease("1.0.0", digest.Prefixed([]byte(tree[format.RulebookFile])), sum)
	if !c.bare {
		held := c.held
		if held == "" {
			held = have
		}
		lock = strings.Replace(lock, `"tools":[]`, `"tools":[{"digest":"`+digest.Prefixed([]byte(held))+`","path":"`+placedAt+`"}]`, 1)
		if !strings.Contains(lock, placedAt) {
			t.Fatalf("the lock holds no placed file: %s", lock)
		}
	}
	if c.shownHeld != "" {
		had := lock
		lock = strings.Replace(lock, `"tools":[]`, `"tools":[{"digest":"`+digest.Prefixed([]byte(c.shownHeld))+`","path":"`+path.Dir(placedAt)+`/shown.json"}]`, 1)
		if lock == had {
			t.Fatalf("the lock holds no second file: %s", lock)
		}
	}
	if c.byHand != "" {
		row := `{"digest":"` + digest.Prefixed([]byte(byHandText)) + `","path":"` + c.byHand + `"}`
		had := lock
		// the lock keeps its rows in the order of their paths
		if c.bare {
			lock = strings.Replace(lock, `"tools":[]`, `"tools":[`+row+`]`, 1)
		} else if c.byHand < placedAt {
			lock = strings.Replace(lock, `"tools":[`, `"tools":[`+row+`,`, 1)
		} else {
			lock = strings.Replace(lock, placedAt+`"}`, placedAt+`"},`+row, 1)
		}
		if lock == had {
			t.Fatalf("the lock holds no row by hand: %s", lock)
		}
	}
	if c.rootHeld != "" {
		lock = strings.Replace(lock, placedAt+`"}]`, placedAt+`"},{"digest":"`+digest.Prefixed([]byte(c.rootHeld))+`","path":"standin.conf"}]`, 1)
		if !strings.Contains(lock, `"path":"standin.conf"`) {
			t.Fatalf("the lock holds no file at the root: %s", lock)
		}
	}
	for _, file := range slices.Backward(c.locked) {
		lock = strings.Replace(lock, `"files":[`, `"files":[{"digest":"`+digest.Prefixed([]byte(tree[file]))+`","path":"`+file+`"},`, 1)
	}
	if c.lockPackage != "" {
		had := lock
		lock = strings.Replace(lock, `"package":""`, `"package":"`+c.lockPackage+`"`, 1)
		if lock == had {
			t.Fatalf("the lock names no package to set: %s", lock)
		}
	}
	return lock
}

// withLines is pin with the lines of level, change and skip that c gives it.
func (c placedProject) withLines(pin string) string {
	for _, m := range []struct{ name, lines string }{{"level", c.levels}, {"change", c.changes}, {"skip", c.skips}, {"same", c.same}} {
		if m.lines != "" {
			pin = strings.Replace(pin, `"tags":`, `"`+m.name+`":[`+m.lines+`],"tags":`, 1)
		}
	}
	return strings.Replace(pin, "{", "{"+c.pinTop, 1)
}

// check runs gragas check in the project.
func (c placedProject) check(t *testing.T) (model.ProjectCheck, *porttest.StandinPlugin, error) {
	t.Helper()
	tool := cmp.Or(c.tool, "standin")
	placedAt := ".gragas/presets/" + tool + "/standin.conf"
	files := map[string]string{"a.json": "{}\n", ".git": "gitdir: elsewhere\n"}
	if c.own != "" {
		files[ownAt] = c.own
	}
	if !c.gone {
		files[placedAt] = cmp.Or(c.have, presetKeys+c.own)
	}
	maps.Copy(files, c.files)
	if c.byHand != "" {
		files[c.byHand] = byHandText
	}
	if c.rooted != "" {
		files["standin.conf"] = c.rooted
	}
	w, l, a := releaseWorldOf(t, testedIdentity("0.1.0"), "2.5.0", "v1.0.0", files)
	readStandIns(w.World)
	w.SeedAssets(realContractSchemas(t))
	w.Seed(releasesCache, nil)
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	install := c.install
	if install == nil {
		install = reads
	}
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.0.0"})
	w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	pl := install(w.World, l.Root)
	if c.noMerge {
		pl.Facts.Build.Own = nil
	}
	if c.folderPin {
		got, err := checkIn(t, w, l, a)
		return got, pl, err
	}

	tree := releaseBook(testedIdentity("0.1.0"), "k")
	maps.Copy(tree, upRelease(t, "1.0.0"))
	tree[format.RulebookFile] = strings.ReplaceAll(tree[format.RulebookFile], `"fixture-parent"`, `"example"`)
	const partless = "\"structure\": {\n    \"format\": 0\n  }"
	if !strings.Contains(tree[format.RulebookFile], partless) {
		t.Fatal("the stand-in bundle has a part now: pin that one")
	}
	tree[format.RulebookFile] = strings.Replace(tree[format.RulebookFile], partless,
		`"structure": {"format": 0, "layers": [{"name": "Language", "order": 1, "slug": "language",
    "parts": [{"concerns": [], "layer": "language", "name": "Go", "order": 1, "slug": "go"}]}]}`, 1)
	tree[format.RulebookFile] = releaseJSON(tree[format.RulebookFile])
	spoil := mergesOwn()
	if c.noMerge {
		spoil = nil
	}
	if c.twoOf {
		spoil = append(spoil, `"targets": ["source"]`, `"targets": ["source", "config"]`)
	}
	if c.bundle != nil {
		tree[format.RulebookFile] = releaseJSON(c.bundle(tree[format.RulebookFile]))
	}
	spoil = append(spoil, c.manifest...)
	shipsPlugin(t, tree, tool, places, spoil...)
	tree["presets/"+tool+"/standin.conf"] = cmp.Or(c.preset, presetKeys)
	if c.unshipped {
		delete(tree, "presets/"+tool+"/standin.conf")
	}
	maps.Copy(tree, c.release)
	if c.shipped != nil {
		c.shipped(tree)
	}
	w.SeedRelease(bookFrom, "v1.0.0", tree)
	sum := porttest.TreeSum(tree)
	copied, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v1.0.0")
	if err == nil {
		sum, err = w.Ports().Remote.Sum(t.Context(), copied)
	}
	if err != nil {
		t.Fatal(err)
	}
	lock := c.lockHeld(t, tree, sum, placedAt, cmp.Or(c.have, presetKeys+c.own))
	for _, at := range c.installedAt {
		over := maps.Clone(tree)
		maps.Copy(over, c.changed)
		for name, text := range over {
			files[path.Join(at, name)] = text
		}
	}
	files[".gragas/lock.json"] = lock
	files[".gragas/pin.json"] = onePin(c.members+`"name":"example","source":"`+bookFrom+`","version":"1.0.0"`, `"part:go"`+c.tags)
	files[".gragas/pin.json"] = c.withLines(files[".gragas/pin.json"])
	start := string(l.Root)
	if c.folder != "" {
		repo := map[string]string{".git": "gitdir: elsewhere\n"}
		for at, text := range files {
			if at != ".git" {
				repo[path.Join(c.folder, at)] = text
			}
		}
		maps.Copy(repo, c.top)
		files, start = repo, path.Join(start, c.folder)
	}
	w.Seed(string(l.Root), files)
	if c.names != "" {
		w.SeedOutside("/names", c.names)
		a.NamesFile = "/names"
	}
	if c.atRef != nil {
		then := maps.Clone(files)
		c.atRef(then)
		commit := strings.Repeat("a", 40)
		w.SeedRepo(l.Root, porttest.Repo{Tags: map[string]porttest.Rev{"old": {Commit: commit, Files: then}}, Bases: map[[2]string]string{{"old", "old"}: commit}})
	}
	for at, target := range c.links {
		w.Link(l.Root, at, target)
	}
	var home model.Root
	if c.after != nil {
		home = w.Seed("/kept", map[string]string{})
		w.Instant(time.Unix(1_800_000_000, 0))
	}
	ports := w.Ports()
	if c.wrap != nil {
		c.wrap(&ports, &a)
	}
	got, err := coreapi.CheckProjectAt(t.Context(), ports, start, ".gragas/pin.json", a)
	if c.after != nil && err == nil {
		c.after(w.World, home, ports, got, func() (model.ProjectCheck, error) {
			return coreapi.CheckProjectAt(t.Context(), ports, start, ".gragas/pin.json", a)
		})
	}
	return got, pl, err
}

// ownConfig is the manifest change that has standin take standin.yml by
// itself, and maybe package.json in its place.
func ownConfig() []string {
	return []string{`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"], "beside": ["package.json"]}, `}
}

// reads installs the plugin of standin that merges as joins does and reads the
// entries of a file by its lines, a later line of a key over an earlier one.
func reads(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	return readsAs(w, root, "standin")
}

// readsAs is reads for the plugin of tool.
func readsAs(w *porttest.World, root model.Root, tool string) *porttest.StandinPlugin {
	p := joinsAs(w, root, tool)
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	at := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		at = at.Add(time.Second) // a read's run is named by its instant
		w.Instant(at)
		return plugin.PlanResponse{Final: true}, nil
	}
	p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		if len(in.Config) == 0 {
			return plugin.EntriesResponse{}, nil
		}
		return plugin.EntriesResponse{Entries: entriesIn(*in.Config[0].Data.Text)}, nil
	}
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpCompare)
	p.OnCompare = comparesOwn(presetKeys)
	return p
}

// entriesIn is the entries of a file of the stand-in tool. ESC in a key is the
// control character, which a config that holds it is refused for.
func entriesIn(text string) []plugin.Entry {
	by := map[string]plugin.Entry{}
	for line := range strings.Lines(text) {
		f := strings.SplitN(strings.TrimSpace(line), " ", 3)
		if len(f) < 2 {
			continue
		}
		e := plugin.Entry{Key: strings.ReplaceAll(f[0], "ESC", "\x1b"), On: f[1] == "on"}
		if len(f) == 3 {
			v, err := canon.Decode([]byte(f[2]))
			if err != nil {
				panic(err)
			}
			e.Options = v
		}
		by[e.Key] = e
	}
	out := make([]plugin.Entry, 0, len(by))
	for _, k := range slices.Sorted(maps.Keys(by)) {
		out = append(out, by[k])
	}
	return out
}

// TestCheckSaysAPluginThatNamesNoConfigOfItsTool: a tool whose setting is
// words of a command, with no config named for it, is one row and no finding.
func TestCheckSaysAPluginThatNamesNoConfigOfItsTool(t *testing.T) {
	t.Parallel()
	const row = "the plugin for standin doesn't say which config standin takes by itself, so none was looked for"
	for name, c := range map[string]struct {
		manifest []string
		want     int
	}{"none named": {want: 1}, "one named": {manifest: ownConfig()}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := (placedProject{manifest: c.manifest, bundle: boundStandin(t)}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := 0
			for _, n := range got.NotChecked {
				if strings.HasPrefix(n.Msg, row) {
					if !strings.HasSuffix(n.Msg, "; not judged: go.errors.9") || !slices.Contains(got.Unread, "go.errors.9") || n.Tool != "" {
						t.Errorf("check counts %v for the row of %q: %q", got.Unread, n.Tool, n.Msg)
					}
					said++
				}
			}
			if said != c.want {
				t.Errorf("check says %q %d times, want %d: %+v", row, said, c.want, got.NotChecked)
			}
		})
	}
}

// placedSaid is the findings and the not checked rows of p that say something
// of the placed files, a line each.
func placedSaid(p model.ProjectCheck) string {
	var out []string
	for _, f := range p.Findings {
		if strings.Contains(f.File, ".gragas/presets/") || f.File == "standin.yml" {
			out = append(out, fmt.Sprintf("%s %s: %s | %s", f.Kind, f.File, f.Msg, f.Fix))
		}
	}
	for _, n := range p.NotChecked {
		if strings.Contains(n.Msg, "presets/") || strings.Contains(n.Msg, "placed") || strings.Contains(n.Msg, "its config") || strings.Contains(n.Msg, "own lines") || strings.Contains(n.Msg, "read the config") {
			out = append(out, "not checked "+n.Tool+": "+n.Msg)
		}
	}
	return strings.Join(out, "\n")
}

// TestCheckHoldsAPlacedFileToTheReleaseAndTheProjectsOwnSettings: the file the
// lock's release places, with the project's own settings merged in again, is
// what the project has, or check names it once, with why and what mends it.
// Settings changed or taken away since the file was placed, and a lock changed
// by hand to hold an edited file, are named though the lock's digest holds the
// file. A file the lock holds that the run could not hold to the release has a
// row that ends it "not ready"; what else cannot be read ends no run.
// Risk: a rule of the tool off in the file it reads, and a check that is green.
func TestCheckHoldsAPlacedFileToTheReleaseAndTheProjectsOwnSettings(t *testing.T) {
	t.Parallel()
	const differs = "installed-file-differs " + placedAt + ": the placed file " + placedAt
	const again = " | type gragas preset to place it again"
	const stale = "placed-file-out-of-date " + placedAt + ": the placed file " + placedAt + " is out of date: "
	for name, c := range map[string]struct {
		in   placedProject
		want []string // what the one line said holds, none for no line
	}{
		"as placed, with no settings":        {},
		"its second file, as placed":         {in: placedProject{install: showsAReport, manifest: append(reportName(), runsShown("{tool} -c {shown} .")...), files: map[string]string{shownAt: shownText}}},
		"its second file, gone":              {in: placedProject{install: showsAReport, manifest: append(reportName(), runsShown("{tool} -c {shown} .")...)}, want: []string{shownAt, "is not there"}},
		"its second file, a person's":        {in: placedProject{install: showsAReport, manifest: append(reportName(), runsShown("{tool} -c {shown} .")...), files: map[string]string{shownAt: "mine\n"}}, want: []string{shownAt, "move it away"}},
		"as placed, with settings":           {in: placedProject{own: "d on\n"}},
		"as placed, with other line ends":    {in: placedProject{have: strings.ReplaceAll(presetKeys, "\n", "\r\n"), held: presetKeys}},
		"settings changed since":             {in: placedProject{own: "d on\n", have: presetKeys + "e on\n"}, want: []string{stale, "the build writes another: ", "line 4", again}},
		"settings written since":             {in: placedProject{own: "d on\n", have: presetKeys}, want: []string{stale, "the build writes another: ", again}},
		"settings taken away since":          {in: placedProject{have: presetKeys + "d on\n"}, want: []string{stale, "release 1.0.0 writes another: ", again}},
		"edited":                             {in: placedProject{have: "a off\n", held: presetKeys}, want: []string{differs, "move it away, then type gragas preset"}},
		"edited, and the settings changed":   {in: placedProject{own: "d on\n", have: "a off\n", held: presetKeys}, want: []string{differs, "move it away, then type gragas preset"}},
		"edited, and the lock changed to it": {in: placedProject{have: "a off\n"}, want: []string{stale, "release 1.0.0 writes another: ", again}},
		"gone":                               {in: placedProject{gone: true, held: presetKeys}, want: []string{differs, "is gone", again}},
		"not in the lock, and the release's": {in: placedProject{bare: true}},
		"a config of the tool's own beside it": {in: placedProject{manifest: ownConfig(), files: map[string]string{"standin.yml": "x\n"}},
			want: []string{"tool-config standin.yml: standin takes standin.yml when it runs without --config", "move its lines to " + ownAt + " and delete it"}},
		"a file it may read in that one's place": {in: placedProject{manifest: ownConfig(), files: map[string]string{"package.json": "{}\n"}},
			want: []string{"not checked : standin may take its config from package.json when it runs without --config; gragas didn't look inside"}},
		"its config is a link out of the project": {in: placedProject{manifest: ownConfig(), links: map[string]string{"standin.yml": "../elsewhere"}},
			want: []string{"tool-config standin.yml: standin takes standin.yml when it runs without --config"}},
		"its config is a link to nothing": {in: placedProject{manifest: ownConfig(), links: map[string]string{"standin.yml": "gone"}},
			want: []string{"tool-config standin.yml: standin takes standin.yml when it runs without --config"}},
		"its plugin names a config and none is there": {in: placedProject{manifest: ownConfig()}},
		"not in the lock, and a person's":             {in: placedProject{bare: true, have: "mine\n"}, want: []string{differs, "is not release 1.0.0's: ", "move it away"}},
		"the release does not ship the file":          {in: placedProject{own: "d on\n", unshipped: true}, want: []string{"not checked standin: the placed files were not held to release 1.0.0: ", "presets/standin/standin.conf", "the lock holds was not held"}},
		"settings no plugin is there to merge": {in: placedProject{own: "d on\n", install: func(*porttest.World, model.Root) *porttest.StandinPlugin { return nil }},
			want: []string{"not checked standin: the placed file " + placedAt + " the lock holds was not held to the release: the files placed for standin were not held to the project's own settings: no plugin is installed for standin", "gragas upgrade"}},
		"settings the plugin refuses": {in: placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
				return plugin.BuildResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "a would be off\x1b[2J"}
			}
			return p
		}}, want: []string{"installed-file-differs " + ownAt, `a would be off\x1b[2J`}},
		"a file no plugin merges": {in: placedProject{files: map[string]string{unheldFile: "x\n"}},
			want: []string{"not checked : gragas reads nothing of " + unheldFile, "reads project.json of the project's own, and no other file"}},
		"settings of a tool whose plugin has no merge": {in: placedProject{noMerge: true, files: map[string]string{ownAt: "d on\n"}},
			want: []string{"not checked : gragas reads nothing of " + ownAt, "the plugin release 1.0.0 ships for standin reads no file of the project's own here"}},
		"settings of a tool the release places nothing for": {in: placedProject{files: map[string]string{".gragas/presets/other/project.json": "x\n"}},
			want: []string{"not checked : gragas reads nothing of .gragas/presets/other/project.json", "release 1.0.0 places no file for other"}},
		"a file beside the tools' folders": {in: placedProject{files: map[string]string{".gragas/presets/project.json": "x\n"}},
			want: []string{"not checked : gragas reads nothing of .gragas/presets/project.json", "in the folder of its tool"}},
		"a pin that names a folder": {in: placedProject{folderPin: true, gone: true, files: map[string]string{ownAt: "d on\n"}},
			want: []string{"not checked : gragas reads nothing of " + ownAt, "names a folder, and only a release places a file"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, pl, err := c.in.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := placedSaid(got)
			if len(c.want) == 0 && said != "" || len(c.want) > 0 && (said == "" || strings.Contains(said, "\n")) {
				t.Errorf("check says of the placed files:\n%s\nwant %d line", said, min(len(c.want), 1))
			}
			for _, want := range c.want {
				if !strings.Contains(said, want) {
					t.Errorf("check says\n%s\nwant %q in it", said, want)
				}
			}
			want := 1
			if c.in.folderPin || c.in.unshipped {
				want = 0 // nothing is placed, so nothing is built
			}
			if pl != nil && buildsOf(pl) != want {
				t.Errorf("the plugin was asked %v, want %d builds", pl.Calls(), want)
			}
		})
	}
}

const (
	shownAt   = ".gragas/presets/standin/report.conf"
	shownText = "b on\n"
)

// reportName is the manifest change that lets a build name the second file.
func reportName() []string {
	return []string{`"names": ["standin.conf"]`, `"names": ["report.conf", "standin.conf"]`}
}

// runsShown is the manifest change that gives line for the second file.
func runsShown(line string) []string {
	return []string{`"warning": false, `, `"warning": false, "wiring": {"run_line_shown": "` + line + `"}, `, `"needs": []`, `"needs": ["run-line-shown"]`}
}

// showsAReport is reads for a plugin whose build answers a second file, one
// that is only shown.
func showsAReport(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	p := reads(w, root)
	p.Facts.Build.Names = []string{"report.conf", "standin.conf"}
	build := p.OnBuild
	p.OnBuild = func(req plugin.BuildRequest) (plugin.BuildResponse, error) {
		out, err := build(req)
		out.Files = append(out.Files, plugin.BuiltFile{Path: path.Base(shownAt), Role: plugin.RoleShown, Text: shownText})
		return out, err
	}
	return p
}

func TestCheckPrintsTheLineThatRunsTheSecondFile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		line *string
		want string
	}{
		"a plugin with the line": {line: new("{tool} -c {shown} ."), want: "standin: standin -c " + shownAt + " ."},
		"a plugin with no line":  {want: "the rules of " + shownAt + " are not checked: its plugin gives no line"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := placedProject{manifest: reportName(), files: map[string]string{shownAt: shownText}, install: showsAReport}
			if c.line != nil {
				in.manifest = append(in.manifest, runsShown(*c.line)...)
			}
			got, _, err := in.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := strings.Join(got.RunShown, "\n")
			for _, n := range got.NotChecked {
				said += "\n" + n.Msg
			}
			if !strings.Contains(said, c.want) {
				t.Errorf("check says\n%s\nwant %q in it", said, c.want)
			}
		})
	}
}

// buildsOf is how many builds p was asked for.
func buildsOf(p *porttest.StandinPlugin) int {
	n := 0
	for _, op := range p.Calls() {
		if op == plugin.OpBuild {
			n++
		}
	}
	return n
}

// comparesOwn is the stand-in's compare: each line of the project's own file
// against the release's lines, and what the built file lost that no own line
// says.
func comparesOwn(release string) func(plugin.CompareRequest) (plugin.CompareResponse, error) {
	return func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
		was, is := map[string]plugin.Entry{}, map[string]plugin.Entry{}
		for _, e := range entriesIn(release) {
			was[e.Key] = e
		}
		for _, f := range in.Built {
			for _, e := range entriesIn(*f.Data.Text) {
				is[e.Key] = e
			}
		}
		said := map[string]bool{}
		for _, f := range in.Own {
			n := 0
			for text := range strings.Lines(*f.Data.Text) {
				n++
				for _, e := range entriesIn(text) {
					line := plugin.CompareLine{File: f.Path, Line: n, EndLine: n, Rule: e.Key, Folders: []string{},
						Verdict: plugin.VerdictCovered, Theirs: e.Options}
					old, has := was[e.Key]
					switch {
					case !has:
						line.Verdict = plugin.VerdictExtra
					case old.On && !e.On:
						loose := true
						line.Verdict, line.Looser = plugin.VerdictWeaker, &loose
					case old.On != e.On || canonOf(old.Options) != canonOf(e.Options):
						loose := false
						line.Verdict, line.Looser = plugin.VerdictStricter, &loose
					}
					said[e.Key] = true
					out.Lines = append(out.Lines, line)
				}
			}
		}
		for _, k := range slices.Sorted(maps.Keys(was)) {
			if was[k].On && !is[k].On && !said[k] {
				out.Missing = append(out.Missing, plugin.Missing{Rule: k, Folders: []string{}})
			}
		}
		return out, nil
	}
}

// canonOf is v's canonical text, "" for none.
func canonOf(v canon.Value) string {
	if v == nil {
		return ""
	}
	b, err := canon.Encode(v, canon.Canonical)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// TestCheckListsWhatTheProjectsOwnSettingsAdd: a line for a rule the release
// does not have, one it has off that is on, and one with a stricter value are
// listed as the project's own, and are no finding, nor is one the release
// holds already, listed to be deleted. A line that turns a rule off
// and a rule the built file lost are findings that name the rule, though the
// plugin let the merge through.
// Risk: a rule turned off by a file no one reads, or an exclusion no one sees.
func TestCheckListsWhatTheProjectsOwnSettingsAdd(t *testing.T) {
	t.Parallel()
	drops := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return builtConf("a on\nc off\n"), nil
		}
		return p
	}
	for name, c := range map[string]struct {
		own, have string
		install   func(w *porttest.World, root model.Root) *porttest.StandinPlugin
		says      []string // each own entry's words after the file, line and tool
		found     string   // what the one finding's line holds, "" for none
	}{
		"one added":                  {own: "d on\n", says: []string{"1: standin d: added"}},
		"one added with its options": {own: "d on {\"z\":1,\"a\":[2]}\n", says: []string{`1: standin d: added, value {"a":[2],"z":1}`}},
		"one the release has off":    {own: "c on\n", says: []string{"1: standin c: differs from the release's"}},
		"other options":              {own: "b on {\"max\":2}\n", says: []string{`1: standin b: differs from the release's, value {"max":2}`}},
		"the release's own again":    {own: "b on {\"max\":3}\na on\nc off\n", says: []string{`1: standin b: the same as the release's, value {"max":3}`, "2: standin a: the same as the release's", "3: standin c: the same as the release's"}},
		"a control character":        {own: "dESC[2J on\n", says: []string{`1: standin d\x1b[2J: added`}},
		"one turned off":             {own: "a off\n", says: []string{"1: standin a: weaker than release 1.0.0's"}, found: ":1: standin a is weaker than release 1.0.0's"},
		"one left out":               {own: "a on\n", have: "a on\nc off\n", install: drops, says: []string{"1: standin a: the same as the release's"}, found: " leaves standin without what release 1.0.0 gives it for b"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: c.own, have: c.have, install: c.install}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var says []string
			for _, e := range got.Own {
				says = append(says, strings.TrimPrefix(e.Msg, ownAt+":"))
				if e.File != ownAt || e.Tool != "standin" {
					t.Errorf("the entry is %+v, want %s of standin", e, ownAt)
				}
			}
			if !slices.Equal(says, c.says) {
				t.Errorf("the project's own are %q, want %q", says, c.says)
			}
			said := placedSaid(got)
			if c.found == "" && said != "" {
				t.Errorf("check says %s, want nothing of the placed files", said)
			}
			if c.found != "" && (!strings.HasPrefix(said, "tool-config "+ownAt) || !strings.Contains(said, c.found) || strings.Contains(said, "\n")) {
				t.Errorf("check says %q, want one finding with %q", said, c.found)
			}
		})
	}
}

// TestCheckSaysWhenTheOwnLinesAreNotCompared: a plugin that fails to compare is
// a row and no finding, a file it did not read is a finding, and a run this
// machine can neither hold nor read halts the check.
// Risk: a check that takes no answer for a file with nothing lost.
func TestCheckSaysWhenTheOwnLinesAreNotCompared(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer plugin.CompareResponse
		err    error
		want   string
		halts  bool
	}{
		"an error":              {err: errors.New("the config is not read"), want: "the config is not read"},
		"a file unread":         {answer: plugin.CompareResponse{Unread: []plugin.Unread{{File: ownAt, Why: "no such form"}}}, want: "is not judged: the plugin of standin did not read it: no such form"},
		"a run not held":        {err: port.ErrNotHeld, halts: true},
		"an answer (a control)": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) { return c.answer, c.err }
				return p
			}}.check(t)
			if errors.Is(err, port.ErrNotHeld) != c.halts || err != nil && !c.halts {
				t.Fatalf("the check ends %v, want a halt: %v", err, c.halts)
			}
			if said := placedSaid(got); !c.halts && (!strings.Contains(said, c.want) || (said == "") != (c.want == "") || strings.Contains(said, "\n")) {
				t.Errorf("check says %q, want one line with %q", said, c.want)
			}
		})
	}
}

// TestCheckSaysAFileSeenInPartAndEndsNothing: a file the plugin read and could
// not see whole is a not_checked row that names no tool, and the check ends as
// it does without it.
// Risk: a project whose config holds one thing a plugin can't follow, and a
// check that never ends green.
func TestCheckSaysAFileSeenInPartAndEndsNothing(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, unseen []plugin.Unread) model.ProjectCheck {
		t.Helper()
		got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureCompareUnseen)
			p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
				return plugin.CompareResponse{Unseen: unseen}, nil
			}
			return p
		}}.check(t)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	without, with := run(t, nil), run(t, []plugin.Unread{{File: ownAt, Why: "a part from a package"}})
	if !without.OwnCounted || with.OwnCounted {
		t.Errorf("own lines counted %v without the file and %v with it, want true and false", without.OwnCounted, with.OwnCounted)
	}
	rows := slices.DeleteFunc(slices.Clone(with.NotChecked), func(n model.NotChecked) bool {
		return !strings.Contains(n.Msg, ownAt) || !strings.Contains(n.Msg, "a part from a package")
	})
	if len(rows) != 1 || rows[0].Tool != "" {
		t.Errorf("rows %+v, want one that names the file and why, and no tool", with.NotChecked)
	}
	if with.Word() != without.Word() || len(with.Findings) != len(without.Findings) || with.NotJudged() != without.NotJudged() {
		t.Errorf("%s with %d findings, want %s with %d as without the row", with.Word(), len(with.Findings), without.Word(), len(without.Findings))
	}
}

// TestANewWeakerLineFailsForAShouldRuleAndNotForATrialOne: the finding a
// weaker line with no record makes fails the run for a should rule, and is
// only listed for a rule on trial.
// Risk: a new weak line passes, or a rule nobody has made yet turns it red.
func TestANewWeakerLineFailsForAShouldRuleAndNotForATrialOne(t *testing.T) {
	t.Parallel()
	for status, listed := range map[string]bool{"active": false, "trial": true} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			should := func(book string) string {
				const rules = `"rules": [`
				if !strings.Contains(book, rules) {
					t.Fatal("the stand-in bundle has another shape now: plant this again")
				}
				return strings.Replace(book, rules, rules+`{"id": "go.errors.9", "statement": "Hold it.", "strength": "should", "status": "`+status+`",
			"reasoning": {}, "origin": "authored", "scope": {"parts": ["go"]},
			"bindings": [{"tool": "standin", "target": "source", "key": "a", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1)
			}
			yes := true
			got, _, err := placedProject{own: "d on\n", bundle: should, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: ownAt, Line: 1, EndLine: 1, Rule: "go.errors.9",
						Folders: []string{"lib"}, Verdict: plugin.VerdictWeaker, Looser: &yes}}}, nil
				}
				return p
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			found := slices.DeleteFunc(slices.Clone(got.Findings), func(f model.GateFinding) bool { return !strings.Contains(f.Msg, "is weaker than") })
			if len(found) != 1 || found[0].Advisory != listed {
				t.Errorf("findings %+v, want one, listed only: %v", found, listed)
			}
		})
	}
}

// TestCheckSaysNoConfigWasFoundToCompare: a tool whose own lines are its
// configs alone, since nothing of the project's is built into what is placed,
// and a project that keeps none: one not_checked row that names no tool, and
// none where a config is found.
// Risk: a config under a name the plugin does not list, loosened, and a check
// that says nothing of it.
func TestCheckSaysNoConfigWasFoundToCompare(t *testing.T) {
	t.Parallel()
	const row = "no config of standin was found"
	manifest := append(ownConfig(), `, "own": "project.json"`, "", `"provides": ["entries", "build"]`, `"provides": ["entries", "build", "compare"]`)
	for name, c := range map[string]struct {
		files map[string]string
		want  int
	}{"no config": {want: 1}, "a config": {files: map[string]string{"standin.yml": "d on\n"}}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var handed []string
			got, _, err := placedProject{manifest: manifest, files: c.files, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.Facts.Build.Own = nil
				compare := p.OnCompare
				p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
					for _, f := range in.Own {
						handed = append(handed, string(f.Path))
					}
					return compare(in)
				}
				return p
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if want := slices.Collect(maps.Keys(c.files)); !slices.Equal(handed, want) {
				t.Errorf("compare was handed %q, want %q", handed, want)
			}
			said := 0
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, row) && n.Tool == "" {
					said++
				}
			}
			if said != c.want {
				t.Errorf("check says %q %d times, want %d: %+v", row, said, c.want, got.NotChecked)
			}
		})
	}
}

// TestCheckSaysWhatTheProjectMadeWeaker: a weaker line is a finding. A line the
// plugin says is the stricter is listed and ends nothing. Where the plugin can't
// tell which value is looser, the line is a finding too.
// Risk: a rule loosened by a number no one compares.
func TestCheckSaysWhatTheProjectMadeWeaker(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	for name, c := range map[string]struct {
		verdict plugin.Verdict
		looser  *bool
		want    model.OwnWord
		found   string
	}{
		"weaker":                 {plugin.VerdictWeaker, &yes, model.OwnWeaker, " is weaker than release 1.0.0's"},
		"stricter":               {plugin.VerdictStricter, &no, model.OwnDiffers, ""},
		"not ranked":             {plugin.VerdictStricter, nil, model.OwnUnjudged, " is not judged: the plugin can't tell"},
		"covered":                {plugin.VerdictCovered, nil, model.OwnCovered, ""},
		"twice, the same either": {plugin.VerdictTwice, &no, "twice", ""},
		"twice, not ranked":      {plugin.VerdictTwice, nil, "twice", " is not judged: the plugin can't tell"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: ownAt, Line: 1, EndLine: 1, Rule: "a",
						Folders: []string{}, Verdict: c.verdict, Looser: c.looser}}}, nil
				}
				return p
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Own) != 1 || got.Own[0].Word != c.want {
				t.Fatalf("the project's own are %+v, want one %q", got.Own, c.want)
			}
			if said := placedSaid(got); (said == "") != (c.found == "") || !strings.Contains(said, c.found) || strings.Contains(said, "\n") {
				t.Errorf("check says %q, want %q", said, c.found)
			}
		})
	}
}

// replacedFiles notes the files a run replaces.
type replacedFiles struct {
	port.Writer
	paths *[]string
}

func (r replacedFiles) Replace(root model.Root, path string, data []byte) error {
	*r.paths = append(*r.paths, path)
	if err := r.Writer.Replace(root, path, data); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// TestARedCheckKeepsTheRecordToo: what a check found held is written whatever
// its verdict. Planted failure: the record kept from a green run stands after
// a red one, and status counts from it.
func TestARedCheckKeepsTheRecordToo(t *testing.T) {
	t.Parallel()
	var wrote []string
	got, _, err := placedProject{have: "a off\n", held: presetKeys, wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
		a.Files.Holds = ".gragas/holds.json"
		p.Writer = replacedFiles{p.Writer, &wrote}
	}}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Findings) == 0 || !slices.Contains(wrote, ".gragas/holds.json") {
		t.Errorf("findings %d, written %v, rows %v", len(got.Findings), wrote, got.NotChecked)
	}
}

// readOnlyRecord refuses to replace a file, as a read-only checkout does.
type readOnlyRecord struct{ port.Writer }

func (readOnlyRecord) Replace(model.Root, string, []byte) error {
	return errors.New("read-only file system")
}

// TestACheckThatCannotKeepItsRecordSaysSo: it ends on the same findings, with
// a row for each file that says it was not kept. Planted failure: the check fails,
// or is silent about it.
func TestACheckThatCannotKeepItsRecordSaysSo(t *testing.T) {
	t.Parallel()
	run := func(keep bool) model.ProjectCheck {
		// a check that reads a config, so it has a tool to record
		w, l, a := stateRecordWorld(t, "", map[string]string{})
		a.Files.Holds = ".gragas/holds.json"
		p := w.Ports()
		if !keep {
			p.Writer = readOnlyRecord{p.Writer}
		}
		got, err := coreapi.CheckProjectLoaded(t.Context(), p, l, a)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	kept, got := run(true), run(false)
	said := map[string]int{}
	for _, row := range got.NotChecked {
		for _, want := range []string{"holds.json could not be written", "the tools found were not recorded"} {
			if strings.Contains(row.Msg, want) {
				said[want]++
			}
		}
	}
	if len(said) != 2 || len(got.Findings) != len(kept.Findings) || got.NotJudged() != kept.NotJudged() {
		t.Errorf("rows %v, findings %d want %d, not judged %d want %d: %v", said, len(got.Findings), len(kept.Findings), got.NotJudged(), kept.NotJudged(), got.NotChecked)
	}
}

// TestAnOwnFileIsComparedThoughNoByteChanges: an own file is compared once,
// also where the placed bytes are the release's, and with no own file the
// plugin is not asked. Planted failure: compare is skipped for equal bytes,
// and what the plugin could not read is never said.
func TestAnOwnFileIsComparedThoughNoByteChanges(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, own string
		calls     int
	}{{"an own file the built file doesn't show", "d on\n", 1}, {"no own file", "", 0}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			got, _, err := placedProject{own: tc.own, have: presetKeys, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
					return builtConf(presetKeys), nil
				}
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					calls++
					return plugin.CompareResponse{Unread: []plugin.Unread{{File: ownAt, Why: "a line it can't read"}}}, nil
				}
				return p
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			unread := 0
			for _, f := range got.Findings {
				if f.File == ownAt {
					unread++
				}
			}
			if calls != tc.calls || unread != tc.calls {
				t.Errorf("%d calls and %d findings, want %d: %q", calls, unread, tc.calls, placedSaid(got))
			}
		})
	}
}

// TestCompareIsAskedWithTheRuleBehindEachEntry: compare's request holds, for
// each package, the entries a build is given, each with the rule it stands for.
// Risk: the step from the build's entries to compare drops the rule, and a
// plugin names no rule it can't hold.
func TestCompareIsAskedWithTheRuleBehindEachEntry(t *testing.T) {
	t.Parallel()
	var asked []string
	// the release's two bound rules are of the project's part and on standin
	bound := strings.NewReplacer(`"golangci-lint"`, `"standin"`, `"std.errors.`, `"go.errors.`).Replace
	_, _, err := placedProject{own: "d on\n", bundle: bound, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			for _, pkg := range in.Packages {
				for _, e := range pkg.Entries {
					asked = append(asked, fmt.Sprint(e.Key, " ", e.Rules))
				}
			}
			return plugin.CompareResponse{}, nil
		}
		return p
	}}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"errorlint [go.errors.4]", "wrapcheck [go.errors.1]"}; !slices.Equal(asked, want) {
		t.Errorf("compare was asked with the entries %q, want %q", asked, want)
	}
}

// TestCheckSaysOneRowOfAPlacedToolWhosePluginDoesNotOpen: the row that says the plugin's tool was not checked is the
// only one of the tool.
//
// Risk: one tool not checked is counted as two.
func TestCheckSaysOneRowOfAPlacedToolWhosePluginDoesNotOpen(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{bundle: boundStandin(t), install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		pl := reads(w, root)
		pl.OpenErr = port.ErrNotApproved
		return pl
	}}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, n := range got.NotChecked {
		if n.Tool == "standin" {
			rows = append(rows, n.Msg)
		}
	}
	if len(rows) != 1 || !strings.Contains(rows[0], "could not be opened") || got.Word() != model.NotReady {
		t.Errorf("word %v, rows of standin = %q; want one, and not ready", got.Word(), rows)
	}
}
