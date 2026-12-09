package coreapi_test

import (
	"context"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// parentReleases is the releases a rulebook command reads its parent by,
// over the world's releases cache.
func parentReleases(w *porttest.World) coreapi.Releases {
	return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
}

// TestFetchParentPlansWithoutFetchingThenFetchesTheParentResolveReads: in a
// rulebook whose parent the releases cache does not hold, the plan names the
// pin and fetches nothing, and resolve ends not ready naming the fetch; the
// fetch places the release, after which resolve reads two layers and a second
// fetch, or the plan, finds it held. Risk: a plan that fetches, a fetch by a
// second path that resolve does not read, or a line to type that fetches
// nothing.
func TestFetchParentPlansWithoutFetchingThenFetchesTheParentResolveReads(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	plan, err := coreapi.FetchParentPlan(ctx, w.Ports(), root, parentReleases(w))
	if err != nil || plan.State != model.FetchMissing || !plan.Parent || plan.Rulebook != "fixture-parent" || plan.Version != "0.9.0" || plan.ContentHash != standInHash(t) {
		t.Fatalf("plan = %+v, %v; want the parent pin, missing", plan, err)
	}
	if !strings.HasSuffix(plan.Pin, "rulebook.yaml") {
		t.Errorf("the plan names %q as the pin, want the rulebook's rulebook.yaml", plan.Pin)
	}
	if cachedParent(t, w) {
		t.Fatal("the plan fetched the parent")
	}
	ask := coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema}
	_, err = coreapi.ResolveChain(ctx, w.Ports(), root, ask)
	if got := coreapi.NextOf(err, ""); got != coreapi.FetchParentLine {
		t.Errorf("resolve before the fetch: next %q (err %v), want %q", got, err, coreapi.FetchParentLine)
	}

	got, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || got.State != model.FetchPlaced || !cachedParent(t, w) {
		t.Fatalf("fetch = %+v, %v; want the parent placed in the cache", got, err)
	}
	r, err := coreapi.ResolveChain(ctx, w.Ports(), root, ask)
	if err != nil || strings.Join(r.Resolved.Layers, ",") != "fixture-parent,house" {
		t.Fatalf("resolve after the fetch: %v, %v; want the parent then the overlay", r.Resolved.Layers, err)
	}
	again, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	if err != nil || again.State != model.FetchHeld {
		t.Errorf("a second fetch = %+v, %v; want held", again, err)
	}
	plan, err = coreapi.FetchParentPlan(ctx, w.Ports(), root, parentReleases(w))
	if err != nil || plan.State != model.FetchHeld {
		t.Errorf("the plan once fetched = %+v, %v; want held", plan, err)
	}
}

// TestFetchParentRefusesAReleaseAtAnotherHashAndKeepsNothing: a parent
// whose release does not hold to the pin's content hash is refused, the hint
// naming the pin's field and the line to run once it is mended, and the cache
// keeps nothing; the plan, which reads the cache alone, finds it missing.
// Risk: a release kept at another hash than the pin's.
func TestFetchParentRefusesAReleaseAtAnotherHashAndKeepsNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tag, _ := parentRelease(standIn(t) + "\n")
	w, root := completedWith(t, tag)
	plan, err := coreapi.FetchParentPlan(ctx, w.Ports(), root, parentReleases(w))
	if err != nil || plan.State != model.FetchMissing {
		t.Errorf("plan = %+v, %v; want missing", plan, err)
	}
	_, err = coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	ref, ok := coreapi.AsRefusal(err)
	if !ok || ref.Word() != model.Refused || !strings.Contains(ref.Hint(), "extends.content_hash") || !strings.Contains(ref.Hint(), coreapi.FetchParentLine) {
		t.Fatalf("fetch of a release at another hash: %v; want a refusal naming the pin", err)
	}
	if cachedParent(t, w) {
		t.Error("a refused release was kept")
	}
}

// TestFetchParentOfARulebookWithNoParentHasNothingToFetch: a rulebook that
// extends none is FetchNone, with and without --apply. Risk: a fetch that
// ends not ready in a rulebook with nothing to fetch.
func TestFetchParentOfARulebookWithNoParentHasNothingToFetch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("book", map[string]string{
		"rulebook.yaml": bookIdentity, "structure.yaml": ruleStructure,
		"language/go/rules/errors.yaml": bookRules, "language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	})
	w.Seed(releasesCache, nil)
	for name, op := range map[string]func(context.Context, *porttest.World, model.Root) (model.Fetch, error){
		"plan": func(ctx context.Context, w *porttest.World, r model.Root) (model.Fetch, error) {
			return coreapi.FetchParentPlan(ctx, w.Ports(), r, parentReleases(w))
		},
		"apply": func(ctx context.Context, w *porttest.World, r model.Root) (model.Fetch, error) {
			return coreapi.FetchParent(ctx, w.Ports(), r, parentReleases(w), coreapi.FetchAsk{})
		},
	} {
		if got, err := op(ctx, w, root); err != nil || got.State != model.FetchNone || got.Rulebook != "" {
			t.Errorf("%s: %+v, %v; want nothing to fetch", name, got, err)
		}
	}
}

// TestValidatesNoticeOfAParentNotFetchedNamesTheFetch: validate, which reads
// the releases cache alone, notes a parent the cache does not hold with
// gragas fetch --apply as its fix; with no git, which no fetch mends, the
// notice names no fix. Risk: a notice that leaves the person to find the
// command that fetches, or one that names a fetch that cannot run.
func TestValidatesNoticeOfAParentNotFetchedNamesTheFetch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	noGit, groot := completed(t)
	noGit.RemoteMissing()
	for name, tc := range map[string]struct {
		w    *porttest.World
		root model.Root
		fix  bool
	}{"an empty cache": {w, root, true}, "no git": {noGit, groot, false}} {
		v, err := coreapi.ValidateReleased(ctx, tc.w.Ports(), tc.root, "", parentReleases(tc.w))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := parentNotices(v)
		if len(got) != 1 || strings.HasSuffix(got[0], "(fix: "+coreapi.FetchParentLine+")") != tc.fix {
			t.Errorf("%s: notices = %q, want one naming the fix %v", name, got, tc.fix)
		}
	}
}

// TestFetchParentRefusesAPinWithNoContentHashPlanAndApplyAlike: a rulebook
// whose extends has no content_hash, with nothing in the releases cache, is
// refused by the plan as by --apply, in the same words, naming the pin's
// field and the line to run once it is mended, and nothing is fetched. The
// identity schema allows such a pin, so validate, which needs no release,
// gives the plain notice of a parent not fetched, naming no fetch, while
// resolve, which needs the parent, names the refusal, not gragas fetch
// --apply. Once the cache holds the release, validate refuses the empty hash,
// as main does. Risk: a plan, a notice or a not-ready line that names a
// fetch --apply refuses, or validate other than main for such a pin.
func TestFetchParentRefusesAPinWithNoContentHashPlanAndApplyAlike(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, _ := completed(t)
	noHash := strings.Replace(overlayIdentity("HASH"), "  content_hash: HASH\n", "", 1)
	root := w.Seed("book", map[string]string{
		"rulebook.yaml": noHash, "structure.yaml": ruleStructure,
		"language/go/rules/errors.yaml": bookRules, "language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	})
	_, planErr := coreapi.FetchParentPlan(ctx, w.Ports(), root, parentReleases(w))
	_, applyErr := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	for name, err := range map[string]error{"plan": planErr, "apply": applyErr} {
		ref, ok := coreapi.AsRefusal(err)
		if !ok || ref.Word() != model.Refused || !strings.Contains(ref.Observed(), "hash-empty") ||
			!strings.Contains(ref.Hint(), "extends.content_hash") || !strings.Contains(ref.Hint(), coreapi.FetchParentLine) {
			t.Errorf("%s of a pin with no content hash: %v; want refused (hash-empty), naming the pin", name, err)
		}
	}
	if planErr != nil && applyErr != nil && planErr.Error() != applyErr.Error() {
		t.Errorf("the plan says %q, the apply %q; want the same words", planErr, applyErr)
	}
	if cachedParent(t, w) {
		t.Error("a pin with no content hash was fetched")
	}
	v, err := coreapi.ValidateReleased(ctx, w.Ports(), root, "", parentReleases(w))
	if err != nil {
		t.Fatal(err)
	}
	if n := parentNotices(v); len(parentRefusals(v)) != 0 || len(n) != 1 || !strings.Contains(n[0], plainNotice) ||
		strings.Contains(n[0], coreapi.FetchParentLine) {
		t.Errorf("validate: findings %+v, notices %q; want the plain notice, naming no fetch", v.Findings, n)
	}
	ask := coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema}
	_, err = coreapi.ResolveChain(ctx, w.Ports(), root, ask)
	if !coreapi.RefusedRelease(err) || !strings.Contains(err.Error(), "refused (hash-empty)") || coreapi.NextOf(err, "") == coreapi.FetchParentLine {
		t.Errorf("resolve: %v, next %q; want the refusal named, not %s", err, coreapi.NextOf(err, ""), coreapi.FetchParentLine)
	}
	// The cache holds the release, fetched for a pin with its hash: validate
	// gives main's finding, the empty hash refused, and no notice.
	if _, err := release.Fetch(ctx, w.Ports().Remote, w.Ports().Tree, releasesCache, release.Want{Source: parentSource, Version: "0.9.0", ContentHash: standInHash(t)}, nil); err != nil {
		t.Fatal(err)
	}
	v, err = coreapi.ValidateReleased(ctx, w.Ports(), root, "", parentReleases(w))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentRefusals(v); len(got) != 1 || !strings.Contains(got[0].Msg, "refused (hash-empty)") ||
		!strings.Contains(got[0].Fix, "extends.content_hash") || len(parentNotices(v)) != 0 {
		t.Errorf("validate with the release held: findings %+v, notices %q; want one finding naming the empty hash and the field", v.Findings, parentNotices(v))
	}
}

// TestFetchParentKeepsTheDayInTheRulebooksStateFileOnlyWhenItDiffers: a parent
// placed makes the day the state file's last fetch and leaves the rows it
// holds; a file that already says that day keeps its bytes; a parent held,
// which reached no source, and an ask with no state file or no day write
// nothing. Risk: a state file rewritten by every fetch, a held fetch that
// claims a read it did not make, or a day guessed.
func TestFetchParentKeepsTheDayInTheRulebooksStateFileOnlyWhenItDiffers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tag, _ := parentRelease(standIn(t))
	day := func(d string) coreapi.FetchAsk {
		return coreapi.FetchAsk{State: stateFile, Today: func() string { return d }}
	}
	rows := "format: 1\nlast_fetch: \"2026-11-20\"\nwithdrawn:\n  - \"0.8.0\"\ntools:\n  - name: golangci-lint\n    version: 2.1.6\n    tested: true\n"
	// hand-written, in a form the renderer does not write
	const same = "# this machine\nformat: 1\nlast_fetch: \"2026-12-09\"\n"

	w, root := completedWith(t, tag)
	got, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), day("2026-12-09"))
	if now, _ := w.File(root, stateFile); err != nil || got.State != model.FetchPlaced || !strings.Contains(now, "2026-12-09") {
		t.Fatalf("placed with no file: %+v, %v, file %q; want the day kept", got, err, now)
	}
	held, _ := w.File(root, stateFile)
	got, err = coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), day("2026-12-10"))
	if now, _ := w.File(root, stateFile); err != nil || got.State != model.FetchHeld || now != held {
		t.Errorf("a held parent: %+v, %v, file %q; want %q untouched", got, err, now, held)
	}

	w, root = completedHolding(t, tag, map[string]string{stateFile: rows})
	if _, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), day("2026-12-09")); err != nil {
		t.Fatal(err)
	}
	now, _ := w.File(root, stateFile)
	for _, want := range []string{"2026-12-09", "0.8.0", "golangci-lint"} {
		if !strings.Contains(now, want) {
			t.Errorf("file %q lacks %q; want the day replaced and the rows kept", now, want)
		}
	}

	w, root = completedHolding(t, tag, map[string]string{stateFile: same})
	if _, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), day("2026-12-09")); err != nil {
		t.Fatal(err)
	}
	if now, _ := w.File(root, stateFile); now != same {
		t.Errorf("a file that says the day: %q; want its bytes kept", now)
	}

	for name, ask := range map[string]coreapi.FetchAsk{
		"no state file": {Today: func() string { return "2026-12-09" }},
		"no clock":      {State: stateFile},
		"no day":        {State: stateFile, Today: func() string { return "" }},
	} {
		w, root = completedWith(t, tag)
		if _, err := coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), ask); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if now, ok := w.File(root, stateFile); ok {
			t.Errorf("%s: wrote %q", name, now)
		}
	}

	w, root = completedHolding(t, tag, map[string]string{stateFile: "format: 99\n"})
	_, err = coreapi.FetchParent(ctx, w.Ports(), root, parentReleases(w), day("2026-12-09"))
	if _, ok := coreapi.AsRefusal(err); err == nil || ok {
		t.Errorf("a newer file: %v; want it not ready and left", err)
	}
	if now, _ := w.File(root, stateFile); now != "format: 99\n" {
		t.Errorf("a newer file was written over: %q", now)
	}
}
