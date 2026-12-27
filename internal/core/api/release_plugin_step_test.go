package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAShippedPluginThatDiffersIsAReleaseOfItsStep: a release whose rules are
// those of the last still differs where a plugin it ships does, and its size
// is the plugin's own step.
//
// Risk: a mended plugin can't be released, "nothing to release". Planted: the
// rules, bindings and presets alone compared.
func TestAShippedPluginThatDiffersIsAReleaseOfItsStep(t *testing.T) {
	t.Parallel()
	tool := func(b *porttest.Bundles, root string) {
		b.Put(root, model.PluginRef{Name: shipsTool, Version: "2.0.0"}, listManifest(shipsTool, "2.0.0"), listWasm())
	}
	first, err := harnessShipped(t, tool)
	if err != nil || first.Fingerprint == "" {
		t.Fatalf("control: PlanRelease: fingerprint %q, refused %v, %v", first.Fingerprint, first.Refused, err)
	}
	last := map[string]string{}
	for _, f := range first.Files {
		last[f.Path] = string(f.Data)
	}
	const at = "plugins/" + shipsTool + "/"
	// was is the last release's folder with the tool's plugin at version
	was := func(version string) map[string]string {
		out := maps.Clone(last)
		for p, data := range last {
			if rest, ok := strings.CutPrefix(p, at+"2.0.0/"); ok {
				delete(out, p)
				out[at+version+"/"+rest] = data
			}
		}
		return out
	}
	other := maps.Clone(last)
	other[at+"2.0.0/plugin.wasm"] += "\x00"
	gone := maps.Clone(last)
	gone["plugins/gone/1.0.0/plugin.wasm"] = "x"
	added := maps.Clone(last)
	delete(added, "plugins/fixture/1.0.0/plugin.json")
	delete(added, "plugins/fixture/1.0.0/plugin.wasm")
	// what else a release ships and the rules do not say: a guide, and the
	// checker code the changelog lists
	guided := maps.Clone(last)
	for p := range last {
		if strings.HasSuffix(p, "/guide.md") {
			guided[p] += "one line more\n"
		}
	}
	if maps.Equal(guided, last) || len(first.Changelog.Code) == 0 {
		t.Fatalf("control: the release ships no guide, or lists no checker code: %v", first.Changelog.Code)
	}
	coded, held := maps.Clone(last), first.Changelog.Code[0]
	coded["changelog.json"] = strings.ReplaceAll(coded["changelog.json"], held.Digest, "t2:"+strings.Repeat("0", 64))
	for name, c := range map[string]struct {
		previous    map[string]string
		level, line string
	}{
		"a patch step":  {was("2.0.1"), "patch", shipsTool + " 2.0.1 to 2.0.0"},
		"a minor step":  {was("2.1.0"), "minor", shipsTool + " 2.1.0 to 2.0.0"},
		"a major step":  {was("1.9.9"), "major", shipsTool + " 1.9.9 to 2.0.0"},
		"nothing moved": {was("2.0.0"), "", ""},
		"a guide":       {guided, "patch", "guide.md has other words"},
		"checker code":  {coded, "patch", "the checker code " + held.Name + " has other contents"},
		"other bytes":   {other, "patch", shipsTool + " 2.0.0 has other contents"},
		"removed":       {gone, "major", "gone 1.0.0 is no longer shipped"},
		"added":         {added, "minor", "fixture 1.0.0 is new"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := harnessPlanned(t, c.previous, tool)
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			if got.Nothing != (c.level == "") || got.Level != c.level {
				t.Fatalf("plan = nothing %v, level %q; want level %q", got.Nothing, got.Level, c.level)
			}
			told, note := strings.Join(got.Told, "\n"), got.Changelog.Note
			if c.line != "" && (!strings.Contains(told, c.line) || !strings.Contains(note, c.line)) {
				t.Errorf("told %q, note %q; want both to say %q", told, note, c.line)
			}
		})
	}
	// a folder name of the last release goes into the plan and the note
	t.Run("a name with a line break", func(t *testing.T) {
		t.Parallel()
		forged := maps.Clone(last)
		forged["plugins/bad\nname/1.0.0/plugin.wasm"] = "x"
		if got, err := harnessPlanned(t, forged, tool); err == nil || !strings.Contains(err.Error(), "no plugin's name and version") || strings.Contains(err.Error(), "bad\nname") {
			t.Errorf("PlanRelease: note %q, %v; want the name refused and shown on one line", got.Changelog.Note, err)
		}
	})
}
