package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// TestInitAndUpgradeSayTheLineOfCI: the plan of each says the line a project's
// CI approves its plugins with, and the digest in it is the one over the rows of
// the lock the yes then writes.
//
// Risk: a line CI refuses, as one that counts other rows than the lock. Planted:
// the digest over the plugins of the release before.
func TestInitAndUpgradeSayTheLineOfCI(t *testing.T) {
	t.Parallel()
	for name, bring := range bringers("", "") {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := bring(t, map[string]string{ownAt: ownText})
			approvesShipped(b.w, b.tree)
			plan, ok := b.change(t).Preview(t.Context())
			if !ok {
				t.Fatalf("no plan: %+v", plan)
			}
			if out := b.change(t).Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("%s = %+v", name, out)
			}
			text, _ := b.w.File(b.root, unrowedLock)
			lock, err := project.ReadLockRecord(unrowedLock, []byte(text))
			if err != nil {
				t.Fatal(err)
			}
			sum, err := pluginbundle.RowsDigest(lock.First().Plugins)
			if err != nil {
				t.Fatal(err)
			}
			if want := "gragas plugin approve --from-lock --digest " + string(sum) + " --apply"; !strings.Contains(sectionOf(plan.Plan, "the plugins on CI"), want) {
				t.Errorf("the plan says %q, want %q in it", sectionOf(plan.Plan, "the plugins on CI"), want)
			}
		})
	}
}
