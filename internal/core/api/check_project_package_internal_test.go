package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// packagedProject is a project whose pin, walk and lock hold the release files
// make, with the package at packagePlace.
func packagedProject(root model.Root, files map[string]string) project.Loaded {
	sum := porttest.TreeSum(files)
	walked := map[string]string{}
	for at, text := range files {
		walked[at] = digest.Hex([]byte(text))
	}
	return project.Loaded{Root: root, Folder: ".",
		Pin:     model.Pin{Rulebook: "rulebook", Source: lookingFrom, Version: "1.0.0"},
		Sum:     model.TreeSum{Fingerprint: sum, Files: walked},
		Records: project.Records{Lock: &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "rulebook", Version: "1.0.0", Fingerprint: sum, Package: packagePlace}}}}}
}

// TestThePackageIsJudgedByTheLocksFingerprintAlone: the files of the copy that
// was read judge the package only where their walk gave the lock's fingerprint.
// Where it gave another, or there was no walk, the package is not taken, though
// it agrees with that copy.
//
// Risk: a lock whose fingerprint is of no copy read turns the look off without
// a word. Planted: packageChecks answering nothing for another fingerprint.
func TestThePackageIsJudgedByTheLocksFingerprintAlone(t *testing.T) {
	t.Parallel()
	files := lookingFiles("one\n")
	for name, c := range map[string]struct {
		change func(l *project.Loaded)
		want   int
	}{
		"the lock's own":         {change: func(*project.Loaded) {}},
		"another in the lock":    {change: func(l *project.Loaded) { l.Records.Lock.Head().Fingerprint = "t2:" + strings.Repeat("a", 64) }, want: 1},
		"none in the lock":       {change: func(l *project.Loaded) { l.Records.Lock.Head().Fingerprint = "" }, want: 1},
		"no walk":                {change: func(l *project.Loaded) { l.Sum = model.TreeSum{} }, want: 1},
		"no walk and no lock's":  {change: func(l *project.Loaded) { l.Sum, l.Records.Lock.Head().Fingerprint = model.TreeSum{}, "" }, want: 1},
		"a lock with no package": {change: func(l *project.Loaded) { l.Records.Lock.Head().Package = "" }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := lookingWorld(t, packagedAt(packagePlace, files))
			l := packagedProject(root, files)
			c.change(&l)
			got, err := packageChecks(t.Context(), w.Ports().Tree, l, "lock.json", nil)
			if err != nil || len(got) != c.want {
				t.Fatalf("packageChecks = %+v, %v; want %d findings", got, err, c.want)
			}
			if c.want == 1 && (got[0].Kind != model.GatePackageNotTaken || !strings.Contains(got[0].Msg, errNotTheLocks.Error())) {
				t.Errorf("found %+v; want the package not taken, since nothing holds it", got[0])
			}
		})
	}
}

// TestAStoppedRunSaysNothingOfThePackage: a run that was cancelled ends as
// cancelled, with no finding of either kind and no warning of status's.
//
// Risk: a person who stopped the check is told that their package was changed.
func TestAStoppedRunSaysNothingOfThePackage(t *testing.T) {
	t.Parallel()
	files := lookingFiles("one\n")
	w, root := lookingWorld(t, packagedAt(packagePlace, files))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := packageChecks(ctx, w.Ports().Tree, packagedProject(root, files), "lock.json", nil)
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Errorf("packageChecks = %+v, %v; want no finding and the run's own end", got, err)
	}
	if warned, err := packageWarnings(ctx, w.Ports().Tree, packagedProject(root, files), "lock.json", nil); !errors.Is(err, context.Canceled) || len(warned) != 0 {
		t.Errorf("packageWarnings = %+v, %v; want no warning and the run's own end", warned, err)
	}
}

// TestThePackageReasonShowsNoLogin: why a package is not taken is said in fixed
// words, by check and by a command that is not ready: no login the place holds,
// no folder of this machine and no word of the error under it.
//
// Risk: a login in a path of the lock, or a person's home folder, is printed in
// a public CI log.
func TestThePackageReasonShowsNoLogin(t *testing.T) {
	t.Parallel()
	const login = "node_modules/someone:zq12pw@host.example"
	folder := testenv.TempDir(t)
	for _, at := range []string{packagePlace, login} {
		for name, why := range map[string]error{
			"not there":      fmt.Errorf("%w: open %s/zorbquux/%s", errNotThere, folder, at),
			"other files":    fmt.Errorf("%w: %s/zorbquux/%s", port.ErrOtherFiles, folder, at),
			"a link out":     fmt.Errorf("%w: %s/zorbquux/%s", port.ErrOutside, folder, at),
			"git's own":      fmt.Errorf("%w: %s/zorbquux/%s", errInstalledIn, folder, at),
			"no plain path":  fmt.Errorf("%w: %s/zorbquux/%s", errInstalledAt, folder, at),
			"not the lock's": fmt.Errorf("%w: %s/zorbquux/%s", errNotTheLocks, folder, at),
			"any other":      fmt.Errorf("open %s/zorbquux/%s: failed", folder, at),
		} {
			t.Run(name+"/"+at, func(t *testing.T) {
				t.Parallel()
				left := &packageLeft{err: port.ErrNotFetched, why: why, at: at}
				for _, said := range []string{packageReason(at, why), left.Error(), left.PackageLeft()} {
					if said == "" || strings.Contains(said, "zq12pw") || strings.Contains(said, "zorbquux") {
						t.Errorf("said %q; want fixed words, with no login and no folder of the machine", said)
					}
				}
				if !errors.Is(left, port.ErrNotFetched) || errors.Is(left, why) {
					t.Errorf("%v; want a release that is not fetched and nothing else", left)
				}
			})
		}
	}
}
