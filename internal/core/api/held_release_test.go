package coreapi_test

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/testing"
)

// heldAs has l pin release version of files, its copy in the releases cache and
// its hash in the lock, so the run reads it as it reads any release: a folder
// takes no package.json beside its tables, and a release does.
func heldAs(t *testing.T, w projWorld, l *project.Loaded, a *coreapi.ProjectAsk, version string, files map[string]string) {
	t.Helper()
	hash := porttest.TreeSum(files)
	w.Seed(releasesCache, nil)
	w.SeedRelease(bookFrom, "v"+version, files)
	got, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache,
		release.Want{Source: bookFrom, Version: version, ContentHash: hash}, nil)
	if err != nil {
		t.Fatalf("Fetch the release: %v", err)
	}
	l.Rulebook = got.Root
	l.Pin.Source, l.Pin.Version = bookFrom, version
	if l.Records.Lock == nil {
		l.Records.Lock = &model.LockRecord{Rulebooks: []model.LockRulebook{{Version: version}}}
	}
	// the version of a lock the test wrote is the one it is about
	l.Records.Lock.Head().Release, l.Records.Lock.Head().Fingerprint = "example", hash
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
}

// onFolder has l pin the folder of w's book, which names no release.
func onFolder(w projWorld, l *project.Loaded) {
	l.Rulebook = w.book
	l.Pin.Version, l.Sum = "", model.TreeSum{}
}
