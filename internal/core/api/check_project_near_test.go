package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// indexed is a history whose work tree tracks the files named.
type indexed struct {
	port.History
	paths []string
}

func (h indexed) Files(context.Context, model.Root, string) (out []model.Entry, err error) {
	for _, p := range h.paths {
		out = append(out, model.Entry{Path: p})
	}
	return out, nil
}

// TestCheckNamesAConfigItDoesNotRead: a tracked config of a placed tool in a
// folder that is no package's is named as not read, by the release's own names
// and by the readers'; one at the root, in a package's folder or below .gragas
// is not. A name with a folder is matched whole. The row counts a must rule the
// root's config was not compared for, and not one that was judged and held.
// Planted failure: check names none, or every config it finds, or counts every
// must rule of the tool.
func TestCheckNamesAConfigItDoesNotRead(t *testing.T) {
	t.Parallel()
	for name, compared := range map[string]bool{"a rule judged and held": true, "a rule nothing judged": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkNamesAConfigItDoesNotRead(t, compared)
		})
	}
}

func checkNamesAConfigItDoesNotRead(t *testing.T, compared bool) {
	t.Helper()
	var install func(*porttest.World, model.Root) *porttest.StandinPlugin
	if !compared {
		install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := readsPlaced(w, root)
			p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				if len(in.Config) == 0 {
					return plugin.EntriesResponse{}, nil
				}
				return plugin.EntriesResponse{}, errors.New("no entries")
			}
			return p
		}
	}
	got, _, err := placedProject{
		install:  install,
		bundle:   boundStandin(t),
		manifest: []string{`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml", ".markdownlint.jsonc", ".github/standin.yml", ".github/only.yml"]}, `},
		files: map[string]string{
			"cmd/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
			"sub/.gragas/pin.json":      nestedPin,
		},
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
			a.Files.Manifest = ".gragas/manifest.json"
			a.Readers = coreapi.Readers{Rows: []coreapi.Reader{{Tool: "standin", Kind: "entries", Files: []string{"standin.config.js", "eslint.config.js"}}}}
			a.OpenHistory = func() (port.History, error) {
				return indexed{paths: []string{
					"cmd/.gragas/manifest.json", "standin.yml", "cmd/standin.config.js", ".gragas/x/standin.yml", "docs/other.yml",
					"docs/standin.yml", "src/legacy/standin.config.js",
					"docs/.markdownlint.jsonc", "src/legacy/eslint.config.js",
					"sub/.gragas/pin.json", "sub/standin.yml",
					".github/standin.yml", "tools/.github/standin.yml",
					".github/only.yml", "tools/.github/only.yml",
				}}, nil
			}
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, n := range got.NotChecked {
		if strings.HasPrefix(n.Msg, "configs of standin were not read in ") {
			rows = append(rows, n.Msg)
			if strings.HasSuffix(n.Msg, "; not judged: go.errors.9") == compared || slices.Contains(got.Unread, "go.errors.9") == compared {
				t.Errorf("the row counts %v: %q", got.Unread, n.Msg)
			}
			if n.Tool != "" {
				t.Error("the row names a tool")
			}
		}
	}
	const want = "configs of standin were not read in docs, src/legacy, tools: check reads them at the root and in the packages' folders. " +
		"To have one read, add .gragas/manifest.json in its folder, with the parts of that folder, and git add it"
	if len(rows) != 1 || !strings.HasPrefix(rows[0], want) {
		t.Errorf("rows %q; all %+v", rows, got.NotChecked)
	}
}

// TestAStrayConfigCostsTheOwnLinesNoCount: the count covers the root's and the
// packages' configs, so a config elsewhere has its row and takes no number.
//
// Risk: one config in a test folder leaves a project uncounted for good.
func TestAStrayConfigCostsTheOwnLinesNoCount(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{
		own:      "d on\n",
		manifest: ownConfig(),
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
			a.OpenHistory = func() (port.History, error) { return indexed{paths: []string{"docs/standin.yml"}}, nil }
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if !got.OwnCounted || !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
		return strings.HasPrefix(n.Msg, "configs of standin were not read in docs:")
	}) {
		t.Errorf("counted %v; want the row and a count; rows %+v", got.OwnCounted, got.NotChecked)
	}
}

// TestTheConfigsNotReadPastTheLimitAreCounted: the row of a tool names twenty
// folders, each once, and counts the rest. Planted failure: every folder named,
// however many a repository holds.
func TestTheConfigsNotReadPastTheLimitAreCounted(t *testing.T) {
	t.Parallel()
	var paths, folders []string
	for i := range 23 {
		d := "d" + strconv.Itoa(i)
		paths, folders = append(paths, d+"/standin.yml", d+"/standin.yml"), append(folders, d)
	}
	got, _, err := placedProject{
		own:      "d on\n",
		manifest: ownConfig(),
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
			a.OpenHistory = func() (port.History, error) { return indexed{paths: paths}, nil }
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	rows := rowSaying(got, "were not read in ")
	want := "configs of standin were not read in " + strings.Join(folders[:20], ", ") + " and 3 more folders: "
	if len(rows) != 1 || !strings.HasPrefix(rows[0].Msg, want) {
		t.Errorf("rows %+v", rows)
	}
}

// TestTheStepOfTheConfigNotReadRowIsTrue: a project whose config and packages
// lie in explorer/ does what the row says, and then the config is read with the
// packages of that folder and the row is gone. Where the packages are not
// installed, the row says to install them in that folder.
// Planted failures: a step that does not get the config read, and a row that
// says to install and not where.
func TestTheStepOfTheConfigNotReadRowIsTrue(t *testing.T) {
	t.Parallel()
	// lacking makes standin a tool that loads packages; the sandbox links a
	// folder of them only where the project has one
	var linked []string
	sandbox := linksSeen{&scriptedSandbox{level: model.Sandboxed}, &linked}
	files := map[string]string{"explorer/standin.yml": "a on\n", "explorer/node_modules/a/i.js": "x"}
	got, asked, _ := folderProject{files: files, lacking: sandbox}.check(t)
	rows := rowSaying(got, "configs of standin were not read in ")
	if len(rows) != 1 || len(asked) != 0 {
		t.Fatalf("asked %d; rows %+v; all %+v", len(asked), rows, got.NotChecked)
	}
	_, after, _ := strings.Cut(rows[0].Msg, " were not read in ")
	folder, _, _ := strings.Cut(after, ":")
	_, after, _ = strings.Cut(rows[0].Msg, "add ")
	manifest, _, _ := strings.Cut(after, " in its folder")
	files[folder+"/"+manifest] = jsonLine("format: 1\nparts: [go]\n")

	linked = nil
	got, asked, _ = folderProject{files: files, lacking: sandbox}.check(t)
	if len(asked) != 1 || !strings.HasPrefix(asked[0].said(), "explorer/standin.yml ") || !slices.ContainsFunc(linked, func(d string) bool { return strings.Contains(d, "explorer") }) ||
		len(rowSaying(got, "were not read in ")) != 0 || len(rowSaying(got, "in explorer/node_modules")) != 0 {
		t.Errorf("asked %+v, linked %v; rows %+v", asked, linked, got.NotChecked)
	}

	delete(files, "explorer/node_modules/a/i.js")
	got, _, _ = folderProject{files: files, lacking: notLinkedIn{&scriptedSandbox{level: model.Sandboxed}, "explorer"}}.check(t)
	rows = rowSaying(got, `"explorer/node_modules"`)
	if len(rows) == 0 {
		t.Fatalf("all %+v", got.NotChecked)
	}
	for _, r := range rows {
		if !strings.Contains(r.Msg, "; install the project's packages in explorer;") || strings.Count(r.Msg, "install the project's packages") != 1 {
			t.Errorf("row %q", r.Msg)
		}
	}
	got, _, _ = folderProject{files: files, lacking: unlinked{&scriptedSandbox{level: model.Sandboxed}}}.check(t)
	placed := rowSaying(got, `".gragas/presets/standin/node_modules"`)
	if len(placed) == 0 {
		t.Errorf("no row of the placed file: %+v", got.NotChecked)
	}
	for _, r := range placed {
		if strings.Contains(r.Msg, "packages in ") {
			t.Errorf("the row of a placed file says to install in gragas's folder: %q", r.Msg)
		}
	}
}

// linksSeen is a sandbox that keeps each folder it is asked to link.
type linksSeen struct {
	*scriptedSandbox
	dirs *[]string
}

func (l linksSeen) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	*l.dirs = append(*l.dirs, p.Resolve.Dir)
	return l.scriptedSandbox.Prepare(ctx, p)
}

// TestAUnitWithNoConfigLeavesItsRuleOpen: of two units, the one with no config
// keeps the rule not held, whatever the other's holds. The control has a config
// that governs both.
// Planted failure: a rule held in one unit counted as held in the project.
func TestAUnitWithNoConfigLeavesItsRuleOpen(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		config string
		held   int
		open   []string
	}{
		"a config in one of the two": {"packages/a/a.json", 0, []string{"go.errors.1: its tool config does not hold it"}},
		"a config over both":         {"a.json", 1, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{c.config: "{}\n", "packages/a/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n")}
			w, l, a := releaseWorldOf(t, testedIdentity("0.1.0"), "2.5.0", "v1.0.0", files)
			l.Folder = ""
			a.OpenHistory = tracked(t, w, l, files).OpenHistory
			a.Files.Manifest = ".gragas/manifest.json"
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				if len(in.Config) == 0 {
					return plugin.EntriesResponse{}, nil
				}
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			wantHolds(t, got, c.held, c.open...)
		})
	}
}
