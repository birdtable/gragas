package coreapi_test

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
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
	preset string // the file the release places, "" for presetKeys
	own    string // the project's own settings, "" for none
	have   string // the placed file the project has, "" for the one that is right
	gone   bool   // the project has no placed file
	held   string // the text whose digest the lock holds for it, "" for have's
	bare   bool   // the lock holds no placed file

	files     map[string]string // laid over the project's own
	unshipped bool              // the release ships no file where its plugin says it places one
	folderPin bool              // the pin names a folder of rules, and there is no lock
	noMerge   bool              // the release's plugin merges nothing
	twoOf     bool              // the release's plugin serves the target config beside source
	install   func(w *porttest.World, root model.Root) *porttest.StandinPlugin
	release   map[string]string // laid over the release's own files
	wrap      func(p *port.Ports, a *coreapi.ProjectAsk)
	manifest  []string            // changes to the release's manifest, as shipsPlugin takes them
	links     map[string]string   // links of the project, by path, to their targets
	bundle    func(string) string // changes the release's rulebook file
	tags      string              // the pin's tags after part:go, each with its comma
}

// check runs gragas check in the project.
func (c placedProject) check(t *testing.T) (model.ProjectCheck, *porttest.StandinPlugin, error) {
	t.Helper()
	files := map[string]string{"a.json": "{}\n", ".git": "gitdir: elsewhere\n"}
	if c.own != "" {
		files[ownAt] = c.own
	}
	have := c.have
	if have == "" {
		have = presetKeys + c.own
	}
	if !c.gone {
		files[placedAt] = have
	}
	maps.Copy(files, c.files)
	w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", files)
	readStandIns(w.World)
	w.SeedAssets(realContractSchemas(t))
	w.Seed(releasesCache, nil)
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	install := c.install
	if install == nil {
		install = reads
	}
	w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
	w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
	pl := install(w.World, l.Root)
	if c.folderPin {
		got, err := checkIn(t, w, l, a)
		return got, pl, err
	}

	tree := releaseBook(testedAt("0.1.0"), "k")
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
	shipsPlugin(t, tree, "standin", places, spoil...)
	tree["presets/standin/standin.conf"] = cmp.Or(c.preset, presetKeys)
	if c.unshipped {
		delete(tree, "presets/standin/standin.conf")
	}
	maps.Copy(tree, c.release)
	w.SeedRelease(bookFrom, "v1.0.0", tree)
	sum := porttest.TreeSum(tree)
	copied, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v1.0.0")
	if err == nil {
		sum, err = w.Ports().Remote.Sum(t.Context(), copied)
	}
	if err != nil {
		t.Fatal(err)
	}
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
	files[".gragas/lock.json"] = lock
	files[".gragas/pin.json"] = `{"content_hash":"` + sum + `","format":1,"rulebook":"example","source":"` + bookFrom + `","tags":["part:go"` + c.tags + `],"version":"1.0.0"}` + "\n"
	w.Seed(string(l.Root), files)
	for at, target := range c.links {
		w.Link(l.Root, at, target)
	}
	ports := w.Ports()
	if c.wrap != nil {
		c.wrap(&ports, &a)
	}
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(l.Root), ".gragas/pin.json", a)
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
	p := joins(w, root)
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "standin", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	at := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		at = at.Add(time.Second) // a read's run is named by its instant
		w.Instant(at)
		return plugin.PlanResponse{Final: true}, nil
	}
	p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: entriesIn(*in.Config[0].Data.Text)}, nil
	}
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
			got, _, err := (placedProject{manifest: c.manifest}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := 0
			for _, n := range got.NotChecked {
				if n.Msg == row {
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
		if strings.Contains(n.Msg, "presets/") || strings.Contains(n.Msg, "placed") || strings.Contains(n.Msg, "its config") {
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
// file. What cannot be read is a row that ends no run.
// Risk: a rule of the tool off in the file it reads, and a check that is green.
func TestCheckHoldsAPlacedFileToTheReleaseAndTheProjectsOwnSettings(t *testing.T) {
	t.Parallel()
	const differs = "installed-file-differs " + placedAt + ": the placed file " + placedAt
	const again = " | type gragas preset to place it again"
	const stale = "placed-file-out-of-date " + placedAt + ": the placed file " + placedAt + " is out of date: "
	for name, c := range map[string]struct {
		in    placedProject
		want  []string // what the one line said holds, none for no line
		calls int      // merges asked of the plugin
	}{
		"as placed, with no settings":        {},
		"as placed, with settings":           {in: placedProject{own: "d on\n"}, calls: 1},
		"as placed, with other line ends":    {in: placedProject{have: strings.ReplaceAll(presetKeys, "\n", "\r\n"), held: presetKeys}},
		"settings changed since":             {in: placedProject{own: "d on\n", have: presetKeys + "e on\n"}, calls: 1, want: []string{stale, "the merge writes another: ", "line 4", again}},
		"settings written since":             {in: placedProject{own: "d on\n", have: presetKeys}, calls: 1, want: []string{stale, "the merge writes another: ", again}},
		"settings taken away since":          {in: placedProject{have: presetKeys + "d on\n"}, want: []string{stale, "release 1.0.0 writes another: ", again}},
		"edited":                             {in: placedProject{have: "a off\n", held: presetKeys}, want: []string{differs, "move it away, then type gragas preset"}},
		"edited, and the settings changed":   {in: placedProject{own: "d on\n", have: "a off\n", held: presetKeys}, calls: 1, want: []string{differs, "move it away, then type gragas preset"}},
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
		"the release does not ship the file":          {in: placedProject{own: "d on\n", unshipped: true}, want: []string{"not checked : the placed files were not held to release 1.0.0: ", "presets/standin/standin.conf"}},
		"settings no plugin is there to merge": {in: placedProject{own: "d on\n", install: func(*porttest.World, model.Root) *porttest.StandinPlugin { return nil }},
			want: []string{"not checked : the files placed for standin were not held to the project's own settings: no plugin is installed for standin", "gragas upgrade"}},
		"settings the plugin refuses": {in: placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnMerge = func(plugin.MergeRequest) (plugin.MergeResponse, error) {
				return plugin.MergeResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "a would be off\x1b[2J"}
			}
			return p
		}}, calls: 1, want: []string{"installed-file-differs " + ownAt, `a would be off\x1b[2J`}},
		"a file no plugin merges": {in: placedProject{files: map[string]string{unheldFile: "x\n"}},
			want: []string{"not checked : gragas reads nothing of " + unheldFile, "merges project.json into standin.conf, and no other file"}},
		"settings of a tool whose plugin has no merge": {in: placedProject{noMerge: true, files: map[string]string{ownAt: "d on\n"}},
			want: []string{"not checked : gragas reads nothing of " + ownAt, "the plugin release 1.0.0 ships for standin merges no file of a project's"}},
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
			if pl != nil && mergesOf(pl) != c.calls {
				t.Errorf("the plugin was asked %v, want %d merges", pl.Calls(), c.calls)
			}
		})
	}
}

// mergesOf is how many merges p was asked for.
func mergesOf(p *porttest.StandinPlugin) int {
	n := 0
	for _, op := range p.Calls() {
		if op == plugin.OpMerge {
			n++
		}
	}
	return n
}

// TestCheckListsWhatTheProjectsOwnSettingsAdd: an entry the release does not
// have, on or off, one it has off that is on, and one with other options are
// listed as the project's own, with the options, and are no finding. An entry
// the release has on that the merged file has off or lacks is a finding that
// names the key, though the plugin let the merge through.
// Risk: a rule turned off by a file no one reads, or an exclusion no one sees.
func TestCheckListsWhatTheProjectsOwnSettingsAdd(t *testing.T) {
	t.Parallel()
	drops := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		p.OnMerge = func(plugin.MergeRequest) (plugin.MergeResponse, error) {
			return plugin.MergeResponse{Merged: true, Files: []plugin.MergedFile{{Path: "standin.conf", Text: "a on\nc off\n"}}}, nil
		}
		return p
	}
	for name, c := range map[string]struct {
		own, have string
		install   func(w *porttest.World, root model.Root) *porttest.StandinPlugin
		says      []string // each own entry's line after the file and the tool
		lost      string   // the key a finding names, "" for none
	}{
		"one added":                  {own: "d on\n", says: []string{"d: added"}},
		"one added with its options": {own: "d on {\"z\":1,\"a\":[2]}\n", says: []string{`d: added, options {"a":[2],"z":1}`}},
		"an exclusion":               {own: "exclude:a off {\"paths\":[\"gen/\"]}\n", says: []string{`exclude:a: added, off, options {"paths":["gen/"]}`}},
		"one the release has off":    {own: "c on\n", says: []string{"c: added"}},
		"other options":              {own: "b on {\"max\":5}\n", says: []string{`b: differs from the release's, options {"max":5}`}},
		"the release's own again":    {own: "b on {\"max\":3}\na on\nc off\n"},
		"a control character":        {own: "dESC[2J on\n", says: []string{`d\x1b[2J: added`}},
		"one turned off":             {own: "a off\n", lost: "a"},
		"one left out":               {own: "a on\n", have: "a on\nc off\n", install: drops, lost: "b"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: c.own, have: c.have, install: c.install}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var says []string
			for _, e := range got.Own {
				says = append(says, strings.TrimPrefix(e.Msg, ownAt+": standin "))
				if e.File != ownAt || e.Tool != "standin" {
					t.Errorf("the entry is %+v, want %s of standin", e, ownAt)
				}
			}
			if !slices.Equal(says, c.says) {
				t.Errorf("the project's own are %q, want %q", says, c.says)
			}
			said := placedSaid(got)
			if c.lost == "" && said != "" {
				t.Errorf("check says %s, want nothing of the placed files", said)
			}
			if want := "tool-config " + ownAt + ": " + ownAt + " turns off " + c.lost + " of standin"; c.lost != "" && (!strings.HasPrefix(said, want) || strings.Contains(said, "\n")) {
				t.Errorf("check says %q, want one line that starts %q", said, want)
			}
		})
	}
}

// TestCheckSaysWhenThePlacedEntriesAreNotRead: a plugin that cannot read the
// entries, or reads none, is a row and no finding, and the bytes are held all
// the same; a run this machine can neither hold nor read halts the check.
// Risk: a check that takes no answer for a file with nothing lost.
func TestCheckSaysWhenThePlacedEntriesAreNotRead(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer plugin.EntriesResponse
		err    error
		want   string
		halts  bool
	}{
		"an error":         {err: errors.New("the config is not read"), want: "the config is not read"},
		"no entry":         {want: "the plugin of standin reads none in the release's"},
		"a run not held":   {err: port.ErrNotHeld, halts: true},
		"read (a control)": {answer: plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "a", On: true}}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) { return c.answer, c.err }
				return p
			}}.check(t)
			if errors.Is(err, port.ErrNotHeld) != c.halts || err != nil && !c.halts {
				t.Fatalf("the check ends %v, want a halt: %v", err, c.halts)
			}
			if said := placedSaid(got); !c.halts && (!strings.Contains(said, c.want) || (said == "") != (c.want == "") || strings.Contains(said, "\n")) {
				t.Errorf("check says %q, want one row with %q", said, c.want)
			}
		})
	}
}

// TestCheckNamesALostRuleWhateverElseIsNotRead: a merged file the plugin reads
// no entry in has lost every rule the release's has on, and a rule lost at one
// target the plugin serves is a finding though the entries at the other are not
// read, before it or after it, and though that read halts the check. What was
// not read keeps its row. Risk: a plugin that hides a rule turned off by
// answering nothing, or by failing at another target.
func TestCheckNamesALostRuleWhateverElseIsNotRead(t *testing.T) {
	t.Parallel()
	unread := errors.New("the config is not read")
	failsAt := func(target plugin.Target, err error) func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			if in.Target == target {
				return plugin.EntriesResponse{}, err
			}
			return plugin.EntriesResponse{Entries: entriesIn(*in.Config[0].Data.Text)}, nil
		}
	}
	for name, c := range map[string]struct {
		own     string
		entries func(plugin.EntriesRequest) (plugin.EntriesResponse, error)
		lost    []string
		row     string // what the one row says, "" for none
		halts   bool
	}{
		"the merged file reads as none": {own: "d on\n", lost: []string{"a", "b"}, entries: func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			if text := *in.Config[0].Data.Text; text == presetKeys {
				return plugin.EntriesResponse{Entries: entriesIn(text)}, nil
			}
			return plugin.EntriesResponse{}, nil
		}},
		"the second target not read":        {own: "a off\n", entries: failsAt(plugin.TargetConfig, unread), lost: []string{"a"}, row: unread.Error()},
		"the first target not read":         {own: "a off\n", entries: failsAt(plugin.TargetSource, unread), lost: []string{"a"}, row: unread.Error()},
		"the second target halts the check": {own: "a off\n", entries: failsAt(plugin.TargetConfig, port.ErrNotHeld), lost: []string{"a"}, row: "were not held", halts: true},
		"both read (a control)":             {own: "a off\n", entries: failsAt("", nil), lost: []string{"a"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: c.own, twoOf: true, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.Facts.Targets = []plugin.Target{plugin.TargetSource, plugin.TargetConfig}
				p.OnEntries = c.entries
				return p
			}}.check(t)
			if errors.Is(err, port.ErrNotHeld) != c.halts || err != nil && !c.halts {
				t.Fatalf("the check ends %v, want a halt: %v", err, c.halts)
			}
			var lost, rows []string
			for line := range strings.Lines(placedSaid(got)) {
				if says, ok := strings.CutPrefix(line, "tool-config "+ownAt+": "+ownAt+" turns off "); ok {
					lost = append(lost, strings.Fields(says)[0])
				} else {
					rows = append(rows, line)
				}
			}
			if !slices.Equal(lost, c.lost) {
				t.Errorf("the rules named lost are %q, want %q; check says\n%s", lost, c.lost, placedSaid(got))
			}
			if (len(rows) == 1) != (c.row != "") || len(rows) > 1 || !strings.Contains(strings.Join(rows, ""), c.row) {
				t.Errorf("the rows are %q, want one with %q", rows, c.row)
			}
		})
	}
}

// TestAnOffTheReleaseHasItselfLosesNothing: a key the release's own file has on
// and, for a part of the project, off is still on when the merged file has the
// same two, and is lost when the merged file has an off of its own beside them,
// also one that reads the same as the release's: an entry does not say which
// files it holds for where the plugin gives no options, so equal ones are
// counted. Risk: a finding no project can mend, or one more exclusion taken for
// the release's.
func TestAnOffTheReleaseHasItselfLosesNothing(t *testing.T) {
	t.Parallel()
	off := func(folder string) plugin.Entry {
		return plugin.Entry{Key: "a", Options: canon.Object{"paths": canon.Array{canon.String(folder)}}}
	}
	release := []plugin.Entry{{Key: "a", On: true}, off("gen/"), {Key: "c"}}
	for name, c := range map[string]struct {
		merged []plugin.Entry
		lost   string
		own    []string // what is listed as the project's own
	}{
		"the release's two":                             {merged: release},
		"an off of its own more":                        {merged: append(slices.Clone(release), off("src/")), lost: " turns off a of standin"},
		"the same off twice":                            {merged: append(slices.Clone(release), off("gen/")), lost: " turns off a of standin"},
		"one more of an off the release has nowhere on": {merged: append(slices.Clone(release), plugin.Entry{Key: "c"}), own: []string{ownAt + ": standin c: added, off"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
					if *in.Config[0].Data.Text == presetKeys {
						return plugin.EntriesResponse{Entries: release}, nil
					}
					return plugin.EntriesResponse{Entries: c.merged}, nil
				}
				return p
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if said := placedSaid(got); (said == "") != (c.lost == "") || !strings.Contains(said, c.lost) {
				t.Errorf("check says %q, want %q", said, c.lost)
			}
			var own []string
			for _, e := range got.Own {
				own = append(own, e.Msg)
			}
			if !slices.Equal(own, c.own) {
				t.Errorf("the project's own are %q, want %q", own, c.own)
			}
		})
	}
}

// TestCheckSaysWhatTheProjectMadeWeaker: an entry the release has on that the
// project's own settings leave on with a lower severity, or with a value the
// plugin ranks weaker than the release's, is listed as weaker and ends nothing.
// A value the plugin cannot rank, or ranks tighter, is listed as differing.
// Risk: a rule loosened by a number no one compares.
func TestCheckSaysWhatTheProjectMadeWeaker(t *testing.T) {
	t.Parallel()
	entry := func(severity plugin.Severity, value string) plugin.Entry {
		v, err := canon.Decode([]byte(value))
		if err != nil {
			t.Fatal(err)
		}
		return plugin.Entry{Key: "a", On: true, Severity: &severity, Value: v}
	}
	const release = `{"max":3}`
	for name, c := range map[string]struct {
		was, is plugin.Entry
		word    plugin.Word
		want    model.OwnWord
	}{
		"a lower severity":       {entry(plugin.SeverityError, release), entry(plugin.SeverityInfo, release), plugin.WordSame, model.OwnWeaker},
		"a higher severity":      {entry(plugin.SeverityInfo, release), entry(plugin.SeverityError, release), plugin.WordWeaker, model.OwnDiffers},
		"a value ranked weaker":  {entry(plugin.SeverityError, release), entry(plugin.SeverityError, `{"max":5}`), plugin.WordWeaker, model.OwnWeaker},
		"a value ranked tighter": {entry(plugin.SeverityError, release), entry(plugin.SeverityError, `{"max":2}`), plugin.WordTighter, model.OwnDiffers},
		"a value not ranked":     {entry(plugin.SeverityError, release), entry(plugin.SeverityError, `{"max":5}`), plugin.WordUnknown, model.OwnDiffers},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.Facts.Provides = append(p.Facts.Provides, plugin.OpRank)
				p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
					if strings.Contains(*in.Config[0].Data.Text, "d on") {
						return plugin.EntriesResponse{Entries: []plugin.Entry{c.is}}, nil
					}
					return plugin.EntriesResponse{Entries: []plugin.Entry{c.was}}, nil
				}
				p.OnRank = func(plugin.RankRequest) (plugin.RankResponse, error) {
					return plugin.RankResponse{Words: []plugin.Word{c.word}}, nil
				}
				return p
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Own) != 1 || got.Own[0].Word != c.want {
				t.Fatalf("the project's own are %+v, want one %q", got.Own, c.want)
			}
			if weaker := strings.Contains(got.Own[0].Msg, ": standin a: weaker than release "); weaker != (c.want == model.OwnWeaker) {
				t.Errorf("check says %q", got.Own[0].Msg)
			}
			if said := placedSaid(got); said != "" {
				t.Errorf("check says %s, want nothing of the placed files", said)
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
