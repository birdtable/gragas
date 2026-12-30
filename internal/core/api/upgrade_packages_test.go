package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradePlanReadsEveryPackageOfTheProject: a rule that changes, and the
// changelog's entry about it, are listed where one package below the pin's
// folder is of the rule's part, and counted where none is, though the pin names
// the part.
// Risk: a plan made from the pin's folder alone, which hides what another
// package has to meet, or from the pin alone, which lists what none does.
func TestAnUpgradePlanReadsEveryPackageOfTheProject(t *testing.T) {
	t.Parallel()
	log := `{"contract":"3.0","releases":[{"bump":"minor","date":"2026-11-07","entries":[{"change":"tightened","entity":"std.errors.2","release":"1.2.0"}],"version":"1.2.0"},` +
		`{"bump":"minor","date":"2026-11-01","entries":[],"version":"1.0.0"}],"rulebook":"fixture-parent"}` + "\n"
	for part, listed := range map[string]bool{"std": true, "base": false} {
		t.Run(part, func(t *testing.T) {
			t.Parallel()
			u := upMoved(t)
			u.files = map[string]string{
				pinFile:             strings.Replace(upPin("1.0.0"), `"part:base"`, `"part:base","part:std"`, 1),
				upManifest:          jsonLine("format: 1\nparts: [base]\n"),
				"web/" + upManifest: jsonLine("format: 1\nparts: [" + part + "]\n"),
			}
			u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				t.Helper()
				w.SeedFolderRelease(upFrom, "v1.2.0", withFile(movedRelease(t), coreapi.FolderChangelog, log))
			}
			u.ask = func(a *coreapi.ProjectAsk) { a.Files.Manifest, a.OpenHistory = upManifest, nil }
			_, plan, r, err := upgraded(t, u)
			if r != nil || err != nil {
				t.Fatalf("got %+v, %v; want a plan", r, err)
			}
			var actions []string
			for _, s := range plan.Sections {
				if s.Title == project.UpgradeActions {
					actions = s.Lines
				}
			}
			for what, lines := range map[string][]string{"rule std.errors.2: ": changesOf(t, plan), "std.errors.2: tightened in 1.2.0": actions} {
				has := func(part string) bool {
					return slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, part) })
				}
				if has(what) != listed || has("not apply in this project") == listed {
					t.Errorf("listed %v, want %v, and the other way for the count:\n%s", has(what), listed, strings.Join(lines, "\n"))
				}
			}
		})
	}
}
