package coreapi_test

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// noMaps drops the fixture's rule map, whose parent import is a release no
// test here seeds.
func noMaps() map[string]string { return map[string]string{"rulemap/fixture-other.yaml": ""} }

// planAsk is the ask for the base fixture at root, the release it writes
// named as the apply names it.
func planAsk(t *testing.T, root model.Root, rs coreapi.Releases) coreapi.ReleaseAsk {
	t.Helper()
	doc := fixtureBundleDoc(t)
	data, err := os.ReadFile("../../host/assets/release/actions.json")
	if err != nil {
		t.Fatal(err)
	}
	actions, err := release.ReadActions(data)
	if err != nil {
		t.Fatalf("the embedded action table: %v", err)
	}
	return coreapi.ReleaseAsk{
		Root: root, Engine: string(doc.Versions.Engine), Date: string(doc.Release.Date), Releases: rs,
		Actions: actions,
		Named:   []string{"release/", "rulebook.yaml", "history.jsonl"},
	}
}

// TestAFirstReleaseIsPlannedWithTheVersionIdentityDeclares: with no release
// tag the plan is a first release, never typed a version, and is the same
// plan, digest included, when it is made twice over equal inputs.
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
		t.Errorf("plan = first %v, nothing %v, previous %q, level %q; want a first release with no previous and no bump", got.First, got.Nothing, got.Previous, got.Level)
	}
	if want := string(doc.Release.Version); got.Version != want || got.Tag != "v"+want {
		t.Errorf("version %q, tag %q; want the declared %q and its tag", got.Version, got.Tag, want)
	}
	if len(got.Refused) != 0 || got.Digest == "" || !strings.HasPrefix(got.Digest, "sha256:") {
		t.Errorf("refused %v, digest %q; want none refused and a digest", got.Refused, got.Digest)
	}
	again, err := coreapi.PlanRelease(t.Context(), p, ask)
	if err != nil || again.Digest != got.Digest {
		t.Errorf("a second plan: digest %q, %v; want %q, the first's", again.Digest, err, got.Digest)
	}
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
	if len(got.Refused) != 1 || got.Refused[0].Subject != "entry:golangci-lint config: wrapcheck" || !strings.Contains(got.Refused[0].Why, "a blocked entry") || got.Digest != "" {
		t.Errorf("refused %v, digest %q; want the one blocked entry and no digest", got.Refused, got.Digest)
	}
}

// TestAPlanIsRefusedOverATreeThatDiffersOutsideTheNamedPaths: a tracked file
// changed since the last commit, and no path the release writes, refuses it;
// one under a named path does not.
func TestAPlanIsRefusedOverATreeThatDiffersOutsideTheNamedPaths(t *testing.T) {
	t.Parallel()
	committed := map[string]string{"notes.md": "old\n", "release/bundle.json": "{}\n"}
	repo := porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Commit: "c-head", Files: committed}}}
	for name, c := range map[string]struct {
		change map[string]string
		want   []string
	}{
		"outside": {map[string]string{"notes.md": "new\n"}, []string{"notes.md"}},
		"named":   {map[string]string{"notes.md": "old\n", "release/bundle.json": "{\"a\":1}\n"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, root := fixtureWorldIn(t, "repo", unblocked(t, c.change), repo)
			got, err := coreapi.PlanRelease(t.Context(), p, planAsk(t, root, coreapi.Releases{Contracts: p.Schema}))
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			var subjects []string
			for _, r := range got.Refused {
				subjects = append(subjects, r.Subject)
			}
			if !slices.Equal(subjects, c.want) {
				t.Errorf("refused %v, want %v", subjects, c.want)
			}
			if c.want != nil && got.Digest != "" {
				t.Errorf("a refused plan carries digest %q, want none", got.Digest)
			}
		})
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
	if len(got.Refused) != 1 || got.Refused[0].Subject != "checker code wrapcheck-plugin" || got.Digest != "" {
		t.Errorf("refused %v, digest %q; want the checker code refused and no digest", got.Refused, got.Digest)
	}
}

// unblocked is change on the fixture with its rule map dropped and its one
// blocked entry (two rules set wrapcheck differently) set apart, so that a plan
// of it is not refused over the entry; the first test below plans it as it is.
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
