package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckSaysALockThatNamesNoPlace: a lock that names no installed package is
// one row where a build of its release is installed, and where the merge base's
// lock named one, installed or not. The row names no tool, so it never ends the
// run not ready, and it is no finding. A lock that names the place, a build at
// another release, and a project with nothing installed get no row.
//
// Risk: the package line is taken out of the lock, the release is read from
// elsewhere from then on, and check says nothing. Planted: placeUnnamed left
// out of installedChecks loses the installed case, and placeLost left out of
// lockBaseChecks the base's; its call moved below the compare of fingerprints
// loses them too; the installed paths not asked for speaks with nothing
// installed; and placeSaidOnce left out says one fault twice.
func TestCheckSaysALockThatNamesNoPlace(t *testing.T) {
	t.Parallel()
	const row = "the lock names no place of the release's installed package"
	for name, c := range map[string]struct {
		installed   string // the version installed, "" for none
		place, base string // the lock's place, and the merge base's
		says        string // "" for no row
	}{
		"installed, no place":               {installed: "1.0.0", says: "one is installed at " + installedAt},
		"installed, and named":              {installed: "1.0.0", place: installedAt},
		"nothing installed":                 {},
		"another release installed":         {installed: "1.1.0"},
		"lost since the base":               {base: installedAt, says: "at the merge base it named " + installedAt},
		"lost since the base and installed": {installed: "1.0.0", base: installedAt, says: "at the merge base it named " + installedAt},
		"kept since the base":               {place: installedAt, base: installedAt},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var files map[string]string
			if c.installed != "" {
				files = below(installedAt, installedFiles("1.0.0"))
				files[installedAt+"/package.json"] = installedFiles(c.installed)["package.json"]
			}
			w, l, a := installedWorld(t, true, files)
			l.Records.Lock.Package = c.place
			if c.base != "" {
				was := *l.Records.Lock
				was.Package, was.Commit, was.Fingerprint = c.base, strings.Repeat("ab", 20), "t2:"+strings.Repeat("a", 64)
				was.Tools, was.Plugins = []model.LockFile{}, []model.LockPlugin{}
				l.Records.Lock.Fingerprint = was.Fingerprint
				base, err := project.WriteLockRecord(was)
				if err != nil {
					t.Fatal(err)
				}
				w.SeedRepo(l.Root, porttest.Repo{Index: map[string]string{"a.json": "{}\n"},
					Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
					Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{project.LockPath: string(base)}}}})
				a.BaseRef = "origin/main"
				a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			said := notCheckedWith(got, row)
			if c.says == "" {
				if len(said) != 0 {
					t.Fatalf("rows = %+v, want none on the lock's place", said)
				}
				return
			}
			if len(said) != 1 || !strings.Contains(said[0].Msg, c.says) {
				t.Fatalf("rows on the lock's place = %+v, want one that says %q; all: %+v", said, c.says, got.NotChecked)
			}
			if said[0].Tool != "" || said[0].Contract {
				t.Errorf("row = %+v, want one of no tool, which leaves nothing unjudged", said[0])
			}
			if got.Word() == model.NotReady {
				t.Errorf("a lock that names no place ends the check not ready")
			}
		})
	}
}
