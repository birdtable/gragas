package coreapi_test

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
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
	w, root := releasableWorld(t, "repo", unblocked(t, nil), porttest.Repo{})
	p := w.Ports()
	ask := checkersAsk(t, root, coreapi.Releases{Contracts: p.Schema})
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
	w, root := releasableWorld(t, "repo", noMaps(), porttest.Repo{})
	p := w.Ports()
	got, err := coreapi.PlanRelease(t.Context(), p, checkersAsk(t, root, coreapi.Releases{Contracts: p.Schema}))
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if len(got.Refused) != 1 || got.Refused[0].Subject != "entry:golangci-lint config: wrapcheck" || !strings.Contains(got.Refused[0].Why, "a blocked entry: ") || !strings.HasSuffix(got.Refused[0].Why, ", or retire one binding") || got.Fingerprint != "" {
		t.Errorf("refused %v, fingerprint %q; want the one blocked entry and no fingerprint", got.Refused, got.Fingerprint)
	}
}

// TestAPlanOfASettledConflictIsRefused: a decision that names
// the winner makes check green, and the release is refused all the same, since
// its bundle would not say which rule ships. It says what to do, and nothing is
// written. Risk: a rulebook green at its author's whose release holds a conflict
// no project can settle.
func TestAPlanOfASettledConflictIsRefused(t *testing.T) {
	t.Parallel()
	w, root := releasableWorld(t, "repo", settledFixture(t), porttest.Repo{})
	p := w.Ports()
	got, err := coreapi.PlanRelease(t.Context(), p, checkersAsk(t, root, coreapi.Releases{Contracts: p.Schema}))
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if len(got.Bundle.Conflicts) != 0 {
		t.Fatalf("the conflict is still open: %+v", got.Bundle.Conflicts)
	}
	want := model.BundleRefusal{Subject: "entry:golangci-lint config: wrapcheck",
		Why: "a settled conflict: golangci-lint config: wrapcheck is set differently by go.errors.1 and go.layout.2 (value, options)" +
			unsaid(got.Version) + "; give the rules the same value and options, or retire one binding"}
	if !slices.Equal(got.Refused, []model.BundleRefusal{want}) || got.Files != nil || got.Fingerprint != "" {
		t.Errorf("refused %+v, %d files, fingerprint %q; want %+v alone, no files and no fingerprint", got.Refused, len(got.Files), got.Fingerprint, want)
	}
	out := t.TempDir()
	if err := coreapi.WriteRelease(t.Context(), p, out, got); err == nil {
		t.Error("the refused plan was written")
	}
}

// unsaid is how the release says that the bundle of version holds a conflict and
// not its winner.
func unsaid(version string) string {
	return ", and the bundle of release " + version + " does not say which of them ships"
}

// settledFixture is the fixture with no rule map and a decision that names the
// winner of its one conflict.
func settledFixture(t *testing.T) map[string]string {
	t.Helper()
	const file, last = "decisions.yaml", "    text: Every form field has a label the reader can see.\n"
	text := filesBelow(t, fixtureBase)[file]
	if strings.Count(text, last) != 1 {
		t.Fatalf("%s no longer holds the decision to settle the conflict in", file)
	}
	out := noMaps()
	out[file] = strings.Replace(text, last, last+"    cites:\n      bindings: [\"go.errors.1 golangci-lint wrapcheck\"]\n", 1)
	return out
}

// TestAPlanOfUnreviewedCheckerCodeIsRefusedNotFailed: the writer's refusal of
// the bundle is the plan's, listed with its cause, and the plan is still made.
func TestAPlanOfUnreviewedCheckerCodeIsRefusedNotFailed(t *testing.T) {
	t.Parallel()
	planted := map[string]string{"checkers/wrapcheck-plugin/wrap.go": "package wrap\n"}
	// with the source as the fixture's review has it, the built code alone is
	// unreviewed, and its refusal names its digest
	alone := unreviewedPlan(t, nil)
	if len(alone.Refused) != 1 || alone.Refused[0].Subject != "checker code wrapcheck-plugin" {
		t.Fatalf("source reviewed, built code not: refused %v; want the built code alone", alone.Refused)
	}
	built := regexp.MustCompile("sha256:[0-9a-f]{64}").FindString(alone.Refused[0].Why)
	history := filesBelow(t, fixtureBase)["history.jsonl"]
	lines := strings.Split(strings.TrimSuffix(history, "\n"), "\n")
	reviewed := maps.Clone(planted)
	reviewed["history.jsonl"] = history + `{"entity":"checker:wrapcheck-plugin","format":3,"kind":"checker-review","number":17,"plan":"sha256:` + strings.Repeat("d", 64) +
		`","previous":"` + digest.Prefixed([]byte(lines[len(lines)-1])) + `","reviewed":"` + built + `","when":"2026-11-09T09:00:00Z","who":"sam"}` + "\n"

	got := unreviewedPlan(t, reviewed)
	if len(got.Refused) != 1 || got.Refused[0].Subject != "checker code wrapcheck-plugin" || got.Fingerprint != "" || got.Files != nil {
		t.Errorf("refused %v, fingerprint %q; want the checker code refused, no files and no fingerprint", got.Refused, got.Fingerprint)
	} else if strings.Contains(got.Refused[0].Why, built) {
		t.Errorf("refused %v; want the source's digest, not the reviewed build's", got.Refused)
	}
	if neither := unreviewedPlan(t, planted); len(neither.Refused) != 2 {
		t.Errorf("neither reviewed: refused %v; want the source and the built code", neither.Refused)
	}
}

// unreviewedPlan is the plan of the fixture with change, its second reviewer
// still asked for.
func unreviewedPlan(t *testing.T, change map[string]string) coreapi.ReleasePlan {
	t.Helper()
	w, root := releasableWorldAsAsked(t, "repo", unblocked(t, change), porttest.Repo{})
	p := w.Ports()
	got, err := coreapi.PlanRelease(t.Context(), p, checkersAsk(t, root, coreapi.Releases{Contracts: p.Schema}))
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	return got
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
	maps.Copy(out, change)
	return out
}
