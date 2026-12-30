package coreapi_test

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const unservedSays = "standin is not served yet for a project in a folder of its repository, as svc is"

// asksLine is the plugin of standin in root, its build asking for a line.
func asksLine(w *porttest.World, root model.Root) {
	p := joins(w, root)
	build := p.OnBuild
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		got, err := build(in)
		got.Lines = []plugin.AddLine{{File: "app.cfg", At: "/extends", Form: plugin.LineFormString, Target: "./" + placedAt}}
		return got, err
	}
}

// blind is a tree that cannot look for the repository around a folder.
type blind struct{ port.Tree }

func (blind) Locate(string, string) (model.Root, error) { return "", fs.ErrPermission }

// TestInitInAFolderRefusesAToolThatAsksForALine. Risk: init sets up a project in
// a folder as if it lay at the root, and prints a line check does not agree with.
func TestInitInAFolderRefusesAToolThatAsksForALine(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		dir          string
		lines, blind bool
		word         model.Word
		says         string
	}{
		"in a folder":          {"/repo/svc", true, false, model.NotReady, unservedSays},
		"at the root":          {"/repo", true, false, model.Done, ""},
		"no line, in a folder": {"/repo/svc", false, false, model.Done, ""},
		"could not look":       {"/repo/svc", true, true, model.NotReady, "cannot be told"},
	} {
		tree := placingRelease(t)
		shipsPlugin(t, tree, "standin", places, mergesOwn()...)
		w, _, f := projectInitWorldOf(t, tree, "")
		root := w.Seed("/repo", map[string]string{".git": "gitdir: elsewhere\n"})
		if c.dir != "/repo" {
			root = w.Seed(c.dir, nil)
		}
		if c.lines {
			asksLine(w, root)
		} else {
			joins(w, root)
		}
		servedBy(w, root, "other", "1.0.0", "other")
		approvesShipped(w, tree)
		f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
		p := w.Ports()
		if c.blind {
			p.Tree = blind{p.Tree}
		}
		ch, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: "c", Who: "w"}, "run-1", "v0.0.0-test")
		if err != nil {
			t.Fatal(err)
		}
		out := ch.Apply(t.Context(), "")
		said := ""
		if out.Refusal != nil {
			said = out.Refusal.Observed()
		}
		// the way out of a folder, which never says to take a .gragas away
		if c.says == unservedSays {
			if next := out.Refusal.Hint(); !strings.Contains(next, "run gragas init at the repository's root") ||
				!strings.Contains(next, "not carried over") || strings.Contains(next, "remove") {
				t.Errorf("%s: next = %q", name, next)
			}
		}
		_, pinned := w.File(root, ".gragas/pin.json")
		if out.Word != c.word || !strings.Contains(fmt.Sprint(said, out.Cause), c.says) || pinned != (c.word == model.Done) {
			t.Errorf("%s: %s, %q %q, pin written %v", name, out.Word, said, out.Cause, pinned)
		}
		left := ch.OneWayIn(model.ProjectWiring{Lines: []model.WiringLine{{Tool: "lint-a", Kind: model.WiringSetting}}}).Lines
		if unserved := c.says == unservedSays; ch.NothingToAdd() != unserved || (len(left) == 0) != unserved || left == nil {
			t.Errorf("%s: nothing to add %v, lines %v", name, ch.NothingToAdd(), left)
		}
	}
}

// inSvc moves the project at upRepo into svc/ of its repository.
func inSvc(t *testing.T, w *porttest.World) {
	t.Helper()
	repo, err := w.Ports().Tree.FS(rootOf(t, w))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{".git": "gitdir: elsewhere\n"}
	err = fs.WalkDir(repo, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == ".git" {
			return err
		}
		data, err := fs.ReadFile(repo, p)
		files["svc/"+p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.Seed(upRepo, files)
}

// TestUpgradeInAFolderRefusesAToolThatAsksForALine. Risk: upgrade writes what a
// project in a folder cannot load.
func TestUpgradeInAFolderRefusesAToolThatAsksForALine(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.1.0": placedText}, spoil: mergesOwn()}
	w := upWorld(t, u)
	inSvc(t, w)
	asksLine(w, rootOf(t, w))
	approvesShipped(w, u.release(t, "1.1.0"))
	_, refusal, err := coreapi.Upgrade(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
		coreapi.UpgradeAsk{Start: upRepo + "/svc", PinFile: pinFile, Project: u.asked(w)})
	said := ""
	if refusal != nil {
		said = refusal.Observed()
	} else if err != nil {
		said = err.Error()
	}
	if !strings.Contains(said, unservedSays) {
		t.Errorf("upgrade says %q", said)
	}
}

// TestPresetInAFolderSaysTheToolIsNotServed. Risk: preset places a file in a
// folder, or ends on a crash.
func TestPresetInAFolderSaysTheToolIsNotServed(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn(), bare: true}
	u.files = map[string]string{upLock: presetHolds(t, u, "")}
	w, root, _, change := presetIn(t, u, "svc")
	inSvc(t, w)
	asksLine(w, root)
	said := ""
	ch, err := change()
	if stop, ok := errors.AsType[*model.PresetStop](err); ok {
		said = stop.Why
	} else if err != nil {
		said = err.Error()
	} else if out := ch.Apply(t.Context(), ""); out.Refusal != nil {
		said = out.Refusal.Observed()
	}
	if !strings.Contains(said, unservedSays) {
		t.Errorf("preset says %q", said)
	}
}

// TestCheckInAFolderSaysAToolThatAsksForALineIsNotServed. Risk: check ends
// ready for a project that was set up at a root and lies in a folder.
func TestCheckInAFolderSaysAToolThatAsksForALineIsNotServed(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{folder: "svc", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		build := p.OnBuild
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			got, err := build(in)
			got.Lines = []plugin.AddLine{{File: "app.cfg", At: "/extends", Form: plugin.LineFormString, Target: "./" + placedAt}}
			return got, err
		}
		return p
	}}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, unservedSays) {
			found++
		}
	}
	if found != 1 {
		t.Errorf("check finds %+v, rows %+v", got.Findings, got.NotChecked)
	}
	// a tool that asks for no line: no such finding, and one row
	got, _, err = placedProject{folder: "svc"}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	finding := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, unservedSays) })
	rows := 0
	for _, r := range got.NotChecked {
		if strings.Contains(r.Msg, "nobody has shown yet") {
			rows++
		}
	}
	if finding || rows != 1 {
		t.Errorf("no line: check finds %+v, rows %+v", got.Findings, got.NotChecked)
	}
}

// TestCheckInAFolderServesAToolTheReadersFileNames. Risk: check asks a build in
// other folders than init did, or keeps refusing a tool that is served.
func TestCheckInAFolderServesAToolTheReadersFileNames(t *testing.T) {
	t.Parallel()
	for from, want := range map[string]string{"project": "", "repository": "svc"} {
		t.Run(from, func(t *testing.T) {
			t.Parallel()
			asked := []string{}
			got, _, err := placedProject{
				folder: "svc",
				wrap:   func(_ *port.Ports, a *coreapi.ProjectAsk) { a.Readers.Folders = map[string]string{"standin": from} },
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := reads(w, root)
					build := p.OnBuild
					p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
						asked = append(asked, in.Packages[0].Folder)
						got, err := build(in)
						got.Lines = []plugin.AddLine{{File: "app.cfg", At: "/extends", Form: plugin.LineFormString, Target: "./" + placedAt}}
						return got, err
					}
					return p
				},
			}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			if len(asked) == 0 || slices.ContainsFunc(asked, func(f string) bool { return f != want }) {
				t.Errorf("the build was asked in %q, want %q", asked, want)
			}
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "is not served yet") {
					t.Errorf("check refuses: %s", f.Msg)
				}
			}
		})
	}
}
