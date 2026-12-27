package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// A config's set: the files the plan's read globs match are
// mirrored into the scratch folder, and only those; a manifest's resolve_from
// is linked into it, and a read with one runs at the sandboxed level only.

const scratchDir = "/cache/scratch/run-1"

// closureWorld is auditWorld with a project holding files (all tracked but
// those in untracked), a scratch folder the fake writer can write, the plan
// reading glob and then finishing, and the sandbox reaching level.
func closureWorld(t *testing.T, files map[string]string, untracked []string, glob string, level model.Level) (*porttest.World, coreapi.AuditPlugins, *porttest.StandinPlugin, *scriptedSandbox) {
	t.Helper()
	rounds := 0
	w, a, p := auditWorld(t, someEntry, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		rounds++
		if rounds == 1 {
			return plugin.PlanResponse{Steps: []plugin.Step{{Run: &plugin.Run{Program: "ast-grep", Argv: []string{}}}, {Read: &plugin.Read{Glob: glob}}}}, nil
		}
		return plugin.PlanResponse{Final: true}, nil
	})
	root := w.Seed("/repo", files)
	var tracked []string
	for f := range files {
		if !slices.Contains(untracked, f) {
			tracked = append(tracked, f)
		}
	}
	w.Track(root, tracked...)
	index := map[string]string{}
	for _, f := range tracked {
		index[f] = files[f]
	}
	w.SeedRepo(root, porttest.Repo{Index: index})
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	readsTheProject(p, "tsconfig.json")
	w.Seed(scratchDir, nil)
	w.SeedRead(glob, nil)
	sb := &scriptedSandbox{level: level}
	a.Sandbox, a.Tree, a.Writer = sb, w.Ports().Tree, w.Ports().Writer
	return w, a, p, sb
}

// readsTheProject gives p a manifest that says its plugin reads other files of
// the project beside the config of the names files.
func readsTheProject(p *porttest.StandinPlugin, files ...string) {
	yes := true
	p.Facts.Config = &plugin.ToolConfig{Files: files, Beside: []string{}, Project: &yes}
}

func readConfig(t *testing.T, a coreapi.AuditPlugins, name string) error {
	t.Helper()
	call, _, why := coreapi.PluginAuditEntries(a, nil)("ast-grep")
	if call == nil {
		t.Fatalf("no call: %q", why)
	}
	text := "{}\n"
	_, err := call(context.Background(), plugin.PlanRequest{Config: []plugin.Config{{Path: name, Data: &plugin.Bytes{Text: &text}}}, For: plugin.ForConfig, Target: plugin.TargetSource})
	return err
}

// TestAReadStepNeedsAListOfTheTrackedFiles: where none can be had, or the
// config's folder is a repository of its own, the read is refused and says
// why, and no file is left out without a word.
// Planted: no .git climb (the submodule row red); a history that cannot be
// opened passed over (the two other rows red).
func TestAReadStepNeedsAListOfTheTrackedFiles(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		extra   string // a file beside the config
		history func() (port.History, error)
		want    string
	}{
		{name: "a submodule", extra: "pkg/.git", want: "the folder pkg is a submodule or a repository of its own"},
		{name: "no history", history: func() (port.History, error) { return nil, errors.New("no git") }, want: "the tracked files could not be listed: no git"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"pkg/tsconfig.json": "{}"}
			if c.extra != "" {
				files[c.extra] = "gitdir: elsewhere\n"
			}
			w, a, _, _ := closureWorld(t, files, nil, "*.json", model.Isolated)
			if c.history != nil {
				a.OpenHistory = c.history
			}
			err := readConfig(t, a, "pkg/tsconfig.json")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to say %q", err, c.want)
			}
			if _, err := w.Ports().Tree.Read(model.Root(scratchDir), "tsconfig.json"); err == nil {
				t.Error("a file was mirrored by a refused read")
			}
		})
	}
}

// TestATrackedFileThatWasDeletedIsNotMirrored: the index still lists it, and
// the read goes on without it, as the tool would.
// Planted: its missing file answered as an error (red).
func TestATrackedFileThatWasDeletedIsNotMirrored(t *testing.T) {
	t.Parallel()
	w, a, _, _ := closureWorld(t, map[string]string{"tsconfig.json": "{}"}, nil, "*.json", model.Isolated)
	w.SeedRepo("/repo", porttest.Repo{Index: map[string]string{"gone.json": "{}", "tsconfig.json": "{}"}})
	if err := readConfig(t, a, "tsconfig.json"); err != nil {
		t.Fatalf("read: %v", err)
	}
}

// TestOnlyTheFilesAReadGlobMatchesAreMirrored: a tsconfig that extends a
// sibling reaches it at its path from the root, the .env beside it, which no glob names, stays in the
// project, and so does a file the history does not hold.
// Planted: the whole folder mirrored (the .env and untracked.json lines red).
func TestOnlyTheFilesAReadGlobMatchesAreMirrored(t *testing.T) {
	t.Parallel()
	w, a, _, _ := closureWorld(t, map[string]string{
		"pkg/tsconfig.json":  "{}",
		"pkg/base.json":      `{"compilerOptions":{}}`,
		"pkg/untracked.json": "{}",
		"pkg/.env":           "SECRET=1",
		"base.json":          "outside the config's folder",
	}, []string{"pkg/untracked.json"}, "pkg/*.json", model.Isolated)
	if err := readConfig(t, a, "pkg/tsconfig.json"); err != nil {
		t.Fatal(err)
	}
	tree := w.Ports().Tree
	got, err := tree.Read(model.Root(scratchDir), "pkg/base.json")
	if err != nil || string(got) != `{"compilerOptions":{}}` {
		t.Errorf("pkg/base.json in scratch = %q, %v, want the sibling the glob matches, at the path the glob sees", got, err)
	}
	for _, name := range []string{"pkg/.env", "pkg/untracked.json", "base.json"} {
		if _, err := tree.Read(model.Root(scratchDir), name); err == nil {
			t.Errorf("%s was mirrored into the scratch folder, and no glob of the plan matches it as a tracked file", name)
		}
	}
}

// TestADotfileTheGlobDoesNotNameIsNotMirrored: a * glob takes a name that
// starts with a dot (the contract's reading), so a .env is mirrored only by a
// glob that matches it, and this one asks for yml files.
func TestADotfileTheGlobDoesNotNameIsNotMirrored(t *testing.T) {
	t.Parallel()
	w, a, _, _ := closureWorld(t, map[string]string{"c.json": "{}", ".env": "SECRET=1", "shared.yml": "a: 1"}, nil, "*.yml", model.Isolated)
	if err := readConfig(t, a, "c.json"); err != nil {
		t.Fatal(err)
	}
	tree := w.Ports().Tree
	if _, err := tree.Read(model.Root(scratchDir), "shared.yml"); err != nil {
		t.Errorf("shared.yml was not mirrored: %v", err)
	}
	if _, err := tree.Read(model.Root(scratchDir), ".env"); err == nil {
		t.Error(".env was mirrored by a glob that does not match it")
	}
}

// TestAMatchPastTheFileCapIsRefused: a file past plugin.MaxFile is refused
// whole, matching port.ErrRefused, and nothing of it is mirrored.
func TestAMatchPastTheFileCapIsRefused(t *testing.T) {
	t.Parallel()
	big := make([]byte, plugin.MaxFile+1)
	w, a, _, _ := closureWorld(t, map[string]string{"c.json": "{}", "big.yml": string(big)}, nil, "*.yml", model.Isolated)
	err := readConfig(t, a, "c.json")
	if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), "a file is given") {
		t.Fatalf("err = %v, want the file cap's refusal, matching port.ErrRefused", err)
	}
	if _, rerr := w.Ports().Tree.Read(model.Root(scratchDir), "big.yml"); rerr == nil {
		t.Error("the file past the cap was mirrored")
	}
}

// TestAManifestsResolveFromIsLinkedAndForcesTheSandboxedLevel: a plugin whose
// manifest names resolve_from has that folder, below the config's own, linked
// into the scratch folder, and the read runs at the sandboxed level: it passes
// there and is refused below it, with the reason. A plugin without one keeps
// the floor of the name.
// Planted: the link made and the floor left isolated (the refusal row red).
func TestAManifestsResolveFromIsLinkedAndForcesTheSandboxedLevel(t *testing.T) {
	t.Parallel()
	files := map[string]string{"pkg/eslint.config.json": "{}"}
	rf := "node_modules"
	for _, c := range []struct {
		name    string
		resolve *string
		level   model.Level
		wantErr bool
		want    model.Level
	}{
		{"sandboxed", &rf, model.Sandboxed, false, model.Sandboxed},
		{"isolated", &rf, model.Isolated, true, model.Sandboxed},
		{"none", nil, model.Isolated, false, model.Isolated},
	} {
		_, a, p, sb := closureWorld(t, files, nil, "*.json", c.level)
		p.Facts.ResolveFrom = c.resolve
		a.Writer = nil // no mirror here: only the Prepare is under test
		err := readConfig(t, a, "pkg/eslint.config.json")
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, want an error: %v", c.name, err, c.wantErr)
		}
		if c.wantErr && !errors.Is(err, port.ErrStepNotReady) {
			t.Errorf("%s: err = %v, want the step refused as not ready below sandboxed", c.name, err)
		}
		if len(sb.prepared) != 1 {
			t.Fatalf("%s: %d scratch folders prepared, want 1", c.name, len(sb.prepared))
		}
		got := sb.prepared[0]
		if got.Level != c.want {
			t.Errorf("%s: scratch asked at %s, want %s", c.name, got.Level, c.want)
		}
		wantLink := model.Link{}
		if c.resolve != nil {
			wantLink = model.Link{Path: "node_modules", Dir: "/repo/pkg/node_modules"}
		}
		if got.Resolve != wantLink {
			t.Errorf("%s: resolve = %+v, want %+v", c.name, got.Resolve, wantLink)
		}
	}
}

// TestAnEntriesReadOfASilentManifestNamesTheFieldOnlyBelowSandboxed: a manifest
// that leaves config_loads_code out has its data config read at the sandboxed
// level, and a refusal below it says so. A folder that reached the level has
// another reason, which is left as it is.
// Planted: the reason added whatever the folder reached (the last row red).
func TestAnEntriesReadOfASilentManifestNamesTheFieldOnlyBelowSandboxed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		found   string // the version of the tool on the machine, "" for the world's own
		level   model.Level
		wantErr bool
		named   bool
	}{
		{"isolated", "", model.Isolated, true, true},
		{"sandboxed", "", model.Sandboxed, false, false},
		{"sandboxed, the tool outside its range", "0.0.1", model.Sandboxed, true, false},
	} {
		w, a, p, sb := closureWorld(t, map[string]string{"c.json": "{}"}, nil, "*.json", c.level)
		p.Facts.ConfigLoadsCode = nil
		if c.found != "" {
			w.SeedTool("ast-grep", model.Found{Path: "/tools/ast-grep", Version: c.found})
		}
		a.Writer = nil // no mirror here: only the level is under test
		err := readConfig(t, a, "c.json")
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, want an error: %v", c.name, err, c.wantErr)
		}
		if got := err != nil && strings.Contains(err.Error(), "config_loads_code"); got != c.named {
			t.Errorf("%s: err = %v, names config_loads_code = %v, want %v", c.name, err, got, c.named)
		}
		if len(sb.prepared) != 1 || sb.prepared[0].Level != model.Sandboxed {
			t.Errorf("%s: prepared %+v, want one folder at sandboxed", c.name, sb.prepared)
		}
	}
}

// TestASubmoduleTheIndexMarksIsRefusedWhereItsFilesMatch: the index lists none
// of a submodule's files, so a read that would need one is refused by name, and
// one that would not goes on. No .git and no .gitmodules tells: the mark does.
// Planted: c.submodules left out (the three refusal rows red); every submodule
// refused (the other three rows red).
func TestASubmoduleTheIndexMarksIsRefusedWhereItsFilesMatch(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, config, sub, file, want string
	}{
		{name: "the config's folder is one", config: "pkg/tsconfig.json", sub: "pkg", want: "the folder pkg is a submodule"},
		{name: "the config's folder is in one", config: "pkg/in/tsconfig.json", sub: "pkg", want: "the folder pkg is a submodule"},
		{name: "one below holds a match", config: "pkg/tsconfig.json", sub: "pkg/dep", file: "pkg/dep/base.json", want: "the file pkg/dep/base.json the read matches is in the submodule pkg/dep"},
		{name: "one below holds no match", config: "pkg/tsconfig.json", sub: "pkg/dep", file: "pkg/dep/base.txt"},
		{name: "one below is not checked out", config: "pkg/tsconfig.json", sub: "pkg/dep"},
		{name: "one outside the config's folder", config: "pkg/tsconfig.json", sub: "other", file: "other/base.json"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{c.config: "{}"}
			var untracked []string
			if c.file != "" {
				files[c.file] = "{}"
				untracked = []string{c.file}
			}
			w, a, _, _ := closureWorld(t, files, untracked, "**/*.json", model.Isolated)
			w.SeedRepo("/repo", porttest.Repo{
				Index:           map[string]string{c.config: "{}"},
				IndexSubmodules: map[string]string{c.sub: strings.Repeat("1", 40)},
			})
			err := readConfig(t, a, c.config)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("read: %v", err)
			case c.want != "" && (!errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("err = %v, want a refusal that says %q", err, c.want)
			}
		})
	}
}

// TestAReadStepMirrorsNoTrackedLinkAndNothingOutsideItsFolder: the scratch
// folder holds the config's folder's matching regular files and no more.
// Planted: the e.Link skip taken out, and under answering true (both red).
func TestAReadStepMirrorsNoTrackedLinkAndNothingOutsideItsFolder(t *testing.T) {
	t.Parallel()
	w, a, _, _ := closureWorld(t, map[string]string{"pkg/tsconfig.json": "{}", "other.json": "{}"}, nil, "**/*.json", model.Isolated)
	w.SeedRepo("/repo", porttest.Repo{
		Index:      map[string]string{"pkg/tsconfig.json": "{}", "other.json": "{}"},
		IndexLinks: map[string]string{"pkg/link.json": "../other.json"},
	})
	w.Link("/repo", "pkg/link.json", "../other.json")
	if err := readConfig(t, a, "pkg/tsconfig.json"); err != nil {
		t.Fatal(err)
	}
	got, err := w.Ports().Tree.List(model.Root(scratchDir), "", model.Every)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range got {
		names = append(names, e.Path)
	}
	if !slices.Equal(names, []string{"pkg", "pkg/tsconfig.json"}) {
		t.Errorf("the scratch folder holds %v, want pkg/tsconfig.json alone", names)
	}
}

// TestATrackedFileThatIsALinkOnDiskIsRefused: the index lists a regular file
// and the disk holds what is none, so the read says so and leaves nothing out.
// Planted: a failed read passed over (red).
func TestATrackedFileThatIsALinkOnDiskIsRefused(t *testing.T) {
	t.Parallel()
	w, a, _, _ := closureWorld(t, map[string]string{"tsconfig.json": "{}"}, nil, "*.json", model.Isolated)
	w.SeedRepo("/repo", porttest.Repo{Index: map[string]string{"tsconfig.json": "{}", "swapped.json": "{}"}})
	w.Link("/repo", "swapped.json", "tsconfig.json")
	err := readConfig(t, a, "tsconfig.json")
	if err == nil || !strings.Contains(err.Error(), "the file swapped.json could not be read to mirror") {
		t.Fatalf("err = %v, want swapped.json refused by name", err)
	}
}

// TestMatchesPastTheTotalCapAreRefused: files that each fit and together hold
// more than plugin.MaxFiles are refused.
// Planted: the total not counted (red).
func TestMatchesPastTheTotalCapAreRefused(t *testing.T) {
	t.Parallel()
	files := map[string]string{"c.json": "{}"}
	full := strings.Repeat("a", plugin.MaxFile)
	for i := range plugin.MaxFiles/plugin.MaxFile + 1 {
		files[fmt.Sprintf("%d.yml", i)] = full
	}
	_, a, _, _ := closureWorld(t, files, nil, "*.yml", model.Isolated)
	if err := readConfig(t, a, "c.json"); !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), "bytes a read gives") {
		t.Fatalf("err = %v, want the total cap", err)
	}
}
