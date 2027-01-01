package fs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestAProjectOpenedByAnotherNameOfItsFolderHasOneRoot: a rule's paths are
// counted from the root, and a tool names its files as git names the folder,
// so every name of a project's folder answers one root. The temp folder is
// taken as the system spells it, which on a Windows runner is a short name.
func TestAProjectOpenedByAnotherNameOfItsFolderHasOneRoot(t *testing.T) {
	t.Parallel()
	top := testenv.TempDir(t)
	tr := newTree(t)
	holder := configtest.Root(t, top)
	if err := holder.MkdirAll("project/.git", 0o700); err != nil {
		t.Fatal(err)
	}
	asSpelled := filepath.Join(top, "project")
	if err := confine.LinkFolder(holder, asSpelled, "linked"); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{"through a link": filepath.Join(top, "linked")}
	// Another case is another name only where the disk folds case.
	upper := filepath.Join(top, strings.ToUpper("project"))
	if there, err := os.Stat(upper); err == nil {
		here, err := os.Stat(asSpelled)
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(here, there) {
			names["in another case"] = upper
		}
	}
	want, err := tr.Locate(systemNameOf(t, asSpelled), ".git")
	if err != nil {
		t.Fatal(err)
	}
	names["as the system spells the temp folder"] = asSpelled
	for what, name := range names {
		got, err := tr.Locate(name, ".git")
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		t.Logf("%s: %s opens as %s", what, name, got)
		if got != want {
			t.Errorf("%s: Locate(%q) = %q, want %q", what, name, got, want)
		}
	}
}
