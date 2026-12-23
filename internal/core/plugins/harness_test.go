package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// harnessFiles is the fixture harness standin of version, which is no real one.
func harnessFiles(version, folder string) []model.File {
	manifest := `{"contract": 3, "needs": [], "kind": "harness", "name": "standin", "version": "` + version + `", ` +
		`"harness": {"folder": "` + folder + `", "index": "INDEX.md", "file_pattern": {"field": "paths", "form": "list"}, ` +
		`"hook": {"file": ".harness/settings.json", "event": "BeforeEdit", "argv": ["gragas", "query", "{query}", "--file-at", "tool_input.file_path", "--hook"]}}, ` +
		`"wasm": "` + string(digest.Prefixed(addModule())) + `"}` + "\n"
	return []model.File{{Path: "plugin.wasm", Data: addModule()}, {Path: "manifest.json", Data: []byte(manifest)}}
}

// TestPlanAddOfTheOtherKindUnderANameIsRefused: one name is one kind in a
// lock, and the refusal names the kind the lock holds.
func TestPlanAddOfTheOtherKindUnderANameIsRefused(t *testing.T) {
	t.Parallel()
	for held, files := range map[string][]model.File{"tool": harnessFiles("1.0.0", ".harness"), "harness": addFiles()} {
		in := addInput()
		in.Files, in.Held = files, held
		if _, err := plugins.PlanAdd(in); !errors.Is(err, plugins.ErrOtherKind) || !strings.Contains(err.Error(), "as a "+held+" plugin") {
			t.Errorf("PlanAdd over a held %s = %v, want ErrOtherKind naming it", held, err)
		}
	}
	for held, files := range map[string][]model.File{"tool": addFiles(), "harness": harnessFiles("1.0.0", ".harness")} {
		in := addInput()
		in.Files, in.Held = files, held
		if _, err := plugins.PlanAdd(in); err != nil {
			t.Errorf("PlanAdd of a %s over a held one = %v", held, err)
		}
	}
}

// TestPlanUpgradeOfAHarnessCarriesBothManifests: a harness upgrades as a tool
// does, and never into one.
func TestPlanUpgradeOfAHarnessCarriesBothManifests(t *testing.T) {
	t.Parallel()
	old := harnessFiles("1.0.0", ".harness")
	lockIn := addInput()
	lockIn.Files = old
	first, err := plugins.PlanAdd(lockIn)
	if err != nil {
		t.Fatal(err)
	}
	lock := first.Targets[len(first.Targets)-1].Data
	in := upInput(t, lock, "1.1.0", upGrant, false)
	in.OldFiles, in.Add.Files, in.Add.Held = old, harnessFiles("1.1.0", ".other"), "harness"
	u, err := plugins.PlanUpgrade(in)
	if err != nil || u.OldHarness == nil || u.NewHarness == nil || u.NewHarness.Harness.Folder != ".other" {
		t.Fatalf("PlanUpgrade = %+v, %v; want both harness manifests", u, err)
	}
	in.Add.Files = upFiles("1.1.0", upGrant)
	if _, err := plugins.PlanUpgrade(in); !errors.Is(err, plugins.ErrOtherKind) {
		t.Errorf("PlanUpgrade of a harness into a tool = %v, want ErrOtherKind", err)
	}
}

// TestPlanUpgradeAcrossKindsInAMixedLockIsRefused: a lock is a file two
// branches merge, so it can hold a name at both kinds. The kind Held names is
// one entry's and the version replaced is another's.
// Risk: the plan reads the manifest of the wrong kind and crashes.
func TestPlanUpgradeAcrossKindsInAMixedLockIsRefused(t *testing.T) {
	t.Parallel()
	harness := func(v string) []model.File { return harnessFiles(v, ".harness") }
	tool := func(v string) []model.File { return upFiles(v, upGrant) }
	for name, c := range map[string]struct {
		old, next func(string) []model.File
		held      string
	}{
		"a harness is newest, a tool is first and next": {harness, tool, "tool"},
		"a tool is newest, a harness is first and next": {tool, harness, "harness"},
	} {
		lock := pluginbundle.EncodePluginLock([]pluginbundle.LockEntry{
			{Ref: upRef("1.0.0"), Source: "file:standin", Digest: pluginbundle.Digest(c.next("1.0.0"))},
			{Ref: upRef("2.0.0"), Source: "file:standin", Digest: pluginbundle.Digest(c.old("2.0.0"))},
		})
		in := upInput(t, lock, "3.0.0", upGrant, false)
		in.OldFiles, in.Add.Files, in.Add.Held = c.old("2.0.0"), c.next("3.0.0"), c.held
		if _, err := plugins.PlanUpgrade(in); !errors.Is(err, plugins.ErrOtherKind) {
			t.Errorf("%s: PlanUpgrade = %v, want ErrOtherKind", name, err)
		}
	}
}
