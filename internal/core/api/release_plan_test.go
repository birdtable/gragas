package coreapi_test

import (
	"os"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// noMaps drops the fixture's rule map, whose parent import is a release no
// test here seeds.
func noMaps() map[string]string { return map[string]string{"rulemap/fixture-other.yaml": ""} }

// planAsk is the ask for the base fixture at root, a first release.
func planAsk(t *testing.T, root model.Root, rs coreapi.Releases) coreapi.ReleaseAsk {
	t.Helper()
	doc := fixtureBundleDoc(t)
	data, err := os.ReadFile("../../host/assets/release/actions.json")
	if err != nil {
		t.Fatal(err)
	}
	return coreapi.ReleaseAsk{
		Root: root, Engine: string(doc.Versions.Engine), Date: string(doc.Release.Date), Releases: rs,
		Actions: data,
	}
}

// TestAFirstReleaseIsPlannedWithTheVersionIdentityDeclares: with no previous
// release the plan is a first release, never typed a version, and is the same
// plan, files and fingerprint included, when it is made twice over equal
// inputs.
func TestAFirstReleaseIsPlannedWithTheVersionIdentityDeclares(t *testing.T) {
	t.Parallel()
	p, root := fixtureWorldIn(t, "repo", unblocked(t, nil), porttest.Repo{})
	ask := planAsk(t, root, coreapi.Releases{Contracts: p.Schema})
	got, err := coreapi.PlanRelease(t.Context(), p, ask)
	if err != nil {
		t.Fatalf("PlanRelease of the base fixture: %v", err)
	}
	doc := fixtureBundleDoc(t)
	if !got.First || got.Nothing || got.Previous != "" || got.Level != "" {
		t.Fatalf("plan = first %v, nothing %v, previous %q, level %q; want a first release with no previous and no bump", got.First, got.Nothing, got.Previous, got.Level)
	}
	if want := string(doc.Release.Version); got.Version != want {
		t.Errorf("version %q; want the declared %q", got.Version, want)
	}
	if len(got.Refused) != 0 || !strings.HasPrefix(got.Fingerprint, "t2:") || len(got.Files) == 0 {
		t.Errorf("refused %v, fingerprint %q, %d files; want none refused, a treesum and the files", got.Refused, got.Fingerprint, len(got.Files))
	}
	again, err := coreapi.PlanRelease(t.Context(), p, ask)
	if err != nil || again.Fingerprint != got.Fingerprint {
		t.Fatalf("a second plan: fingerprint %q, %v; want %q, the first's", again.Fingerprint, err, got.Fingerprint)
	}
	if !sameFiles(got.Files, again.Files) {
		t.Error("a second plan over the same inputs made other bytes")
	}
}

// sameFiles is whether a and b are the same files, path for path and byte
// for byte.
func sameFiles(a, b []model.File) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Path != b[i].Path || string(a[i].Data) != string(b[i].Data) {
			return false
		}
	}
	return true
}

// TestAPlanOfABlockedEntryIsRefused: two rules that set one key differently
// block it, so neither binding ships, and the release is refused over it.
func TestAPlanOfABlockedEntryIsRefused(t *testing.T) {
	t.Parallel()
	p, root := fixtureWorldIn(t, "repo", noMaps(), porttest.Repo{})
	got, err := coreapi.PlanRelease(t.Context(), p, planAsk(t, root, coreapi.Releases{Contracts: p.Schema}))
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if len(got.Refused) != 1 || got.Refused[0].Subject != "entry:golangci-lint config: wrapcheck" || !strings.Contains(got.Refused[0].Why, "a blocked entry") || got.Fingerprint != "" {
		t.Errorf("refused %v, fingerprint %q; want the one blocked entry and no fingerprint", got.Refused, got.Fingerprint)
	}
}

// TestAPlanOfUnreviewedCheckerCodeIsRefusedNotFailed: the writer's refusal of
// the bundle is the plan's, listed with its cause, and the plan is still made.
func TestAPlanOfUnreviewedCheckerCodeIsRefusedNotFailed(t *testing.T) {
	t.Parallel()
	more := map[string]string{"checkers/wrapcheck-plugin/wrap.go": "package wrap\n"}
	p, root := fixtureWorldIn(t, "repo", unblocked(t, more), porttest.Repo{})
	got, err := coreapi.PlanRelease(t.Context(), p, planAsk(t, root, coreapi.Releases{Contracts: p.Schema}))
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if len(got.Refused) != 1 || got.Refused[0].Subject != "checker code wrapcheck-plugin" || got.Fingerprint != "" || got.Files != nil {
		t.Errorf("refused %v, fingerprint %q; want the checker code refused, no files and no fingerprint", got.Refused, got.Fingerprint)
	}
}

// unblocked is change on the fixture with its rule map dropped and its one
// blocked entry (two rules set wrapcheck differently) set apart, so that a plan
// of it is not refused over the entry; the blocked-entry test plans it as it
// is.
func unblocked(t *testing.T, change map[string]string) map[string]string {
	t.Helper()
	const layout = "language/go/rules/layout.yaml"
	text := filesBelow(t, fixtureBase)[layout]
	if !strings.Contains(text, "key: wrapcheck\n        value: false") {
		t.Fatalf("%s no longer holds the binding that conflicts", layout)
	}
	out := noMaps()
	out[layout] = strings.Replace(text, "key: wrapcheck\n        value: false", "key: unused\n        value: false", 1)
	for k, v := range change {
		out[k] = v
	}
	return out
}
