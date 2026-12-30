package coreapi_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// settledRelease is the plan of the release of the fixture whose one conflict a
// decision settles, and the world it was planned in.
func settledRelease(t *testing.T, change map[string]string) (*porttest.World, coreapi.ReleasePlan) {
	t.Helper()
	w, root := releasableWorld(t, "repo", change, porttest.Repo{})
	p := w.Ports()
	got, err := coreapi.PlanRelease(t.Context(), p, checkersAsk(t, root, coreapi.Releases{Contracts: p.Schema}))
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	return w, got
}

// TestAPlanOfASettledConflictPasses: a decision that names the winner makes check
// green, and the release passes with it: the plan has a fingerprint and holds
// the decision, whose cited binding says which rule ships. An open conflict is
// refused as before (TestAPlanOfABlockedEntryIsRefused). Risk: a rulebook green
// at its author's that cannot be released.
func TestAPlanOfASettledConflictPasses(t *testing.T) {
	t.Parallel()
	_, got := settledRelease(t, settledFixture(t))
	if c := got.Bundle.Chain.Conflicts; len(c) != 1 || c[0].Open() {
		t.Fatalf("the plan holds the conflicts %+v, want the one, settled", c)
	}
	if len(got.Refused) != 0 || got.Fingerprint == "" {
		t.Fatalf("refused %+v, fingerprint %q; want none, and a fingerprint", got.Refused, got.Fingerprint)
	}
	i := slices.IndexFunc(got.Files, func(f model.File) bool { return f.Path == "decisions.jsonl" })
	if i < 0 || strings.Count(string(got.Files[i].Data), `"go.errors.1 golangci-lint wrapcheck"`) != 2 {
		t.Errorf("the release's decisions.jsonl (file %d) does not hold the decision that names the winner beside the one it replaced", i)
	}
}

// TestAProjectTakesTheWinnerFromTheReleasesDecision: the release of a settled
// conflict, read again from its own files, gives a project's build the
// winner's value, whichever rule the decision names. Risk: a release that
// passes and whose project's preset holds the value the decision turned down,
// or none.
func TestAProjectTakesTheWinnerFromTheReleasesDecision(t *testing.T) {
	t.Parallel()
	for winner, want := range map[string]bool{"go.errors.1": true, "go.layout.2": false} {
		t.Run(winner, func(t *testing.T) {
			t.Parallel()
			change := settledFixture(t)
			change["decisions.jsonl"] = strings.ReplaceAll(change["decisions.jsonl"], "go.errors.1 golangci-lint wrapcheck", winner+" golangci-lint wrapcheck")
			w, got := settledRelease(t, change)
			if len(got.Refused) != 0 {
				t.Fatalf("the release is refused over %+v", got.Refused)
			}
			tree := map[string]string{}
			for _, f := range got.Files {
				tree[f.Path] = string(f.Data)
			}
			var entries []plugin.BuildEntry
			root, f := followsTree(t, w, got.Version, tree, func(p *porttest.StandinPlugin) {
				p.OnBuild = func(rq plugin.BuildRequest) (plugin.BuildResponse, error) {
					entries = rq.Packages[0].Entries
					return builtConf("built\n"), nil
				}
			})
			if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
				if out.Refusal != nil {
					t.Fatalf("init is refused: %s; %s", out.Refusal.Observed(), out.Refusal.Hint())
				}
				t.Fatalf("init = %+v", out)
			}
			i := slices.IndexFunc(entries, func(e plugin.BuildEntry) bool { return e.Key == "wrapcheck" })
			if i < 0 || entries[i].Value != canon.Bool(want) || !slices.Equal(entries[i].Rules, []string{winner}) {
				t.Errorf("the project's build was given %+v; want wrapcheck at %v, of %s alone", entries, want, winner)
			}
		})
	}
}

// followsTree ships the plugin of golangci-lint in tree, puts it at the source
// as release version, and answers a project folder with that plugin installed
// and the form that follows the release.
func followsTree(t *testing.T, w *porttest.World, version string, tree map[string]string, set func(*porttest.StandinPlugin)) (model.Root, coreapi.ProjectInit) {
	t.Helper()
	const tool = "golangci-lint"
	shipsPlugin(t, tree, tool, extendsAlone, append(buildsAlone(), `"targets": ["source"]`, `"targets": ["config"]`)...)
	w.Instant(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	w.Seed(releasesCache, nil)
	hash := w.SeedAnnotatedRelease(bookFrom, "v"+version, "fixture-base", tree)
	w.CommitTip(bookFrom, "README.md", "a rulebook\n")
	root := w.Seed("proj", map[string]string{})
	p := servedBy(w, root, tool, "1.0.0", tool)
	p.Facts.Targets = []plugin.Target{"config"}
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: []string{}}
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
	p.Facts.Extends = true
	set(p)
	approvesShipped(w, tree)
	return root, coreapi.ProjectInit{Rulebook: "fixture-base", Source: bookFrom, Version: version, ContentHash: hash,
		Parts: []string{"go"}, Kinds: []string{"service"}, Publishers: []string{"alex"}}
}
