package coreapi_test

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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
	return coreapi.ReleaseAsk{
		Root: root, Engine: string(doc.Versions.Engine), Date: string(doc.Release.Date), Releases: rs,
		Actions: data,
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
		t.Fatalf("plan = first %v, nothing %v, previous %q, level %q; want a first release with no previous and no bump", got.First, got.Nothing, got.Previous, got.Level)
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
	base := map[string]string{"notes.md": "old\n", "release/bundle.json": "{}\n"}
	committed := fixtureFiles(t, unblocked(t, base))
	const lacking = "language/web/rules/forms.yaml"
	for name, c := range map[string]struct {
		change map[string]string
		want   []string
	}{
		"clean":                         {nil, nil},
		"outside":                       {map[string]string{"notes.md": "new\n"}, []string{"notes.md"}},
		"named":                         {map[string]string{"release/bundle.json": "{\"a\":1}\n"}, nil},
		"the repository's own folder":   {map[string]string{".git/HEAD": "ref: refs/heads/main\n", ".GIT./index": "x\n"}, nil},
		"a nested .git folder":          {map[string]string{"checkers/wrapcheck-plugin/.git/config": "x\n"}, []string{"checker code wrapcheck-plugin", "checkers/wrapcheck-plugin/.git/config"}},
		"a new file":                    {map[string]string{"notes2.md": "x\n"}, []string{"notes2.md"}},
		"a rule file the history lacks": {nil, []string{lacking}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			head := maps.Clone(committed)
			if name == "a rule file the history lacks" {
				delete(head, lacking) // on disk, and not in the history
			}
			repo := porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Commit: "c-head", Files: head}}}
			work := maps.Clone(base)
			maps.Copy(work, c.change)
			p, root := fixtureWorldIn(t, "repo", unblocked(t, work), repo)
			p.Tree = everyOnly{p.Tree}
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
			if (c.want != nil) != (got.Digest == "") {
				t.Errorf("digest %q with refusals %v: a refused plan has none and a clean one has one", got.Digest, c.want)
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

// TestALaterReleaseIsPlannedFromTheLastTagsBundle: with a release tag the plan
// is not a first release, holds the version it is bumped to above the tag, and
// has nothing to release when no entry differs from the bundle at the tag, and
// is a plan of a change when one does.
func TestALaterReleaseIsPlannedFromTheLastTagsBundle(t *testing.T) {
	t.Parallel()
	const layout = "language/go/rules/layout.yaml"
	p0, root0 := fixtureWorldIn(t, "repo", unblocked(t, nil), porttest.Repo{})
	first, err := coreapi.PlanRelease(t.Context(), p0, planAsk(t, root0, coreapi.Releases{Contracts: p0.Schema}))
	if err != nil || len(first.Refused) != 0 {
		t.Fatalf("the first plan: %v, refused %v", err, first.Refused)
	}
	body, err := coreapi.EncodeBundle(p0, first.Bundle, p0.Schema)
	if err != nil {
		t.Fatalf("encode the first bundle: %v", err)
	}
	tag := first.Tag
	files, _ := parentRelease(string(body))
	text := unblocked(t, nil)[layout]
	reworded := strings.Replace(text, "Put every package in one folder of its own.", "Put each package in a folder of its own.", 1)
	if reworded == text {
		t.Fatalf("%s no longer holds the statement the test rewords", layout)
	}
	for name, c := range map[string]struct {
		change  map[string]string
		nothing bool
	}{
		"nothing changed": {nil, true},
		"a rule reworded": {map[string]string{layout: reworded}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := porttest.Repo{Tags: map[string]porttest.Rev{tag: {Commit: "c-" + tag, Files: files}}}
			w, root := fixtureWorldOf(t, "repo", unblocked(t, c.change), repo)
			w.Seed(releasesCache, nil)
			w.SeedAnnotatedRelease(string(root), tag, "release", files)
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), planAsk(t, root, releaseAsk(w)))
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			if got.First || got.Previous != first.Version || got.Nothing != c.nothing {
				t.Errorf("plan = first %v, previous %q, nothing %v; want a later release from %q, nothing %v", got.First, got.Previous, got.Nothing, first.Version, c.nothing)
			}
			if c.nothing {
				if got.Digest != "" || got.Version != "" {
					t.Errorf("a plan of nothing carries version %q and digest %q, want neither", got.Version, got.Digest)
				}
				return
			}
			if model.CompareVersions(got.Version, first.Version) <= 0 || got.Tag != "v"+got.Version || got.Level == "" || got.Bundle.Release.Version != got.Version {
				t.Errorf("version %q, tag %q, level %q; want a version above %q, its tag, and a level", got.Version, got.Tag, got.Level, first.Version)
			}
			if len(got.Refused) != 0 || got.Digest == "" {
				t.Errorf("refused %v, digest %q; want none refused and a digest", got.Refused, got.Digest)
			}
		})
	}
}

// everyOnly is a tree that lists as the disk does: every file, and no other
// scope, since the disk cannot say which files a history holds.
type everyOnly struct{ port.Tree }

func (t everyOnly) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	if scope != model.Every {
		return nil, fmt.Errorf("list %q: the disk lists only %s files, not %s ones", dir, model.Every, scope)
	}
	return t.Tree.List(root, dir, scope)
}
