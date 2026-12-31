package coreapi

import (
	"errors"
	"path"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const ownBuilt = ".gragas/presets/tsc/tsconfig.json"

// ownRead runs one read step of a config read of config, as a manifest with
// declared as its config.project has it, and answers the scratch folder.
func ownRead(t *testing.T, declared, row bool, config, glob string, names bool) (port.Tree, error) {
	t.Helper()
	files := map[string]string{
		"tsconfig.json": "{}", "base.json": "base", "rules/a.yml": "r",
		ownBuilt: "{}", ".gragas/presets/tsc/settings.json": "{}",
		".gragas/presets/tsc/other.json": "changed",
		".gragas/project.json":           "{}",
		project.LockPath:                 ownLock(t),
	}
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", files)
	var tracked []string
	for f := range files {
		tracked = append(tracked, f)
	}
	w.Track(root, tracked...)
	w.SeedRepo(root, porttest.Repo{Index: files})
	w.Seed("/scratch", nil)
	ports := w.Ports()
	r := pluginRead{root: root, tree: ports.Tree, writer: ports.Writer, project: row,
		history: func() (port.History, error) { return ports.History, nil }}
	// the folder entries gives the read: the config's own
	dir := path.Dir(config)
	if dir == "." {
		dir = ""
	}
	m := plugin.Tool{Tool: "tsc", Config: &plugin.ToolConfig{Files: []string{"tsconfig.json"}, Project: &declared}}
	steps := r.mirrored(silentRunner{}, m, config, dir, "/scratch", nil)
	_, err := steps.Run(t.Context(), 1, 1, plugin.Step{Read: &plugin.Read{Glob: glob, Names: &names}})
	return ports.Tree, err
}

// TestAReadWithoutConfigProjectIsGivenTheConfigAlone: without the manifest's
// config.project, a read step that asks for another file of the project is
// refused when it asks, and the refusal names the missing line.
// Planted: the check left out (every refused line red).
func TestAReadWithoutConfigProjectIsGivenTheConfigAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		config, glob string
		names, row   bool
	}{
		"another tracked file":      {config: "tsconfig.json", glob: "base.json"},
		"no such file":              {config: "tsconfig.json", glob: "nothing.json"},
		"a wildcard":                {config: "tsconfig.json", glob: "*.json"},
		"names alone":               {config: "tsconfig.json", glob: "tsconfig.json", names: true},
		"a rule file":               {config: "tsconfig.json", glob: "rules/a.yml"},
		"the project's own setting": {config: "tsconfig.json", glob: ".gragas/project.json"},
		"a placed config's root":    {config: ownBuilt, glob: "base.json"},
		"a row of gragas's own":     {config: "tsconfig.json", glob: "base.json", row: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree, err := ownRead(t, false, c.row, c.config, c.glob, c.names)
			if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), "config.project: true") || !strings.Contains(err.Error(), c.glob) {
				t.Errorf("read of %q = %v, want a refusal that names it and config.project: true", c.glob, err)
			}
			if _, err := tree.Read(model.Root("/scratch"), c.glob); err == nil {
				t.Errorf("%s is in the scratch folder", c.glob)
			}
		})
	}
}

// TestAReadGivesItsOwnFilesWithoutConfigProject: the config's own name is
// given with no member, and with it any other file is.
func TestAReadGivesItsOwnFilesWithoutConfigProject(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		declared bool
		glob     string
	}{
		"the config":             {glob: "tsconfig.json"},
		"another file, declared": {declared: true, glob: "base.json"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree, err := ownRead(t, c.declared, false, "tsconfig.json", c.glob, false)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tree.Read(model.Root("/scratch"), c.glob); err != nil {
				t.Errorf("%s in scratch: %v", c.glob, err)
			}
		})
	}
}

// TestABuiltFileNeedsNoConfigProject: the tool's built file, named in full, is
// given by the lock's digest of the bytes handed over, and refused where they
// differ.
func TestABuiltFileNeedsNoConfigProject(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ glob, want string }{
		"as built": {glob: ownBuilt},
		"changed":  {glob: ".gragas/presets/tsc/other.json", want: "changed since"},
		"not held": {glob: ".gragas/presets/tsc/settings.json", want: "not in the lock"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree, err := ownRead(t, false, false, "tsconfig.json", c.glob, false)
			if c.want != "" {
				if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("read of %s = %v, want a refusal that says %q", c.glob, err, c.want)
				}
				if strings.Contains(err.Error(), "config in :") {
					t.Errorf("the refusal names no folder: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tree.Read(model.Root("/scratch"), c.glob); err != nil {
				t.Errorf("%s in scratch: %v", c.glob, err)
			}
		})
	}
}

// ownLock is a lock that holds the built file as it stands and the other one
// as it stood before.
func ownLock(t *testing.T) string {
	t.Helper()
	sum := func(s string) string { return digest.Prefixed([]byte(s)) }
	data, err := project.WriteLockRecord(model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     "house",
			Version:     "1.4.0",
			Commit:      strings.Repeat("ab", 20),
			Fingerprint: "SHA256:abc",
			Files:       []model.LockFile{},
			Plugins:     []model.LockPlugin{},
		}},
		Format:  project.LockFormat,
		Written: []model.WrittenFile{},
		Tools:   []model.LockFile{{Path: ".gragas/presets/tsc/other.json", Digest: sum("as built")}, {Path: ownBuilt, Digest: sum("{}")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
