package coreapi_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestInitsWorkflowApprovesByThePlansDigest: the digest in the file init gives
// is the one its plan's section on the plugins on CI says.
// Risk: a file that approves another set of plugins than the one looked at.
func TestInitsWorkflowApprovesByThePlansDigest(t *testing.T) {
	t.Parallel()
	words, err := os.ReadFile("../../host/assets/" + coreapi.CIWordsFile)
	if err != nil {
		t.Fatal(err)
	}
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, _, f := projectInitWorldOf(t, tree, "")
	w.SeedAssets(map[string]string{coreapi.CIWordsFile: string(words)})
	root := w.Seed("/repo", map[string]string{".git": "gitdir: elsewhere\n"})
	joins(w, root)
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	ch, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "c", Who: "w"}, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("apply: %q, %s", out.Word, out.Cause)
	}
	at := slices.IndexFunc(out.Plan.Sections, func(s model.Section) bool { return s.Title == "the plugins on CI" })
	if at < 0 {
		t.Fatalf("the plan has no section on the plugins on CI: %+v", out.Plan.Sections)
	}
	said := regexp.MustCompile(`--digest (sha256:[0-9a-f]{64})`).FindStringSubmatch(strings.Join(out.Plan.Sections[at].Lines, "\n"))
	given := ch.OneWayIn(model.ProjectWiring{Lines: []model.WiringLine{{Kind: model.WiringCI, Text: "gragas check --ci"}}}).Files
	if said == nil || len(given) != 1 || !strings.Contains(given[0].Text, "--digest "+said[1]+" --apply") || !given[0].Approves {
		t.Errorf("the plan says %v, and the file is %+v", said, given)
	}
}
