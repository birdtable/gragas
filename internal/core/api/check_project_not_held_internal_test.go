package coreapi

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TabledManifest is the manifest of a plugin of tool, as a release ships it,
// whose run line is tabled's and whose module is the word module.
func TabledManifest(tool string) string {
	return `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "1.0.0", "tool": "` + tool + `", "tool_versions": ">=1.0.0 <3.0.0", ` +
		`"targets": ["source"], "provides": ["entries"], "delivery": "place", "extends": false, "place": ["standin.conf"], ` +
		`"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "config": {"files": ["b.json"]}, "config_loads_code": false, "warning": false, ` +
		`"resolve_from": "node_modules", "locate": {"manifest": "package.json", "name": "/name", "version": "/version"}, "wiring": {"run_line": "` + *tabled().Wiring.RunLine + `"}, ` +
		`"programs": [{"id": "` + tool + `", "path": "bin/` + tool + `", "version_argv": ["--version"], "versions": ">=1.0.0 <3.0.0"}], "wasm": "` +
		digest.Prefixed([]byte("module")) + "\"}\n"
}

// TestTheLineOfAToolNotInPlayIsHeldWhereCIStartsIt: a tool with no rule in play
// is asked for the copy its line runs where a CI file is sure to start it, in a
// safe step, an unsafe one or a script, and not where none does. One in play is
// not asked here, since it is said wherever its line stands.
//
// Risk: a step left behind starts a file nothing held. Planted: starts not set
// in judge loses the steps, and not set in behind loses the script.
func TestTheLineOfAToolNotInPlayIsHeldWhereCIStartsIt(t *testing.T) {
	t.Parallel()
	unplayed := func(c *ciTools) { c.inPlay = nil }
	for name, c := range map[string]struct {
		files  map[string]string
		change func(*ciTools)
		want   int
	}{
		"a safe step":    {map[string]string{tabledFlow: safeCI}, unplayed, 1},
		"an unsafe step": {map[string]string{tabledFlow: safeTop + unsafeJob}, unplayed, 1},
		"a script": {map[string]string{tabledFlow: strings.Replace(safeCI, lineStep, "      - run: sh x.sh\n", 1),
			"x.sh": tabledLine + "\n"}, unplayed, 1},
		"no line": {map[string]string{tabledFlow: strings.Replace(safeCI, lineStep, "", 1)}, unplayed, 0},
		"in play": {map[string]string{tabledFlow: safeCI}, func(*ciTools) {}, 0},
	} {
		got := checkTabled(t, c.files, func(tools *ciTools) {
			c.change(tools)
			tools.notHeldRuns = func(asked []string) []model.GateFinding {
				if !slices.Equal(asked, []string{"lint"}) {
					t.Errorf("%s: asked for %v, want lint", name, asked)
				}
				return []model.GateFinding{gateFinding(model.GateReleaseNotHeld, "tool lint", "lock.json", 0, "not held", "hold it")}
			}
		})
		n := 0
		for _, f := range got.Findings {
			if f.Kind == model.GateReleaseNotHeld {
				n++
			}
		}
		if n != c.want {
			t.Errorf("%s: %d findings that the release was not held, want %d: %+v", name, n, c.want, got.Findings)
		}
	}
}

// TestTheLineOfAToolOfOtherPartsIsHeldWhereCIStartsIt: a tool of other parts than
// the project's is asked for the copy its line runs where a CI file starts it, by
// the line the release ships where no plugin of it is opened, and where that line
// is not known. An opened one is asked for once, by its own line. No line in CI
// asks for nothing, and a CI file that could not be asked is a row.
//
// Risk: a project without the tool's language starts a file nothing held, and the
// plugin that would say so is not there. Planted: ofOthers taken out of check
// loses those with no plugin; an opened one not passed over is asked for twice, and
// passed over whatever its line loses the one with no table; the shipped manifests not read lose those with no plugin; the
// refused ones passed over lose theirs; the unsafe places not counted lose the
// steps not judged; the whys dropped lose the rows; and an opened one whose line
// is not filled passed over loses its own.
func TestTheLineOfAToolOfOtherPartsIsHeldWhereCIStartsIt(t *testing.T) {
	t.Parallel()
	ships := func(string) ([]plugin.Tool, []error) { return []plugin.Tool{tabled()}, nil }
	none := func(string) ([]plugin.Tool, []error) { return nil, nil }
	refused := func(string) ([]plugin.Tool, []error) { return nil, []error{errors.New("not read")} }
	noLine := strings.Replace(safeCI, lineStep, "", 1)
	for name, c := range map[string]struct {
		files      map[string]string
		opened     bool
		shipped    func(string) ([]plugin.Tool, []error)
		change     func(*ciTools)
		want, rows int
	}{
		"opened": {files: map[string]string{tabledFlow: safeCI}, opened: true, shipped: ships, want: 1},
		"opened, its own line takes no table": {files: map[string]string{tabledFlow: safeCI}, opened: true, shipped: ships, want: 1,
			change: func(c *ciTools) { c.manifests = map[string]plugin.Tool{"lint": {Tool: "lint"}} }},
		"no plugin":           {files: map[string]string{tabledFlow: safeCI}, shipped: ships, want: 1},
		"no plugin, unsafe":   {files: map[string]string{tabledFlow: safeTop + unsafeJob}, shipped: ships, want: 1},
		"steps not judged":    {files: map[string]string{tabledFlow: "jobs: [\n# " + tabledLine + "\n"}, shipped: ships, want: 1},
		"a manifest not read": {files: map[string]string{tabledFlow: noLine}, shipped: refused, want: 1},
		"no line":             {files: map[string]string{tabledFlow: noLine}, shipped: ships},
		"opened and no line":  {files: map[string]string{tabledFlow: noLine}, opened: true, shipped: ships},
		"nothing ships":       {files: map[string]string{tabledFlow: safeCI}, shipped: none},
		"another kind of CI":  {files: map[string]string{otherCI: tabledLine + "\n"}, shipped: ships, rows: 1},
		"a line not filled": {files: map[string]string{tabledFlow: noLine}, shipped: ships, rows: 1,
			change: func(c *ciTools) { c.words = runWords{} }},
		"opened, a line not filled": {files: map[string]string{tabledFlow: safeCI}, opened: true, shipped: ships, rows: 1,
			change: func(c *ciTools) { c.words, c.book.Rules = runWords{}, nil }},
	} {
		got := checkTabled(t, c.files, func(tools *ciTools) {
			tools.others, tools.shipped = map[string]bool{"lint": true, "other": false}, c.shipped
			tools.inPlay = nil // as askedOf leaves it
			if !c.opened {
				tools.manifests = nil
			}
			if c.change != nil {
				c.change(tools)
			}
			tools.notHeldRuns = func(asked []string) []model.GateFinding {
				if !slices.Equal(asked, []string{"lint"}) {
					t.Errorf("%s: asked for %v, want lint", name, asked)
				}
				return []model.GateFinding{gateFinding(model.GateReleaseNotHeld, "tool lint", "lock.json", 0, "not held", "hold it")}
			}
		})
		n := 0
		for _, f := range got.Findings {
			if f.Kind == model.GateReleaseNotHeld {
				n++
			}
		}
		if n != c.want || len(got.NotChecked) != c.rows {
			t.Errorf("%s: %d findings that the release was not held and %d rows, want %d and %d: %+v", name, n, len(got.NotChecked), c.want, c.rows, got)
		}
	}
}

// TestTheShippedLineIsReadFromTheReleasesList: the line of a tool whose plugin
// was not opened is the one the release ships, held to its list; a manifest that
// has not its listed digest is a finding, and one of another tool says nothing.
// Where the release ships more versions of the plugin, the one with the line is
// found wherever it stands among them.
//
// Risk: a plugin that does not open, or a changed manifest, hides the line CI
// runs. Planted: refused dropped in notHeldRuns loses the changed manifest; the
// first version alone read, or the last, loses the line between two.
func TestTheShippedLineIsReadFromTheReleasesList(t *testing.T) {
	t.Parallel()
	const at = "plugins/lint/1.0.0/"
	manifest := TabledManifest("lint")
	lineless := strings.Replace(manifest, `"wiring": {"run_line": "`+*tabled().Wiring.RunLine+`"}, `, "", 1)
	for name, c := range map[string]struct {
		tool, listed, says string
		others             []string // versions shipped besides, with no line
	}{
		"the line":                              {"lint", manifest, "no approved plugin of it was opened", nil},
		"the line between two versions without": {"lint", manifest, "no approved plugin of it was opened", []string{"0.9.0", "2.0.0"}},
		"a changed manifest":                    {"lint", manifest + "\n", "its line is not known", nil},
		"another tool":                          {"other", manifest, "", nil},
	} {
		w := porttest.NewWorld(t)
		files := map[string]string{at + "plugin.json": manifest, at + "plugin.wasm": "module"}
		var held release.Fetched
		held.List.Files = []release.Entry{
			{Path: at + "plugin.json", Digest: digest.Hex([]byte(c.listed))},
			{Path: at + "plugin.wasm", Digest: digest.Hex([]byte("module"))},
		}
		for _, version := range c.others {
			own, dir := strings.Replace(lineless, `"version": "1.0.0"`, `"version": "`+version+`"`, 1), "plugins/lint/"+version+"/"
			files[dir+"plugin.json"], files[dir+"plugin.wasm"] = own, "module"
			held.List.Files = append(held.List.Files,
				release.Entry{Path: dir + "plugin.json", Digest: digest.Hex([]byte(own))},
				release.Entry{Path: dir + "plugin.wasm", Digest: digest.Hex([]byte("module"))})
		}
		held.Root = w.Seed("released", files)
		slices.SortFunc(held.List.Files, func(a, b release.Entry) int { return strings.Compare(a.Path, b.Path) })
		by := installedRead{
			release: releaseAt{tree: w.Ports().Tree, root: held.Root, held: &held},
			pin:     "1.0.0", lock: &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "example", Version: "1.0.0"}}}, at: "lock.json",
			opened: map[string]plugin.Tool{},
		}
		got := by.notHeldRuns([]string{c.tool})
		if c.says == "" {
			if len(got) != 0 {
				t.Errorf("%s: %+v, want nothing said", name, got)
			}
			continue
		}
		if len(got) != 1 || !strings.Contains(got[0].Msg, c.says) || !got[0].Fails() {
			t.Errorf("%s: %+v, want one finding saying %q, which fails", name, got, c.says)
		}
	}
}
