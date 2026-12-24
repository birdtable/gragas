package root

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// toolManifest is the manifest of the tool plugin helper over module.
func toolManifest(module []byte) []byte {
	return []byte(`{"contract":3,"needs":[],"kind":"tool","name":"helper","version":"1.0.0","tool":"standin",` +
		`"tool_versions":">=1.0.0 <2.0.0","targets":["source"],"provides":["entries"],"delivery":"none","extends":false,"warning":false,` +
		`"programs":[{"id":"standin","path":"bin/blivet","version_argv":["--version"],"versions":">=1.0.0 <2.0.0"}],"wasm":"` +
		digest.Prefixed(module) + `"}` + "\n")
}

// rowsDigest is the one digest over the plugins of sums, each at 1.0.0.
func rowsDigest(t *testing.T, sums map[string]model.Digest) string {
	t.Helper()
	var shown []model.PluginApproval
	for name, sum := range sums {
		shown = append(shown, model.PluginApproval{Name: name, Version: "1.0.0", Digest: sum})
	}
	d, err := coreapi.LockRows(shown)
	if err != nil {
		t.Fatal(err)
	}
	return string(d)
}

// TestAMaskedApprovalSaysNoDigest: under --json an approval the names list
// hides part of says its digest nowhere, not in the document and not in the
// refusal of a missing or a wrong one; one it hides nothing of says it.
//
// Risk: a digest is approved by someone who was not shown what it covers.
// Planted: no withheld in the adapters.
func TestAMaskedApprovalSaysNoDigest(t *testing.T) {
	t.Parallel()
	module := []byte("\x00asm\x01\x00\x00\x00standin")
	manifest := toolManifest(module)
	wrong := "sha256:" + strings.Repeat("0", 64)
	for _, c := range []struct {
		name string
		args []string
		list string
		said bool
	}{
		{"shown, a word hidden", []string{"helper"}, "blivet\n", false},
		{"no digest given", []string{"helper", "--apply"}, "blivet\n", false},
		{"a wrong digest given", []string{"helper", "--apply", "--digest", wrong}, "blivet\n", false},
		{"the lock shown", []string{"--from-lock"}, "blivet\n", false},
		{"the true digest given", []string{"helper", "--apply", "--digest", "THE"}, "blivet\n", false},
		{"the lock applied", []string{"--from-lock", "--apply", "--digest", "ROWS"}, "blivet\n", false},
		{"nothing hidden", []string{"helper"}, "zorbquux\n", true},
		{"nothing hidden, no digest given", []string{"helper", "--apply"}, "zorbquux\n", true},
	} {
		j := newJournal(t, nil, append([]string{"plugin", "approve", "--json"}, c.args...)...)
		sum := seedPlugin(j, manifest, module)
		for i, a := range j.p.Args {
			switch a {
			case "THE":
				j.p.Args[i] = string(sum)
			case "ROWS":
				j.p.Args[i] = rowsDigest(t, map[string]model.Digest{"helper": sum})
			}
		}
		j.sc.out.SeedOutside(namesAt(), c.list)
		j.p.Config.NamesFile = namesAt()
		var out strings.Builder
		j.p.Stdout = &out
		code := j.run()
		diag := strings.Join(j.sc.diag.Said, "\n")
		all := out.String() + diag + j.sc.output()
		if got := strings.Contains(all, strings.TrimPrefix(string(sum), "sha256:")); got != c.said || !c.said && strings.Contains(all, "blivet") {
			t.Errorf("%s: exit %d, digest said %v, want %v:\n%s", c.name, code, got, c.said, all)
		}
		if ok, err := j.p.World.Trust.Approved(t.Context(), sum); err != nil || !c.said && ok {
			t.Errorf("%s: approved %v, %v", c.name, ok, err)
		}
		if !c.said && !slices.Contains(c.args, "--apply") && strings.Contains(all, "--apply") {
			t.Errorf("%s: an approving line is said:\n%s", c.name, all)
		}
		if !c.said && !strings.Contains(all, "read the approval on the screen") {
			t.Errorf("%s: no line says where to read it:\n%s", c.name, all)
		}
	}
}

// TestAMaskedLockIsApprovedWholeOrNotAtAll: under --json one approval of the
// lock the names list hides part of refuses them all.
//
// Risk: a plugin is approved by someone who was not shown what it covers.
// Planted: each approval of the lock judged alone.
func TestAMaskedLockIsApprovedWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	module := []byte("\x00asm\x01\x00\x00\x00standin")
	plain := []byte(strings.NewReplacer(`"helper"`, `"other"`, "bin/blivet", "bin/plain").Replace(string(toolManifest(module))))
	for list, approved := range map[string]bool{"blivet\n": false, "zorbquux\n": true} {
		j := newJournal(t, nil, "plugin", "approve", "--from-lock", "--apply", "--json")
		bundles := map[model.PluginRef]model.PluginBundle{}
		sums := map[string]model.Digest{}
		for name, manifest := range map[string][]byte{"helper": toolManifest(module), "other": plain} {
			sum := seedPlugin(j, manifest, module)
			sums[name] = sum
			bundles[model.PluginRef{Name: name, Version: "1.0.0"}] = model.PluginBundle{Locked: sum, Read: sum, Manifest: manifest, Module: module}
		}
		j.p.Args = append(j.p.Args, "--digest", rowsDigest(t, sums))
		j.sc.out.SeedBundles(string(j.root), bundles)
		j.sc.out.SeedOutside(namesAt(), list)
		j.p.Config.NamesFile = namesAt()
		code := j.run()
		for _, sum := range sums {
			if ok, err := j.p.World.Trust.Approved(t.Context(), sum); err != nil || ok != approved {
				t.Errorf("%q: exit %d, approved %v, %v, want %v: %v", list, code, ok, err, approved, j.sc.diag.Said)
			}
		}
	}
}
