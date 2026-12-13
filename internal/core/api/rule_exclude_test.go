package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// overlayIdentity is an overlay of fixture-parent 0.9.0, the pin the parent
// stand-in in testdata/parent answers, held to the content hash hash. The
// pin names no source, so the rulebook's name is its source.
func overlayIdentity(hash string) string {
	return `format: 3
name: house
version: 1.0.0
kind: overlay
licences:
  rules: CC-BY-4.0
language: en
extends:
  rulebook: fixture-parent
  version: 0.9.0
  content_hash: ` + hash + `
owners: [team-a]
`
}

const (
	exclusionsPath = "book/exclusions.yaml"
	historyPath    = "book/history.jsonl"
	// releasesCache is the fake world's releases cache, the folder its
	// Remote fetches a release into.
	releasesCache = "/cache/releases"
	// parentSource and parentTag are where fixture-parent 0.9.0 is fetched
	// from.
	parentSource = "fixture-parent"
	parentTag    = "v0.9.0"
)

// realContractSchemas are the contract's schema files as the Assets port
// holds them; ReadBundle reads its deprecations from them.
func realContractSchemas(t *testing.T) map[string]string {
	t.Helper()
	const dir = "../../host/assets/contract/schema/v2"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(path.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[contract.SchemaDir+"/v2/"+e.Name()] = string(b)
	}
	return out
}

// standIn is the bytes of the parent stand-in.
func standIn(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/parent/bundle.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// parentRelease is the tree of a release whose bundle is bundle, at the root
// of the tag; and the content hash that tree has, the fingerprint its
// maintainer gives.
func parentRelease(bundle string) (map[string]string, string) {
	files := map[string]string{coreapi.BundlePath: bundle}
	return files, porttest.TreeSum(files)
}

// overlayWorld is ruleWorld's book as an overlay of fixture-parent 0.9.0,
// with exclusions as its exclusions.yaml ("" for none). The parent's source
// holds its release with bundle as the bundle ("" for the stand-in), the
// identity is held to that release's content hash, and the releases cache
// holds nothing until a run fetches it.
func overlayWorld(t *testing.T, exclusions, bundle string) (*porttest.World, model.Root) {
	t.Helper()
	if bundle == "" {
		bundle = standIn(t)
	}
	tag, hash := parentRelease(bundle)
	return overlayWorldAt(t, exclusions, overlayIdentity(hash), tag)
}

// overlayWorldAt is overlayWorld with identity as the book's rulebook.yaml
// and tag as the files of the parent's release, nil for a source that holds
// no release.
func overlayWorldAt(t *testing.T, exclusions, identity string, tag map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(append(allSchemas(), "v3/exclusions.schema.json", "v2/document-bundle.schema.json")...)
	w.SeedAssets(realContractSchemas(t))
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	files := map[string]string{
		"book/rulebook.yaml": identity, "book/structure.yaml": ruleStructure,
		"book/language/go/rules/errors.yaml": bookRules,
	}
	if exclusions != "" {
		files[exclusionsPath] = exclusions
	}
	root := w.Seed("repo", files)
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	w.Seed(releasesCache, nil)
	if tag != nil {
		w.SeedRelease(parentSource, parentTag, tag)
	}
	return w, root
}

// cacheAsk is changeAsk with the world's releases cache.
func cacheAsk(root model.Root, cmd string) model.ChangeAsk {
	a := changeAsk(root, cmd)
	a.Cache = releasesCache
	return a
}

// applying is the overlay ask of a run with --apply, which fetches the
// parent when the cache does not hold it.
func applying(w *porttest.World, ask model.ChangeAsk) coreapi.OverlayAsk {
	return coreapi.OverlayAsk{ChangeAsk: ask, Contracts: w.Ports().Schema, Fetch: true}
}

// dryRun is the overlay ask of a run without --apply, which fetches nothing.
func dryRun(w *porttest.World, ask model.ChangeAsk) coreapi.OverlayAsk {
	return coreapi.OverlayAsk{ChangeAsk: ask, Contracts: w.Ports().Schema}
}

// cachedParent says whether the world's releases cache holds the parent's
// release.
func cachedParent(t *testing.T, w *porttest.World) bool {
	t.Helper()
	return cachedParentIn(t.Context(), t, w)
}

// cachedParentIn is cachedParent under the context of a test that holds one.
func cachedParentIn(ctx context.Context, t *testing.T, w *porttest.World) bool {
	t.Helper()
	_, err := cachedRoot(ctx, w.Ports().Medium, parentSource, parentTag)
	if errors.Is(err, port.ErrNotFetched) {
		return false
	} else if err != nil {
		t.Fatal(err)
	}
	return true
}

func excludeReq(id string) model.ExcludeRule { return model.ExcludeRule{ID: id, Why: why()} }

func includeReq(id string) model.IncludeRule {
	return model.IncludeRule{ID: id, Why: model.Why{New: &model.NewDecision{Slug: "decide-back", Title: "Back", Text: "It holds again."}}}
}

// TestIncludeLiftsTheExclusionAndKeepsTheRecord: lifted is added under the
// record, every line of it stays, and the history line takes it from active
// to retired.
func TestIncludeLiftsTheExclusionAndKeepsTheRecord(t *testing.T) {
	t.Parallel()
	w, root := overlayWorld(t, "", "")
	ctx := context.Background()
	c, ref, err := coreapi.RuleExclude(ctx, w.Ports(), applying(w, cacheAsk(root, "gragas rule exclude std.errors.4")), excludeReq("std.errors.4"))
	if out := applied(t, c, ref, err); out.Word != model.Done {
		t.Fatalf("exclude: %+v", out)
	}
	excluded := read(t, w, root, exclusionsPath)
	ask := cacheAsk(root, "gragas rule include std.errors.4")
	ask.Run = "run-3"
	c, ref, err = coreapi.RuleInclude(ctx, w.Ports(), applying(w, ask), includeReq("std.errors.4"))
	if out := applied(t, c, ref, err); out.Word != model.Done || out.Nothing {
		t.Fatalf("include: %+v", out)
	}
	lifted := read(t, w, root, exclusionsPath)
	want := excluded + "    lifted:\n      decision: decide-back\n      who: " + testWho + "\n      when: \"2026-11-08T10:00:00Z\"\n"
	if lifted != want {
		t.Errorf("exclusions:\n%s\nwant\n%s", lifted, want)
	}
	h := read(t, w, root, historyPath)
	if rows(h) != 2 || !strings.Contains(h, `"kind":"include"`) || !strings.Contains(h, `"before":{"status":"active"}`) || !strings.Contains(h, `"after":{"status":"retired"}`) {
		t.Errorf("history:\n%s", h)
	}
}

// TestExcludeFetchesTheParentThenWritesAndASecondRunReadsTheCache is the
// done-when's first line over the parent stand-in in its release: with the
// cache empty, a run with --apply fetches the parent, its plan says so
// first, and it writes the record and one history line; a second run reads
// the cache, fetches nothing, and has nothing to do. Planted failure: a
// plan that hides the fetch, or a second run that fetches again.
func TestExcludeFetchesTheParentThenWritesAndASecondRunReadsTheCache(t *testing.T) {
	t.Parallel()
	w, root := overlayWorld(t, "", "")
	ctx := context.Background()
	ask := cacheAsk(root, "gragas rule exclude std.errors.4")
	if cachedParent(t, w) {
		t.Fatal("the cache holds the parent before any run")
	}
	c, ref, err := coreapi.RuleExclude(ctx, w.Ports(), applying(w, ask), excludeReq("std.errors.4"))
	if err != nil || ref != nil {
		t.Fatalf("ref = %v, err = %v", ref, err)
	}
	shown, ok := c.Preview(ctx)
	if !ok || read(t, w, root, exclusionsPath) != "" {
		t.Fatalf("preview ok=%v, or the preview wrote", ok)
	}
	if len(shown.Plan.Sections) == 0 || shown.Plan.Sections[0].Title != "The parent fixture-parent 0.9.0" ||
		!slicesHas(shown.Plan.Sections[:1], "fetched release 0.9.0 of fixture-parent from fixture-parent into the releases cache, held to rulebook.yaml: extends.content_hash t2:") ||
		!slicesHas(shown.Plan.Sections[:1], "no withdrawn list was read") {
		t.Errorf("the plan does not name the fetch first: %+v", shown.Plan.Sections)
	}
	if !slicesHas(shown.Plan.Sections, "projects that pin house see std.errors.4 as excluded") {
		t.Errorf("the plan does not say what a consumer sees: %+v", shown.Plan.Sections)
	}
	if out := c.Apply(ctx, ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	if !cachedParent(t, w) {
		t.Error("the run with --apply did not keep the parent in the cache")
	}
	ex := read(t, w, root, exclusionsPath)
	if !strings.HasPrefix(ex, "format: 3\nexclusions:\n  - overlay: house\n    rule: std.errors.4\n    number: 1\n    decision: decide-it\n") || !strings.Contains(ex, `when: "2026-11-08T10:00:00Z"`) {
		t.Errorf("exclusions:\n%s", ex)
	}
	h := read(t, w, root, historyPath)
	if rows(h) != 1 || !strings.Contains(h, `"kind":"exclude"`) || !strings.Contains(h, `"entity":"exclusion:house/std.errors.4/1"`) || strings.Contains(h, `"before"`) {
		t.Errorf("history:\n%s", h)
	}
	// a dry run fetches nothing, so a plan it makes was read from the cache
	if _, ref, err := coreapi.RuleExclude(ctx, w.Ports(), dryRun(w, runTwo(ask)), model.ExcludeRule{ID: "std.errors.4"}); err != nil || ref != nil {
		t.Errorf("a dry run over the cache: ref = %v, err = %v", ref, err)
	}
	again, ref, err := coreapi.RuleExclude(ctx, w.Ports(), applying(w, runTwo(ask)), model.ExcludeRule{ID: "std.errors.4"})
	if out := applied(t, again, ref, err); out.Word != model.Done || !out.Nothing {
		t.Errorf("the second run ended %q nothing=%v (%v)", out.Word, out.Nothing, out.Cause)
	}
	if read(t, w, root, exclusionsPath) != ex || read(t, w, root, historyPath) != h {
		t.Error("the second run wrote")
	}
}

// TestASecondRunSaysItReadTheCacheAndFetchedNothing: once the cache holds
// the parent, the plan of a run with --apply says it was read from the
// cache and nothing was fetched.
func TestASecondRunSaysItReadTheCacheAndFetchedNothing(t *testing.T) {
	t.Parallel()
	w, root := overlayWorld(t, "", "")
	ctx := context.Background()
	if _, err := release.Fetch(ctx, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache, release.Want{Source: parentSource, Version: "0.9.0", ContentHash: standInHash(t)}, nil); err != nil {
		t.Fatal(err)
	}
	c, ref, err := coreapi.RuleExclude(ctx, w.Ports(), applying(w, cacheAsk(root, "gragas rule exclude std.errors.4")), excludeReq("std.errors.4"))
	if err != nil || ref != nil {
		t.Fatalf("ref = %v, err = %v", ref, err)
	}
	shown, ok := c.Preview(ctx)
	if !ok || !slicesHas(shown.Plan.Sections[:1], "read from the releases cache, held to rulebook.yaml: extends.content_hash t2:") || !slicesHas(shown.Plan.Sections[:1], "; nothing was fetched") {
		t.Errorf("the plan of a run over the cache: %+v", shown.Plan.Sections)
	}
}

// standInHash is the content hash of the parent stand-in's release.
func standInHash(t *testing.T) string {
	t.Helper()
	_, h := parentRelease(standIn(t))
	return h
}

// TestADryRunFetchesNothingAndNamesTheFetchAsItsFirstStep: without
// --apply, a parent the cache does not hold ends not ready, the message
// names the fetch the plan would make first, the next line is the same
// command with --apply, and the cache still holds nothing. Planted failure:
// a dry run that fetches.
func TestADryRunFetchesNothingAndNamesTheFetchAsItsFirstStep(t *testing.T) {
	t.Parallel()
	w, root := overlayWorld(t, "", "")
	ask := cacheAsk(root, "gragas rule exclude std.errors.4")
	c, ref, err := coreapi.RuleExclude(context.Background(), w.Ports(), dryRun(w, ask), excludeReq("std.errors.4"))
	if c != nil || ref != nil || !errors.Is(err, coreapi.ErrNotReady) || !errors.Is(err, port.ErrNotFetched) {
		t.Fatalf("change=%v ref=%v err=%v; want not ready, not fetched", c, ref, err)
	}
	if !strings.Contains(err.Error(), "the first step of the plan is to fetch release 0.9.0 of fixture-parent from fixture-parent, held to rulebook.yaml: extends.content_hash "+standInHash(t)) {
		t.Errorf("err = %v; want the fetch named as the first step", err)
	}
	if got := coreapi.NextOf(err, "gragas validate"); got != ask.Applies {
		t.Errorf("next = %q; want the same command with --apply, %q", got, ask.Applies)
	}
	if cachedParent(t, w) {
		t.Error("a dry run fetched the parent")
	}
}

// TestAParentWithoutThePinsHashIsRefusedAndNothingIsCached: a release
// whose content hash is not the pin's is refused naming the mismatch, the
// plan writes nothing, and the cache keeps nothing of it. Planted failure:
// the hash not compared, or the refused release left in the cache.
func TestAParentWithoutThePinsHashIsRefusedAndNothingIsCached(t *testing.T) {
	t.Parallel()
	tag, _ := parentRelease(standIn(t))
	_, other := parentRelease("{}\n")
	w, root := overlayWorldAt(t, "", overlayIdentity(other), tag)
	c, ref, err := coreapi.RuleExclude(context.Background(), w.Ports(), applying(w, cacheAsk(root, "gragas rule exclude std.errors.4")), excludeReq("std.errors.4"))
	if err != nil || c != nil || ref == nil || ref.Word() != model.Refused {
		t.Fatalf("change=%v ref=%v err=%v; want refused", c, ref, err)
	}
	if !strings.Contains(ref.Observed(), "parent not fetched: fixture-parent 0.9.0: refused ("+string(release.HashMismatch)+")") || !strings.Contains(ref.Hint(), "rulebook.yaml: extends.content_hash") {
		t.Errorf("refusal = %q, hint %q; want the mismatch and the pin named", ref.Observed(), ref.Hint())
	}
	if cachedParent(t, w) || read(t, w, root, exclusionsPath) != "" || read(t, w, root, historyPath) != "" {
		t.Error("a refused parent was cached, or the plan wrote")
	}
}

// TestReasonFindsAParentNotReadyUnderAWrap: a parent error still matches
// ErrNotReady and keeps its bare sentence when a caller wraps it.
func TestReasonFindsAParentNotReadyUnderAWrap(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("plan: %w", &coreapi.ParentError{Msg: "parent not fetched: p 1.0.0", Next: "gragas x --apply"})
	if !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("%v does not match ErrNotReady", err)
	}
	if got := coreapi.Reason(err); got != "parent not fetched: p 1.0.0" {
		t.Errorf("Reason = %q, want the parent's sentence alone", got)
	}
	if got := coreapi.NextOf(err, "gragas validate"); got != "gragas x --apply" {
		t.Errorf("NextOf = %q, want the parent's own next line", got)
	}
	if got := coreapi.NextOf(errors.New("x"), "gragas validate"); got != "gragas validate" {
		t.Errorf("NextOf of another error = %q, want the caller's", got)
	}
}

// TestAParentThatCannotBeReadIsNotReadyNamingThePin: no cache folder, no
// git, and a source that does not hold the release all end not ready naming
// the pin, and nothing is planned or cached. A source that holds it makes
// the same command succeed.
func TestAParentThatCannotBeReadIsNotReadyNamingThePin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, tc := range map[string]struct {
		world func(t *testing.T) (*porttest.World, model.Root)
		ask   func(model.Root) model.ChangeAsk
		says  string
	}{
		"no cache folder": {func(t *testing.T) (*porttest.World, model.Root) {
			t.Helper()
			return overlayWorld(t, "", "")
		},
			func(r model.Root) model.ChangeAsk { return changeAsk(r, "gragas rule exclude std.errors.4") }, "no cache folder"},
		"no git": {func(t *testing.T) (*porttest.World, model.Root) {
			t.Helper()
			w, root := overlayWorld(t, "", "")
			w.RemoteMissing()
			return w, root
		}, func(r model.Root) model.ChangeAsk { return cacheAsk(r, "gragas rule exclude std.errors.4") }, "this run has none"},
		"a source without the release": {func(t *testing.T) (*porttest.World, model.Root) {
			t.Helper()
			w, root := overlayWorldAt(t, "", overlayIdentity(standInHash(t)), nil)
			w.SeedRelease(parentSource, "v0.8.0", map[string]string{})
			return w, root
		}, func(r model.Root) model.ChangeAsk { return cacheAsk(r, "gragas rule exclude std.errors.4") }, "v0.9.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := tc.world(t)
			c, ref, err := coreapi.RuleExclude(ctx, w.Ports(), applying(w, tc.ask(root)), excludeReq("std.errors.4"))
			if c != nil || ref != nil || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "parent not fetched: fixture-parent 0.9.0: ") || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("change=%v ref=%v err=%v", c, ref, err)
			}
			if got := coreapi.Reason(err); !strings.HasPrefix(got, "parent not fetched: fixture-parent 0.9.0: ") {
				t.Errorf("Reason = %q, want the sentence without its closing word", got)
			}
			_, _, err = coreapi.RuleInclude(ctx, w.Ports(), applying(w, tc.ask(root)), includeReq("std.errors.3"))
			if !errors.Is(err, coreapi.ErrNotReady) {
				t.Errorf("include: %v", err)
			}
		})
	}
	w, root := overlayWorld(t, "", "")
	c, ref, err := coreapi.RuleExclude(ctx, w.Ports(), applying(w, cacheAsk(root, "gragas rule exclude std.errors.4")), excludeReq("std.errors.4"))
	if out := applied(t, c, ref, err); out.Word != model.Done {
		t.Errorf("seeded: %+v", out)
	}
}

// TestAPinThatIsNotAVersionIsNeverFetched: a version that climbs, is empty
// or is no major.minor.patch ends not ready before anything is fetched.
func TestAPinThatIsNotAVersionIsNeverFetched(t *testing.T) {
	t.Parallel()
	tag, hash := parentRelease(standIn(t))
	for _, v := range []string{"../../x", "0.9", "0..9.0", ".0.9.0", "0.9.0.", "0.9.0/..", "", "1.2.3-rc.1"} {
		ident := strings.Replace(overlayIdentity(hash), "version: 0.9.0", "version: \""+v+"\"", 1)
		w, root := overlayWorldAt(t, "", ident, tag)
		_, _, err := coreapi.RuleExclude(context.Background(), w.Ports(), applying(w, cacheAsk(root, "gragas rule exclude std.errors.4")), excludeReq("std.errors.4"))
		if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "which is not a version") {
			t.Errorf("version %q: %v", v, err)
		}
		if cachedParent(t, w) {
			t.Errorf("version %q: a release was fetched", v)
		}
	}
}

// TestABundleThatIsNotOneIsAnErrorAndPlansNothing: a release that holds to
// its hash is still less-trusted data; ReadBundle holds its bundle to the
// contract before a rule of it is read.
func TestABundleThatIsNotOneIsAnErrorAndPlansNothing(t *testing.T) {
	t.Parallel()
	w, root := overlayWorld(t, "", "{\"contract\":\""+model.ContractVersion+"\",\"rules\":5}\n")
	c, ref, err := coreapi.RuleExclude(context.Background(), w.Ports(), applying(w, cacheAsk(root, "gragas rule exclude std.errors.4")), excludeReq("std.errors.4"))
	if c != nil || ref != nil || err == nil || errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "the bundle of the parent fixture-parent 0.9.0 in the releases cache") {
		t.Errorf("change=%v ref=%v err=%v", c, ref, err)
	}
	fw, froot := overlayWorld(t, "", "")
	if _, _, err := coreapi.RuleExclude(context.Background(), fw.Ports(), coreapi.OverlayAsk{ChangeAsk: cacheAsk(froot, "gragas rule exclude std.errors.4"), Fetch: true}, excludeReq("std.errors.4")); err == nil || !strings.Contains(err.Error(), "reads no contract document") {
		t.Errorf("a build with no contract schemas read the bundle: %v", err)
	}
}

// TestTheRefusalsOfExcludeAndIncludeEndOnTheirWords: a base is refused, a
// rule the parent lacks is refused, include of a rule not excluded is usage,
// and include of a rule the parent retired is not ready.
func TestTheRefusalsOfExcludeAndIncludeEndOnTheirWords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	open5 := "format: 3\nexclusions:\n  - overlay: house\n    rule: std.errors.5\n    number: 1\n    decision: decide-it\n    who: team-a\n    when: \"2026-11-01T10:00:00Z\"\n"
	w, root := overlayWorld(t, open5, "")
	for name, tc := range map[string]struct {
		run  func() (*coreapi.Change, *model.Refusal, error)
		word model.Word
		says string
	}{
		"exclude a rule the parent lacks": {func() (*coreapi.Change, *model.Refusal, error) {
			return coreapi.RuleExclude(ctx, w.Ports(), applying(w, cacheAsk(root, "x")), excludeReq("std.errors.9"))
		}, model.Refused, "not in the parent fixture-parent 0.9.0"},
		"include a rule not excluded": {func() (*coreapi.Change, *model.Refusal, error) {
			return coreapi.RuleInclude(ctx, w.Ports(), applying(w, cacheAsk(root, "x")), includeReq("std.errors.1"))
		}, model.Usage, "is not excluded by house"},
		"include a rule the parent retired": {func() (*coreapi.Change, *model.Refusal, error) {
			return coreapi.RuleInclude(ctx, w.Ports(), applying(w, cacheAsk(root, "x")), includeReq("std.errors.5"))
		}, model.NotReady, "retired in fixture-parent 0.9.0"},
	} {
		c, ref, err := tc.run()
		if err != nil || c != nil || ref == nil || ref.Word() != tc.word || ref.Hint() == "" || !strings.Contains(ref.Observed(), tc.says) {
			t.Errorf("%s: change=%v ref=%v err=%v", name, c, ref, err)
		}
	}
	bw, broot := ruleWorld(t)
	c, ref, err := coreapi.RuleExclude(ctx, bw.Ports(), coreapi.OverlayAsk{ChangeAsk: changeAsk(broot, "x"), Contracts: bw.Ports().Schema}, excludeReq("std.errors.1"))
	if err != nil || c != nil || ref == nil || ref.Word() != model.Refused || !strings.Contains(ref.Observed(), "only an overlay can exclude") {
		t.Errorf("a base: change=%v ref=%v err=%v", c, ref, err)
	}
}

func slicesHas(sections []model.Section, part string) bool {
	for _, s := range sections {
		for _, l := range s.Lines {
			if strings.Contains(l, part) {
				return true
			}
		}
	}
	return false
}
