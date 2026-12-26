package root

import (
	"slices"
	"strings"
	"testing"

	gragasproject "github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestAMaskedApprovalOfAReleaseSaysNoDigest: under --json the plugins of a
// release the names list hides part of are said with no digest and no line that
// approves them, and are not approved, the true digest given or not. A list that
// hides nothing of them leaves the digest said.
//
// Risk: a release is approved by someone who was not shown what it covers.
// Planted: no withheld in the adapter of --from.
func TestAMaskedApprovalOfAReleaseSaysNoDigest(t *testing.T) {
	t.Parallel()
	module := []byte("\x00asm\x01\x00\x00\x00standin")
	// a release ships a plugin in the folder of its name, which is its tool's
	manifest := []byte(strings.NewReplacer(`"tool":"standin"`, `"tool":"helper"`, `"id":"standin"`, `"id":"helper"`).Replace(string(toolManifest(module))))
	for _, c := range []struct {
		name  string
		apply bool
		list  string
		said  bool
	}{
		{"shown, a word hidden", false, "blivet\n", false},
		{"the true digest given", true, "blivet\n", false},
		{"nothing hidden", false, "zorbquux\n", true},
	} {
		j, hash := releasedInit(t, map[string]string{
			storedAt: storedRule, "history.jsonl": "",
			"plugins/helper/1.0.0/plugin.json": string(manifest), "plugins/helper/1.0.0/plugin.wasm": string(module),
		})
		sum := seedPlugin(j, manifest, module)
		lock, err := gragasproject.WriteLockRecord(model.LockRecord{Release: "demo", Version: "1.0.0", Commit: strings.Repeat("ab", 20), Fingerprint: hash,
			Files: []model.LockFile{}, Tools: []model.LockFile{}, Plugins: []model.LockPlugin{}})
		if err != nil {
			t.Fatal(err)
		}
		j.sc.out.SeedBundles(string(j.root), nil)
		j.sc.out.Seed(".", map[string]string{
			pinPath:                `{"format":1,"rulebook":"demo","source":"` + lineFrom + `","tags":["part:base"],"version":"1.0.0"}` + "\n",
			gragasproject.LockPath: string(lock),
			".git":                 gitFile,
		})
		runs(t, j, exit.Done, "fetch", "--apply")
		j.sc.out.Said, j.sc.out.Shown, j.sc.diag.Said = nil, nil, nil
		args := []string{"plugin", "approve", "--json", "--from", lineFrom, "--version", "1.0.0", "--content-hash", hash}
		if c.apply {
			args = append(args, "--digest", rowsDigest(t, map[string]model.Digest{"helper": sum}), "--apply")
		}
		j.p.Args = args
		j.sc.out.SeedOutside(namesAt(), c.list)
		j.p.Config.NamesFile = namesAt()
		var out strings.Builder
		j.p.Stdout = &out
		code := j.run()
		all := out.String() + strings.Join(j.sc.diag.Said, "\n") + j.sc.output()
		if got := strings.Contains(all, strings.TrimPrefix(string(sum), "sha256:")); got != c.said || !c.said && strings.Contains(all, "blivet") {
			t.Errorf("%s: exit %d, digest said %v, want %v:\n%s", c.name, code, got, c.said, all)
		}
		if ok, err := j.p.World.Trust.Approved(t.Context(), sum); err != nil || ok {
			t.Errorf("%s: approved %v, %v", c.name, ok, err)
		}
		if !c.said && (!strings.Contains(all, "read the approval on the screen") || !slices.Contains(j.p.Args, "--apply") && strings.Contains(all, "--apply")) {
			t.Errorf("%s: want the screen named and no approving line:\n%s", c.name, all)
		}
	}
}
