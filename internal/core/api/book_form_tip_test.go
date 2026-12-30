package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// tipCommit is a commit of the base ref that the branch does not hold.
const tipCommit = "3333333333333333333333333333333333333333"

// aheadRepo is checkRepo where origin/main has gone on, past the merge base,
// to a commit that holds tip.
func aheadRepo(base, tip, head map[string]string) porttest.Repo {
	r := checkRepo(base, head)
	r.Heads["origin/main"] = porttest.Rev{Commit: tipCommit, Files: tip}
	r.Revs = []porttest.Rev{{Commit: checkBase, Files: base}}
	r.Parents[tipCommit] = []string{checkBase}
	return r
}

// oldAndRefused are the two books nothing is compared with.
func oldAndRefused() map[string]map[string]string {
	refused := checkFiles("")
	for name, rows := range refused {
		if format.RuleFile("book", name) {
			refused[name] = rows + rows
		}
	}
	return map[string]map[string]string{
		"old form": {"book/rulebook.yaml": "never read\n"},
		"refused":  refused,
	}
}

// governanceChanged is HEAD with a governance field changed and no entry in the
// history.
func governanceChanged() map[string]string {
	return checkFiles("", func(b *model.Book) { b.Identity.Governance.DecisionRequired = true })
}

// TestCheckIsRefusedOverAnOldBaseWhoseTipReads: a merge base nothing is
// compared with, under a base ref whose tip holds a rulebook that reads, is
// refused and says to merge the base ref. The refusal is said under the names
// mask.
//
// Risk: a change of rules, governance or pins with no entry in the history
// passes under a notice. Planted: the notice for every such merge base.
func TestCheckIsRefusedOverAnOldBaseWhoseTipReads(t *testing.T) {
	t.Parallel()
	for name, base := range oldAndRefused() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			head := governanceChanged()
			w, root := checkWorld(t, aheadRepo(base, checkFiles(""), head))
			w.Seed(checkRepoRoot, head)
			_, ref := check(t, w, root, "origin/main")
			if ref == nil {
				t.Fatal("check passes; want it refused")
			}
			if ref.Hint() != "merge origin/main into the branch and check again" || !strings.Contains(ref.Observed(), "origin/main holds one that reads") {
				t.Errorf("the refusal %q, %q; want the base ref to merge named", ref.Observed(), ref.Hint())
			}
		})
		t.Run("masked/"+name, func(t *testing.T) {
			t.Parallel()
			head := governanceChanged()
			r := aheadRepo(base, checkFiles(""), head)
			r.Heads["origin/quux"] = r.Heads["origin/main"]
			r.Bases[[2]string{"origin/quux", "HEAD"}] = checkBase
			w, root := checkWorld(t, r)
			w.Seed(checkRepoRoot, head)
			w.SeedOutside("/names", "quux\n")
			p := w.Ports()
			_, ref, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, BaseRef: "origin/quux", NamesFile: "/names",
				OpenHistory: func() (port.History, error) { return p.History, nil }})
			if err != nil || ref == nil {
				t.Fatal(err, ref)
			}
			if said := ref.Observed() + ref.Hint(); strings.Contains(said, "quux") {
				t.Errorf("the refusal says a listed name: %q", said)
			}
		})
	}
}

// TestCheckSaysWhatItDoesNotHoldWhereNoBaseReads: where the base ref's tip
// holds nothing that reads either, the change is judged, and the notice says
// what is not looked for.
//
// Risk: the change that mends or moves the base ref cannot land, or the notice
// promises a check that never comes.
func TestCheckSaysWhatItDoesNotHoldWhereNoBaseReads(t *testing.T) {
	t.Parallel()
	for name, base := range oldAndRefused() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			head := governanceChanged()
			w, root := checkWorld(t, aheadRepo(base, base, head))
			w.Seed(checkRepoRoot, head)
			out, ref := check(t, w, root, "origin/main")
			var said string
			for _, n := range out.Validation.Notices {
				said += n.Msg
			}
			const want = "rules and governance changed with no entry in the history, and a pin taken away, are not looked for, and a person must read this change for them"
			if ref != nil || !strings.Contains(said, want) || strings.Contains(said, "the next check does") {
				t.Errorf("refused %v, notices %q; want %q", ref, said, want)
			}
		})
	}
}
