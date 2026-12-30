package journeys

import (
	"path/filepath"
	"strings"
	"testing"
)

// packagePlace is where the lock of packageLocked's project says the package of
// its release is installed.
const packagePlace = "node_modules/@example/rulebook"

// packageLocked is a project that has release 1.0.0 fetched, with no plugin,
// whose lock names packagePlace, where nothing is yet, and the release's files.
func packageLocked(t *testing.T, env map[string]string) (dir string, book map[string]string) {
	t.Helper()
	shortFolders(t, env)
	book = projectBook()
	source := releaseRepoOf(t, env, book)
	dir = projectRepo(t, "gate")
	holdTiers(t, dir, "gate")
	releasePin(t, dir, source)
	// gragas writes no place in a lock, so the test does
	upgradeLock(t, dir, "example", "1.0.0", book)
	lock := filepath.Join(".gragas", "lock.json")
	write(t, dir, lock, replaced(t, read(t, dir, lock), `"package":""`, `"package":"`+packagePlace+`"`, 1))
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
	return dir, book
}

// installPackage puts the files of book at packagePlace.
func installPackage(t *testing.T, dir string, book map[string]string) {
	t.Helper()
	installed := make(map[string]string, len(book))
	for name, body := range book {
		installed[packagePlace+"/"+name] = body
	}
	put(t, dir, installed)
}

// changePackage changes one byte of one file of the installed package.
func changePackage(t *testing.T, dir string, book map[string]string) {
	t.Helper()
	write(t, dir, filepath.FromSlash(packagePlace+"/"+rulesFile), replaced(t, book[rulesFile], "gate task.", "gate tasks", 1))
}

// TestCheckFailsOnOneChangedByteOfTheInstalledPackage: the built binary in a
// project that has the release fetched, and whose lock names the place its
// package is installed at. Before it is installed, check says first that no
// build was held to the lock and exits 0, and with --ci it fails on that. The
// package as it was released passes, with --ci too, and with one
// byte of one file changed check fails on the package by its own kind. The
// project has no plugin, so nothing finds an installed build and no installed
// file is held to the lock by itself: the package's own look is all that can
// see the byte. The releases cache holds its one copy at each end, so check
// had a good release to read and looked at the package all the same.
// Risk: a changed package that passes while a good copy lies in the cache, or a
// CI job that is green with its install step gone.
func TestCheckFailsOnOneChangedByteOfTheInstalledPackage(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir, book := packageLocked(t, env)
	copied := cachedBook(t, env)

	const unheld = "no installed build was held to the lock"
	if r := run(t, dir, env, "check"); r.code != 0 || !strings.Contains(flat(r.stdout), unheld) {
		t.Errorf("check with no package installed: exit %d, want 0 saying %q\n%s%s", r.code, unheld, r.stdout, r.stderr)
	}
	ends(t, "check --ci with no package installed", run(t, dir, env, "check", "--ci", "--json"), 1, "package-not-there")

	installPackage(t, dir, book)
	kinds := []string{"package-not-taken", "package-not-there", "installed-file-differs"}
	whole := run(t, dir, env, "check", "--ci", "--json")
	ends(t, "check of the package as released", whole, 0)
	for _, kind := range kinds {
		if strings.Contains(whole.stdout, kind) {
			t.Errorf("check of the package as released lists %s\n%s", kind, whole.stdout)
		}
	}

	changePackage(t, dir, book)
	changed := run(t, dir, env, "check", "--json")
	ends(t, "check of a package with one byte changed", changed, 1, kinds[0])
	for _, kind := range kinds[1:] {
		if strings.Contains(changed.stdout, kind) {
			t.Errorf("check of a package with one byte changed lists %s\n%s", kind, changed.stdout)
		}
	}
	if now := cachedBook(t, env); now != copied {
		t.Errorf("the releases cache holds %s, want the fetched copy %s", now, copied)
	}
}

// TestStatusSaysThatOneByteOfTheInstalledPackageChanged: status in the project
// of the test above. Of the package as it was released it says nothing, and
// with one byte of one file changed it warns that the package is not that of
// the release the lock records, and names no file of it. It ends done with exit
// 0 each time.
// Risk: a person asks where the project stands and is not told that its tools
// read a changed package, though a good copy lies in the releases cache.
func TestStatusSaysThatOneByteOfTheInstalledPackageChanged(t *testing.T) {
	t.Parallel()
	const at, differs = "the installed package at", "its files are not those of the release"
	env := ruleEnv(t)
	dir, book := packageLocked(t, env)
	installPackage(t, dir, book)
	whole := run(t, dir, env, "status")
	ends(t, "status with the package as released", whole, 0, "done")
	if said := flat(whole.stdout); strings.Contains(said, at) || strings.Contains(said, differs) {
		t.Errorf("status speaks of the package as released\n%s", whole.stdout)
	}

	changePackage(t, dir, book)
	changed := run(t, dir, env, "status")
	ends(t, "status with one byte of the package changed", changed, 0, "done")
	if said := flat(changed.stdout); !strings.Contains(said, at) || !strings.Contains(said, differs) || strings.Contains(said, "errors.jsonl") {
		t.Errorf("status with one byte of the package changed: want %q and %q, and no file named\n%s", at, differs, changed.stdout)
	}
}
