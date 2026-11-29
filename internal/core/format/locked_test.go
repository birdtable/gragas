package format

import (
	"strings"
	"testing"
)

func TestALockedIDHeldAsAnIDOrAnAliasLoadsClean(t *testing.T) {
	t.Parallel()
	lock := "# every id ever issued\ngo.errors.1\ngo.errors.2\ngo.errs.1\ngo.layout.1\n"
	w, root := world(t, map[string]string{IdentityFile: identityYAML, StructureFile: structureYAML, LockFile: lock})
	got, err := load(t, w, root)
	if err != nil || len(got.Findings) != 0 {
		t.Fatalf("Load = %v, %v; want a clean book", got.Findings, err)
	}
}

func TestALockedIDNoRuleHoldsIsAFindingAtItsLine(t *testing.T) {
	t.Parallel()
	lock := "# every id ever issued\ngo.errors.1\ngo.errors.3\n\ngo.layout.1\n"
	w, root := world(t, map[string]string{IdentityFile: identityYAML, StructureFile: structureYAML, LockFile: lock})
	got, err := load(t, w, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Findings) != 1 {
		t.Fatalf("findings = %v; want the one for go.errors.3", got.Findings)
	}
	f := got.Findings[0]
	if f.File != LockFile || f.Line != 3 || !strings.HasPrefix(f.Msg, "go.errors.3 was issued and is gone") {
		t.Errorf("finding = %+v; want %s:3 naming go.errors.3", f, LockFile)
	}
}

func TestABookWithNoLockHoldsNoLockFinding(t *testing.T) {
	t.Parallel()
	w, root := world(t, map[string]string{IdentityFile: identityYAML, StructureFile: structureYAML})
	got, err := load(t, w, root)
	if err != nil || len(got.Findings) != 0 {
		t.Fatalf("Load = %v, %v; want a clean book", got.Findings, err)
	}
}
