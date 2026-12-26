package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestAnUpgradeHoldsTheLineToApplyToTheReleasePlanned: the line a plan prints
// names the release and its fingerprint, so a tag moved after the plan is
// refused by that line, with the pin at the target and with it before it.
//
// Risk: a plan is read and another tree is locked.
func TestAnUpgradeHoldsTheLineToApplyToTheReleasePlanned(t *testing.T) {
	t.Parallel()
	for name, pinAtTarget := range map[string]bool{"the pin at the target": true, "the pin before it": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, moved := range []bool{false, true} {
				j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply")
				if code := j.run(); code != exit.Done {
					t.Fatalf("init ends %d\n%s", code, j.told())
				}
				next := releaseFile(strings.NewReplacer(`"name": "fixture-parent"`, `"name": "demo"`, `"version": "0.9.0"`, `"version": "1.1.0"`).Replace(demoBundle(t)))
				hash := j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{rulebookFile: next})
				pin := j.file(pinPath)
				if pinAtTarget {
					pin = strings.Replace(pin, "1.0.0", "1.1.0", 1)
				}
				// a Seed replaces the folder: all the upgrade reads goes in at once
				j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: pin, ".gragas/lock.json": j.file(".gragas/lock.json")})
				lock := j.file(".gragas/lock.json")
				j.p.Args = []string{"upgrade"}
				if code := j.run(); code != exit.Declined {
					t.Fatalf("upgrade ends %d, want a plan declined\n%s", code, j.told())
				}
				var lines []string
				for _, s := range j.sc.out.Shown {
					for _, b := range s.Blocks() {
						if c, ok := b.(model.Closing); ok {
							lines = c.Next()
						}
					}
				}
				if len(lines) != 1 {
					t.Fatalf("the plan ends on %q, want one line", lines)
				}
				words, err := splitLine(strings.TrimPrefix(lines[0], "gragas "))
				if at := slices.Index(words, "--content-hash"); err != nil || at < 0 || words[at+1] != hash || !slices.Contains(words, "--to") {
					t.Fatalf("the line to apply is %q, %v, want --to and %s", lines[0], err, hash)
				}
				if moved {
					j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{rulebookFile: next, "changelog.json": "{}\n"})
					j.p.Config.CacheDir = "/another-cache"
					j.sc.out.Seed("/another-cache/releases", nil)
				}
				j.p.Args = words
				code := j.run()
				if !moved && (code != exit.Done || !strings.Contains(j.file(".gragas/lock.json"), hash)) {
					t.Fatalf("the line ends %d\n%s", code, j.told())
				}
				if moved && (code == exit.Done || j.file(".gragas/lock.json") != lock || !strings.Contains(j.told(), "hash")) {
					t.Errorf("over a tag moved the line ends %d, want it refused by the hash and nothing written\n%s", code, j.told())
				}
			}
		})
	}
}
