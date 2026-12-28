package journeys

import (
	"path/filepath"
	"strings"
	"testing"
)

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
	const place, rules = "node_modules/@example/rulebook", "language/go/rules/errors.yaml"
	env := ruleEnv(t)
	shortFolders(t, env)
	book := projectBook()
	source := releaseRepoOf(t, env, book)
	dir := projectRepo(t, "gate")
	holdTiers(t, dir, "gate")
	releasePin(t, dir, source)
	// gragas writes no place in a lock, so the test does
	upgradeLock(t, dir, "example", "1.0.0", book)
	lock := filepath.Join(".gragas", "lock.json")
	write(t, dir, lock, replaced(t, read(t, dir, lock), `"package":""`, `"package":"`+place+`"`, 1))
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
	copied := cachedBook(t, env)

	const unheld = "no installed build was held to the lock"
	if r := run(t, dir, env, "check"); r.code != 0 || !strings.Contains(flat(r.stdout), unheld) {
		t.Errorf("check with no package installed: exit %d, want 0 saying %q\n%s%s", r.code, unheld, r.stdout, r.stderr)
	}
	ends(t, "check --ci with no package installed", run(t, dir, env, "check", "--ci", "--json"), 1, "package-not-there")

	installed := make(map[string]string, len(book))
	for name, body := range book {
		installed[place+"/"+name] = body
	}
	put(t, dir, installed)
	kinds := []string{"package-not-taken", "package-not-there", "installed-file-differs"}
	whole := run(t, dir, env, "check", "--ci", "--json")
	ends(t, "check of the package as released", whole, 0)
	for _, kind := range kinds {
		if strings.Contains(whole.stdout, kind) {
			t.Errorf("check of the package as released lists %s\n%s", kind, whole.stdout)
		}
	}

	write(t, dir, filepath.FromSlash(place+"/"+rules), replaced(t, book[rules], "gate task.", "gate tasks", 1))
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
