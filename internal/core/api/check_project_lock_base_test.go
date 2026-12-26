package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALockWithAnotherFingerprintAtOneVersionIsAFinding: the lock is held to
// the merge base's. Risk: one edit of the lock takes another tree under the
// release's own version, and check stays green.
func TestALockWithAnotherFingerprintAtOneVersionIsAFinding(t *testing.T) {
	t.Parallel()
	was := model.LockRecord{Release: "example", Version: "1.0.0", Commit: strings.Repeat("ab", 20), Fingerprint: "t2:" + strings.Repeat("a", 64),
		Files: []model.LockFile{}, Tools: []model.LockFile{}, Plugins: []model.LockPlugin{}}
	other := "t2:" + strings.Repeat("b", 64)
	for name, c := range map[string]struct {
		version, sum string
		findings     int
	}{
		"the same":        {version: "1.0.0", sum: was.Fingerprint},
		"another sum":     {version: "1.0.0", sum: other, findings: 1},
		"another version": {version: "1.2.0", sum: other},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base, err := project.WriteLockRecord(was)
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{"a.go": "package p\n"}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "gragas", "record-store-mutation-1")), files, "go")
			now := was
			now.Version, now.Fingerprint = c.version, c.sum
			l.Records.Lock = &now
			w.SeedRepo(l.Root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{project.LockPath: string(base)}}}})
			a := asked()
			a.BaseRef = "origin/main"
			a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if found := ofKind(got, model.GateLockChanged); len(found) != c.findings {
				t.Errorf("got %d findings %+v, want %d; not checked: %+v", len(found), found, c.findings, got.NotChecked)
			}
		})
	}
}
