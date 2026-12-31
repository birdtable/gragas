package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// TestAProjectTakesAReleaseWhoseChecksAgreeWithItsTable: a release gragas wrote
// with the code of a check is taken as it stands, and refused with no pin
// written where its checkers.jsonl and its checkers/ folder disagree.
// Risk: a project runs code the release's table says nothing of.
func TestAProjectTakesAReleaseWhoseChecksAgreeWithItsTable(t *testing.T) {
	t.Parallel()
	written, version := releaseWithACheck(t)
	row := readIn(t, written, "checkers.jsonl")
	stated := `"digest":"` + noLoopsDigest + `"`
	if !strings.Contains(row, stated) {
		t.Fatalf("the released checkers.jsonl:\n%swant %s", row, stated)
	}
	const from = `"from":"base","licence"`
	for name, c := range map[string]struct{ old, now, folder, code, says string }{
		"as it was written":                    {},
		"taken from another":                   {old: `"licence"`, now: from},
		"taken from another, one byte changed": {old: `"licence"`, now: from, code: "X" + noLoopsCode[1:], says: "and its files have"},
		"no row":                               {old: row, says: "names no check"},
		"another folder":                       {folder: "loops", says: "holds no folder of it"},
		"no digest":                            {old: stated + ",", says: "and its files have"},
		"another digest":                       {old: `"digest":"sha256:`, now: `"digest":"sha256:0`, says: "and its files have"},
		"a publisher of 2 words":               {old: `"publisher":"me"`, now: `"publisher":"oak tree"`, says: "a publisher's name is"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			versions := testenv.TempDir(t)
			release := filepath.Join(versions, version)
			if err := os.CopyFS(release, os.DirFS(written)); err != nil {
				t.Fatal(err)
			}
			if c.old != "" {
				edit(t, release, "checkers.jsonl", c.old, c.now)
			}
			if c.code != "" {
				writeIn(t, release, "checkers/no-loops/index.js", c.code)
			}
			if c.folder != "" {
				if err := os.Rename(filepath.Join(release, "checkers", "no-loops"), filepath.Join(release, "checkers", c.folder)); err != nil {
					t.Fatal(err)
				}
			}
			dir, exit, said := initOnRelease(t, versions, version)
			_, err := os.Stat(filepath.Join(dir, ".gragas", "pin.json"))
			if taken := exit == 0 && err == nil; taken != (c.says == "") || !strings.Contains(said, c.says) {
				t.Errorf("gragas init --apply: exit %d, the pin's file: %v, want it saying %q\n%s", exit, err, c.says, said)
			}
			if c.says != "" && !os.IsNotExist(err) {
				t.Errorf("a refused init left a pin: %v", err)
			}
		})
	}
}

// releaseWithACheck is the folder of a release gragas wrote of the rulebook
// my-rules, which lists the check no-loops of noLoopsCode, and the
// release's version.
func releaseWithACheck(t *testing.T) (folder, version string) {
	t.Helper()
	dir, run := lineBook(t)
	writeIn(t, dir, "checkers.jsonl", `{"name":"no-loops","tool":"lint","publisher":"me","licence":"MIT","tests":"testdata"}`+"\n")
	checkedBy(t, dir, "no-loops")
	built, out := testenv.TempDir(t), testenv.TempDir(t)
	if err := os.Mkdir(filepath.Join(built, "no-loops"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, built, "no-loops/index.js", noLoopsCode)
	exit, said := run("release", "--releases", out, "--checkers", built, "--apply")
	folders, err := os.ReadDir(out)
	if exit != 0 || err != nil || len(folders) != 1 {
		t.Fatalf("gragas release: exit %d, %d folders, %v\n%s", exit, len(folders), err, said)
	}
	return filepath.Join(out, folders[0].Name()), folders[0].Name()
}

// initOnRelease runs init --apply of a new project on the release of my-rules
// at version below versions, pinned at the fingerprint the folder has, and
// answers the project's folder with the exit code and what was said.
func initOnRelease(t *testing.T, versions, version string) (string, int, string) {
	t.Helper()
	cfg := lockConfig(t)
	// The state folder is trusted only where no other account may write.
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := testenv.TempDir(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	try := func(hash string) (int, string) {
		return ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), "init", "--kind", "project", "--rulebook", "my-rules", "--from", filepath.ToSlash(versions),
			"--version", version, "--content-hash", hash, "--tags", "part:base", "--publisher", "me", "--apply")
	}
	// a folder states no fingerprint: the refusal of a wrong one names the folder's
	wrong := "t2:" + strings.Repeat("0", 64)
	_, said := try(wrong)
	for _, h := range regexp.MustCompile(`t2:[0-9a-f]{64}`).FindAllString(said, -1) {
		if h != wrong {
			code, said := try(h)
			return dir, code, said
		}
	}
	t.Fatalf("gragas init names no fingerprint of the folder:\n%s", said)
	return "", 0, ""
}
