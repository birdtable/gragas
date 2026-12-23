package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// seedRelease makes release version of bookFrom: the book whose one rule
// binds key, a bundle of its own that binds it the same, which is what
// check reads, and the digest list that holds them. A
// release fetched is placed in the releases cache. It answers the sum of the
// cached copy ("" for one not fetched), a pin's content_hash, and the digest
// of its bundle, which the lock's file digests are held to.
func seedRelease(t *testing.T, w projWorld, version, key string, fetch bool) (sum, bundle string) {
	t.Helper()
	b := boundBundle(t, version, key)
	files := releaseBook(testedAt("0.1.0"), key)
	files[format.RulebookFile] = b
	readDocs(w.World)
	w.SeedRelease(bookFrom, "v"+version, files)
	if !fetch {
		return "", digest.Prefixed([]byte(b))
	}
	r := w.Ports().Remote
	copied, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v"+version)
	if err != nil {
		t.Fatal(err)
	}
	if sum, err = r.Sum(t.Context(), copied); err != nil {
		t.Fatal(err)
	}
	return sum, digest.Prefixed([]byte(b))
}

// boundBundle is the fixture bundle without its parent, as release version,
// its one binding that of lint-a to key at rung 0.
func boundBundle(t *testing.T, version, key string) string {
	t.Helper()
	doc := fixtureBundleDoc(t)
	parentless(&doc)
	at := slices.IndexFunc(doc.Bindings, func(b mc.Binding) bool { return b.Rule == "go.errors.1" })
	if at < 0 {
		t.Fatal("the fixture bundle binds nothing of go.errors.1")
	}
	b := doc.Bindings[at]
	b.Tool, b.Key, b.Rung, b.Proof = "lint-a", mc.Text(key), 0, nil
	doc.Bindings = []mc.Binding{b}
	// the fixture scopes the rule to a kind this pin declares none of
	at = slices.IndexFunc(doc.Rules, func(r mc.Rule) bool { return r.ID == "go.errors.1" })
	doc.Rules[at].Scope = nil
	doc.Identity.Version, doc.Release.Version = mc.Semver(version), mc.Semver(version)
	data, err := contract.Encode(contract.Bundle, doc)
	if err != nil {
		t.Fatal(err)
	}
	return releaseJSON(string(data))
}

// lockOfRelease is a lock that holds release version of the book, with the
// digest of its bundle given.
func lockOfRelease(version, bundle, fingerprint string) string {
	return lockJSON("example", version, bundle, "", fingerprint)
}

// lockJSON is the lock file of rulebook at version, holding the bundle's digest
// and the release commit given, as the writer writes it.
func lockJSON(rulebook, version, bundle, commit, fingerprint string) string {
	data, err := project.WriteLockRecord(model.LockRecord{
		Release: rulebook, Version: version, Commit: commit, Fingerprint: fingerprint,
		Files: []model.LockFile{{Path: format.RulebookFile, Digest: bundle}}, Tools: []model.LockFile{},
		Plugins: []model.LockPlugin{},
	})
	if err != nil {
		panic(err)
	}
	return string(data)
}

// TestCheckReadsTheProjectAtTheReleaseItsLockNames: a project whose pin was
// bumped to 1.1.0 past a lock that holds 1.0.0 is checked against 1.0.0 until
// an upgrade's yes (S14): 1.1.0's rule binds a key the plugin does not read,
// and no finding of it is made, while the lock behind the pin is one. A lock
// at the pin is checked against the pin's release, the control that 1.1.0's
// rule finds. A lock's release the cache does not hold, and a cached copy the
// lock's bundle_digest does not hold, each end the run not ready, naming the
// release; neither is fetched or read in the pin's place. A lock of another
// rulebook than the pin's is not ready, even at the pin's version, and so is
// a lock at the pin's release whose bundle_digest does not hold the pin's copy.
//
// Risk: a pin bumped by hand changes what check holds the project to before
// anyone accepts the upgrade. Planted: the AtLock call in CheckProjectAt taken
// out gives the bumped pin 1.1.0's finding and lets the not-ready cases at the
// lock's release through; the heldAtPin call taken out lets the copy at the
// pin's release that the lock's digest does not hold through.
func TestCheckReadsTheProjectAtTheReleaseItsLockNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, lock       string
		fetchLocked      bool
		otherBundle      bool
		otherFingerprint bool // the lock's fingerprint is not the copy's sum: a file was added to the copy
		otherBook        bool // the lock names another rulebook
		config, behind   bool
		listed           bool   // the rulebook's name is on the private names list
		notReady         string // what a not ready names, "" for a run that ends
	}{
		{name: "a pin bumped past its lock", lock: "1.0.0", fetchLocked: true, behind: true},
		{name: "a lock at the pin", lock: "1.1.0", fetchLocked: true, config: true},
		{name: "the lock's release not in the cache", lock: "1.0.0", notReady: "release 1.0.0 of example, which the lock names, is not in the releases cache"},
		{name: "a copy the lock's digest does not hold", lock: "1.0.0", fetchLocked: true, otherBundle: true, notReady: "the cached release 1.0.0 of example is not held to the lock"},
		{name: "a copy the lock's fingerprint does not hold", lock: "1.0.0", fetchLocked: true, otherFingerprint: true, notReady: "the lock's fingerprint is t2:0000"},
		{name: "a lock at the pin whose digest does not hold its copy", lock: "1.1.0", fetchLocked: true, otherBundle: true, notReady: "the cached release 1.1.0 of example is not held to the lock"},
		{name: "a listed rulebook whose copy is not held", lock: "1.1.0", fetchLocked: true, otherBundle: true, listed: true, notReady: ".gragas/pin.json: <name>"},
		{name: "a lock of another rulebook at the pin's version", lock: "1.1.0", fetchLocked: true, otherBook: true, notReady: "the pin names the rulebook example, and the lock holds a release of other"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.json": "{}\n", ".git": "gitdir: elsewhere\n"}
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", files)
			w.SeedSchemas("v3/document-bundle.schema.json")
			w.SeedAssets(realContractSchemas(t))
			w.Seed(releasesCache, nil)
			a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
			lockedSum, lockedBundle := seedRelease(t, w, "1.0.0", "k", c.fetchLocked)
			sum, pinBundle := seedRelease(t, w, "1.1.0", "absent", true)
			bundle, fingerprint := lockedBundle, lockedSum
			if c.lock == "1.1.0" {
				bundle, fingerprint = pinBundle, sum
			}
			if fingerprint == "" || c.otherFingerprint { // a release not fetched has no sum to hold
				fingerprint = "t2:" + strings.Repeat("0", 64)
			}
			if c.otherBundle {
				bundle = digest.Prefixed([]byte("{}\n"))
			}
			files[".gragas/pin.json"] = `{"content_hash":"` + sum + `","format":1,"rulebook":"example","source":"` + bookFrom + `","tags":["part:go"],"version":"1.1.0"}` + "\n"
			files[".gragas/lock.json"] = lockOfRelease(c.lock, bundle, fingerprint)
			if c.otherBook {
				files[".gragas/lock.json"] = lockJSON("other", c.lock, bundle, "", fingerprint)
			}
			w.Seed(string(l.Root), files)
			if c.listed {
				w.SeedOutside("/names", digest.Hex([]byte("example"))+"\n")
				a.NamesFile = "/names"
			}
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(l.Root), ".gragas/pin.json", a)
			if c.notReady != "" {
				if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), c.notReady) {
					t.Fatalf("err = %v, want not ready saying %q", err, c.notReady)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if f := ofKind(got, model.GateToolConfig); (len(f) == 1) != c.config || len(f) > 1 {
				t.Errorf("config findings = %+v, want 1.1.0's: %v", f, c.config)
			}
			f := ofKind(got, model.GateUpgradeOwed)
			if (len(f) == 1) != c.behind || len(f) > 1 {
				t.Fatalf("upgrade findings = %+v, want one: %v", f, c.behind)
			}
			if c.behind && !strings.Contains(f[0].Msg, "release 1.0.0, which is behind the pin's 1.1.0") {
				t.Errorf("finding = %q, want it to hold the lock's 1.0.0 to the pin's own 1.1.0", f[0].Msg)
			}
		})
	}
}

// TestABumpedPinsOwnReleaseIsHeldToTheWithdrawnList: where check reads the
// lock's release in the pin's place, the withdrawn list is held to both, so
// the move drops no finding: the pin's own release withdrawn is a finding,
// and so is the lock's; one the list does not name is none.
//
// Risk: bumping the pin past its lock hides that the release it names is
// withdrawn. Planted: l.Bumped taken out of withdrawnChecks's loop gives the
// pin's withdrawn 1.1.0 no finding.
func TestABumpedPinsOwnReleaseIsHeldToTheWithdrawnList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, withdrawn, want string }{
		{name: "the pin's own", withdrawn: "1.1.0", want: "1.1.0"},
		{name: "the lock's", withdrawn: "1.0.0", want: "1.0.0"},
		{name: "neither", withdrawn: "0.9.0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.json": "{}\n", stateFile: stateOf("2026-11-21", c.withdrawn)}
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", files)
			l.Pin.Version, l.Bumped = "1.0.0", "1.1.0"
			walkedPin(t, w, &l)
			a.Files.State, a.WithdrawnDays = stateFile, 7
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateWithdrawn)
			if (len(f) == 1) != (c.want != "") || len(f) > 1 {
				t.Fatalf("withdrawn findings = %+v, want one: %v", f, c.want != "")
			}
			if c.want != "" && !strings.HasPrefix(f[0].Msg, "warning: release "+c.want+" is withdrawn") {
				t.Errorf("finding = %q, want it to name %s", f[0].Msg, c.want)
			}
		})
	}
}

// TestAMovedTagWarnsInTheCheckAndTheProjectIsStillChecked: a lock at the
// pin's release that holds the tag at one commit, while the tag names another
// now, gives check a warning row naming both commits and the release, and the
// run is checked as before; a tag still at the lock's commit gives none. Either
// way the check reads the release's bundle once, for the book, the placed files
// and the warning alike.
//
// Risk: a maintainer who moves a release's tag changes which commit the
// release is said to come from, and the project is told nothing of it.
// Planted: Want.Commit left unset in pinned.want gives the moved tag no row.
func TestAMovedTagWarnsInTheCheckAndTheProjectIsStillChecked(t *testing.T) {
	t.Parallel()
	const locked, now = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	for _, c := range []struct {
		name, at string
		warn     bool
	}{
		{name: "a tag moved since the lock", at: now, warn: true},
		{name: "a tag where the lock holds it", at: locked},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.json": "{}\n", ".git": "gitdir: elsewhere\n", ".gragas/presets/lint-a/own": "kept\n"}
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", files)
			// the release is read by the one path that reads a pinned release, so its bundle is a real one
			bundleJSON := boundBundle(t, "1.1.0", "absent")
			w.SeedSchemas("v3/document-bundle.schema.json")
			w.SeedAssets(realContractSchemas(t))
			rel := releaseBook(testedAt("0.1.0"), "absent")
			rel[format.RulebookFile] = bundleJSON
			readDocs(w.World)
			w.SeedRelease(bookFrom, "v1.1.0", rel)
			copied, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v1.1.0")
			if err != nil {
				t.Fatal(err)
			}
			sum, err := w.Ports().Remote.Sum(t.Context(), copied)
			if err != nil {
				t.Fatal(err)
			}
			bundle := digest.Prefixed([]byte(bundleJSON))
			w.SeedTag(bookFrom, "v1.1.0", c.at, "release example 1.1.0\n\nfingerprint: "+sum+"\n")
			files[".gragas/pin.json"] = `{"content_hash":"` + sum + `","format":1,"rulebook":"example","source":"` + bookFrom + `","tags":["part:go"],"version":"1.1.0"}` + "\n"
			files[".gragas/lock.json"] = lockJSON("example", "1.1.0", bundle, locked, sum)
			w.Seed(string(l.Root), files)
			w.Seed(releasesCache, nil)
			a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(l.Root), ".gragas/pin.json", a)
			if err != nil {
				t.Fatal(err)
			}
			if n := loadsOf(w.World, bundleJSON); n != 1 {
				t.Errorf("the check loaded the release's rulebook.json %d times, want once", n)
			}
			var warned string
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, "moved") {
					warned = n.Msg
				}
			}
			if c.warn != (warned != "") {
				t.Fatalf("warning = %q, want one: %v", warned, c.warn)
			}
			if c.warn && (!strings.Contains(warned, locked) || !strings.Contains(warned, now) || !strings.Contains(warned, "1.1.0")) {
				t.Errorf("warning = %q, want it to name release 1.1.0 and both commits", warned)
			}
		})
	}
}

// flat is a release file as the store takes it, on one line.
func flat(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\n", " ")) }

// loadsOf counts the loads of the store that took a file of text's bytes.
func loadsOf(w *porttest.World, text string) int {
	n := 0
	for _, load := range w.StoreLoaded() {
		if slices.ContainsFunc(load.Files, func(f model.StoreFile) bool {
			return flat(string(f.Data)) == flat(text)
		}) {
			n++
		}
	}
	return n
}

// bundleReads counts the bundles read through the contract's schemas.
type bundleReads struct {
	port.Schema
	n int
}

func (r *bundleReads) Check(name string, doc []byte, say func(string) string) ([]model.Problem, error) {
	if strings.HasSuffix(name, "document-bundle.schema.json") {
		r.n++
	}
	return r.Schema.Check(name, doc, say)
}
