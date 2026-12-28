package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// sinceBase checks a wired project whose files are now and whose merge base
// held base, nil for a clone with no merge base, in CI or on a person's
// machine.
func sinceBase(t *testing.T, now, base map[string]string, ci bool) model.ProjectCheck {
	t.Helper()
	w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), now, "go")
	repo := porttest.Repo{Index: now, Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: "head"}}
	if base != nil {
		repo.Bases = map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"}
		repo.Heads = map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}
	}
	w.SeedRepo(l.Root, repo)
	a := asked()
	a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
	a.BaseRef, a.CI = "origin/main", ci
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestNoMergeBaseFailsInCIAndIsPrintedElsewhere: with no merge base nothing
// that judged a must rule there can be compared.
// Risk: a comparison that wasn't made is read as green.
func TestNoMergeBaseFailsInCIAndIsPrintedElsewhere(t *testing.T) {
	t.Parallel()
	got := sinceBase(t, wired(), nil, true)
	f := ofKind(got, model.GateNotJudged)
	if len(f) != 1 || !f[0].Fails() || !strings.Contains(f[0].Msg, "no merge base") || !strings.Contains(f[0].Fix, "fetch the whole history") {
		t.Errorf("in CI: %+v", got.Findings)
	}
	if strings.Contains(f[0].Fix, coreapi.BaseRefVar) {
		t.Errorf("a ref is named, and the fix asks for one: %q", f[0].Fix)
	}
	fix := coreapi.BaseFix("", "no base ref is named")
	if !strings.Contains(fix, coreapi.BaseRefVar) || !strings.Contains(fix, "fetch-depth: 0") || strings.Contains(fix, "fetch the whole history") {
		t.Errorf("no ref is named: %q", fix)
	}
	if fix := coreapi.BaseFix("origin/main", "the history could not be opened: no .git"); strings.Contains(fix, "fetch") {
		t.Errorf("no history is read: %q", fix)
	}
	got = sinceBase(t, wired(), nil, false)
	said := 0
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "no merge base") {
			said++
		}
	}
	if len(ofKind(got, model.GateNotJudged)) != 0 || said != 1 {
		t.Errorf("on a person's machine: %+v %+v", got.Findings, got.NotChecked)
	}
}

// noSuchBase is a history whose clone lacks the base ref.
type noSuchBase struct{ port.History }

func (noSuchBase) Base(context.Context, model.Root, string, string) (string, error) {
	return "", port.ErrNoRev
}

// TestABaseRefThisCloneLacksIsToBeFetchedOrRenamed: a named base ref that the
// clone does not have, such as origin/main where the branch is called master,
// may be fetched or renamed, and the whole history is not the answer alone.
// Risk: a person fetches the history again and again for a ref that is not there.
func TestABaseRefThisCloneLacksIsToBeFetchedOrRenamed(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), wired(), "go")
	w.SeedRepo(l.Root, porttest.Repo{Index: wired()})
	a := asked()
	a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
	a.BaseRef, a.CI = "origin/main", true
	a.OpenHistory = func() (port.History, error) { return noSuchBase{w.Ports().History}, nil }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	f := ofKind(got, model.GateNotJudged)
	if len(f) != 1 || !strings.Contains(f[0].Msg, "has no ref origin/main") ||
		!strings.Contains(f[0].Fix, "name a ref this clone has") || strings.Contains(f[0].Fix, "whole history") {
		t.Errorf("in CI: %+v", got.Findings)
	}
}

// TestARefusalForABaseRefThisCloneLacksNamesBothWaysOut: the refusal of a
// check whose base ref is not in the clone says to fetch it or to set another.
// Risk: a person fetches for a ref that the remote does not have.
func TestARefusalForABaseRefThisCloneLacksNamesBothWaysOut(t *testing.T) {
	t.Parallel()
	r, ok := coreapi.GitRefusal(port.ErrNoRev, "origin/main")
	if !ok || !strings.Contains(r.Hint(), "git fetch origin") || !strings.Contains(r.Hint(), "to a ref this clone has") ||
		!strings.Contains(r.Observed(), port.ErrNoRev.Error()) {
		t.Errorf("GitRefusal(ErrNoRev) = %+v, %t", r, ok)
	}
}

// TestACILineThatWasThereAtTheMergeBaseFails: the CI line held there and held
// nowhere now fails for every reason it is not found, and one that was never
// there fails only where a CI file is read.
// Risk: a lost CI line isn't said.
func TestACILineThatWasThereAtTheMergeBaseFails(t *testing.T) {
	t.Parallel()
	without := func(change func(map[string]string)) map[string]string {
		files := wired()
		change(files)
		return files
	}
	noCI := without(func(f map[string]string) { delete(f, wiredCI) })
	for _, c := range []struct {
		name      string
		now, base map[string]string
		fails     bool
	}{
		{"the line taken out", without(func(f map[string]string) { f[wiredCI] = ciFile("      - run: true\n") }), wired(), true},
		{"the CI file taken out", noCI, wired(), true},
		{"the CI file grown past the read cap", without(func(f map[string]string) { f[wiredCI] = strings.Repeat("a\n", 5<<20) }), wired(), true},
		{"no CI then or now", noCI, noCI, false},
	} {
		got := ofKind(sinceBase(t, c.now, c.base, false), model.GateWiringMissing)
		if len(got) != 1 || got[0].Entity != "the CI line" || got[0].Fails() != c.fails {
			t.Errorf("%s: %+v, want one that fails: %t", c.name, got, c.fails)
		}
	}
}
