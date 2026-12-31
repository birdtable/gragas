package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// based gives the project a merge base with origin/main that holds its pin and
// its lock as they are now, and has check compare with it.
func (e *packageProject) based() {
	e.SeedRepo(e.root, porttest.Repo{
		Revs:  []porttest.Rev{{Commit: "c0", Files: map[string]string{pinFile: e.files[pinFile], project.LockPath: e.files[project.LockPath]}}},
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
	})
	e.ask.BaseRef = "origin/main"
	e.ask.OpenHistory = func() (port.History, error) { return e.Ports().History, nil }
}

// relock writes the project's lock for version of the release whose files are
// book, as edit changes it.
func (e *packageProject) relock(t *testing.T, book map[string]string, version string, edit func(*model.LockRecord)) {
	t.Helper()
	r := model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     "example",
			Version:     version,
			Fingerprint: porttest.TreeSum(book),
			Package:     packageIn,
			Files:       []model.LockFile{{Path: format.RulebookFile, Digest: digest.Prefixed([]byte(book[format.RulebookFile]))}},
			Plugins:     []model.LockPlugin{},
		}},
		Tools: []model.LockFile{},
	}
	if edit != nil {
		edit(&r)
	}
	lock, err := project.WriteLockRecord(r)
	if err != nil {
		t.Fatal(err)
	}
	e.files[project.LockPath] = string(lock)
}

// states makes the source's tag of version state the fingerprint of book.
func (e *packageProject) states(version string, book map[string]string) {
	e.SeedAnnotatedRelease(bookFrom, "v"+version, "example", book)
}

// noTags is a source whose tags nothing reaches.
type noTags struct{ port.Medium }

func (noTags) Tag(context.Context, string, string) (model.TagInfo, error) {
	return model.TagInfo{}, errors.New("https://someone:pa55word@example.com/book.git is out of reach")
}

// TestCheckTakesAPackageSomeoneVouchesFor: with no fetched copy, check reads
// the project's installed package where the merge base names the same release,
// and asks the source nothing. Where the base does not, or is not known, the
// source's own tag has to state the fingerprint the project records, asked once
// for each version, and every other answer leaves check not ready, with the line
// that fetches the release. It is so for a copy an earlier explain filled.
//
// Risk: a pull request brings its own rules, and check passes on them. Planted:
// the road taken as the base's always; a filled copy looked for before the road
// is chosen; the tag's answer kept by the source alone, so that one version's
// serves for another's.
func TestCheckTakesAPackageSomeoneVouchesFor(t *testing.T) {
	t.Parallel()
	bump := func(t *testing.T, e *packageProject) {
		t.Helper()
		e.based()
		e.forge(t, true)
	}
	// ahead moves the pin to 1.0.1 and leaves the lock at 1.0.0, with a filled
	// copy of both, and answers the files of each.
	ahead := func(t *testing.T, e *packageProject) (locked, pinned map[string]string) {
		t.Helper()
		e.based()
		e.fillCopy(t)
		locked, pinned = e.book, maps.Clone(e.book)
		pinned[format.RulebookFile] = boundBundle(t, "1.0.1", "k")
		e.pinTo(t, "1.0.1")
		e.book, e.sum = pinned, porttest.TreeSum(pinned)
		e.fillCopy(t)
		e.book, e.sum = locked, porttest.TreeSum(locked)
		return locked, pinned
	}
	for _, c := range []struct {
		name    string
		prepare func(t *testing.T, e *packageProject)
		medium  func(port.Medium) port.Medium
		changed map[string]string // files of the package that are not the release's
		tags    int
		ready   bool
		// unheld is a run that says the bumped pin's release could not be read
		unheld bool
		says   string
	}{
		{name: "the base's release", ready: true, prepare: func(_ *testing.T, e *packageProject) { e.based() }},
		{name: "the base's release, and a package changed under it", changed: map[string]string{"sources.jsonl": "changed: true\n"}, says: "installed package",
			prepare: func(_ *testing.T, e *packageProject) { e.based() }},
		{name: "a release the source has no tag of", tags: 1, says: "has to confirm it", prepare: bump},
		{name: "a release whose tag states another fingerprint", tags: 1, says: "refused (" + string(release.HashMismatch) + ")", prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			real := e.book
			bump(t, e)
			e.states("1.0.1", real)
		}},
		{name: "a release whose tag states nothing", tags: 1, says: "states no fingerprint", prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			bump(t, e)
			e.SeedRelease(bookFrom, "v1.0.1", e.book)
		}},
		{name: "a source out of reach", tags: 1, says: "out of reach", medium: func(m port.Medium) port.Medium { return noTags{m} }, prepare: bump},
		{name: "a release whose tag states it", tags: 1, ready: true, prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			bump(t, e)
			e.states("1.0.1", e.book)
		}},
		{name: "a lock changed by itself", tags: 1, says: "has to confirm it", prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.based()
			e.relock(t, e.book, "1.0.0", func(r *model.LockRecord) { r.Head().Commit = strings.Repeat("d", 40) })
		}},
		{name: "no merge base", tags: 1, says: "has to confirm it", prepare: func(*testing.T, *packageProject) {}},
		{name: "no merge base, and a tag that states it", tags: 1, ready: true, prepare: func(_ *testing.T, e *packageProject) { e.states("1.0.0", e.book) }},
		// the lock holds no fingerprint of the release a bumped pin names, so no
		// source can be asked to confirm it: its filled copy is not read
		{name: "a pin past the lock, whose tag states it", tags: 1, ready: true, unheld: true, prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			locked, pinned := ahead(t, e)
			e.states("1.0.0", locked)
			e.states("1.0.1", pinned)
		}},
		{name: "a pin past the lock, and the lock's tag states nothing", tags: 1, says: "states no fingerprint", prepare: func(t *testing.T, e *packageProject) {
			t.Helper()
			_, pinned := ahead(t, e)
			e.states("1.0.1", pinned)
		}},
	} {
		for _, before := range []bool{false, true} {
			name := c.name + "/an empty cache"
			if before {
				name = c.name + "/after explain"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				e := packageProjectOf(t)
				c.prepare(t, e)
				e.medium = c.medium
				e.install(c.changed)
				if before && c.changed == nil {
					if got := e.run(t, "explain"); got.err != nil {
						t.Fatal(got.err)
					}
				}
				had := e.filled(t)
				got := e.run(t, "check")
				if n := got.source["tag"]; n != c.tags {
					t.Errorf("the source was asked for %d tags, want %d", n, c.tags)
				}
				if n := got.source["release"] + got.source["versions"]; n != 0 {
					t.Errorf("the source was asked for a release %d times, want none", n)
				}
				if c.ready {
					if got.err != nil || !got.bookRead(e.filled(t)) {
						t.Errorf("err = %v, want the project checked by the filled copy", got.err)
					}
					if said := fmt.Sprint(got.check.Findings); strings.Contains(said, "the release could not be read") != c.unheld {
						t.Errorf("findings = %s, want the pin's release said unread: %t", said, c.unheld)
					}
					return
				}
				if !errors.Is(got.err, coreapi.ErrNotReady) || !strings.Contains(errText(got.err), c.says) || strings.Contains(errText(got.err), "pa55word") {
					t.Errorf("err = %v, want not ready, with %q and no login", got.err, c.says)
				}
				if !strings.HasPrefix(c.name, "a pin past") && !strings.Contains(errText(got.err), project.FetchLine) {
					t.Errorf("err = %v, want it to name %q", got.err, project.FetchLine)
				}
				if e.filled(t) != had || had != "" && got.bookRead(had) {
					t.Error("a copy was filled or read for a release no one vouches for")
				}
			})
		}
	}
}

// TestCheckOfAFetchedCopyAsksForNoTag: the copy fetched from the source is the
// source's word, so check asks for no tag beside it, with a base and without.
//
// Risk: each run of a check in a repository that fetches costs a call to the
// source. Planted: the road chosen before the fetched copy is looked for.
func TestCheckOfAFetchedCopyAsksForNoTag(t *testing.T) {
	t.Parallel()
	for name, based := range map[string]bool{"a merge base": true, "none": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			if based {
				e.based()
			}
			root := e.fetchCopy(t)
			e.install(nil)
			if got := e.run(t, "check"); got.err != nil || got.source["tag"] != 0 || !got.bookRead(root) || e.filled(t) != "" {
				t.Errorf("err = %v with %d tags asked and the filled copy %q; want the fetched copy read, no tag asked and none filled", got.err, got.source["tag"], e.filled(t))
			}
		})
	}
}

// TestAMovedTagWarnsBesideAPackageToo: where check asked for the tag, a tag at
// another commit than the lock keeps gives the row a fetched copy gives. On the
// merge base's own release no tag was looked at, and none is said to have moved.
//
// Risk: a maintainer who moves a tag is not seen by a project that never
// fetches. Planted: the tag's word left out of the copy's answer.
func TestAMovedTagWarnsBesideAPackageToo(t *testing.T) {
	t.Parallel()
	locked, now := strings.Repeat("1", 40), strings.Repeat("2", 40)
	for _, c := range []struct {
		name, at string
		based    bool
		warns    bool
	}{
		{name: "a tag moved since the lock", at: now, warns: true},
		{name: "a tag where the lock holds it", at: locked},
		{name: "the base's release", at: now, based: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			e.relock(t, e.book, "1.0.0", func(r *model.LockRecord) { r.Head().Commit = locked })
			if c.based {
				e.based()
			}
			e.SeedTag(bookFrom, "v1.0.0", c.at, "release example 1.0.0\n\nfingerprint: "+e.sum+"\n")
			e.install(nil)
			got := e.run(t, "check")
			if got.err != nil {
				t.Fatal(got.err)
			}
			var said []string
			for _, n := range got.check.NotChecked {
				if strings.Contains(n.Msg, "moved") {
					said = append(said, n.Msg)
				}
			}
			if warned := len(said) == 1 && strings.Contains(said[0], locked) && strings.Contains(said[0], now); warned != c.warns || !warned && len(said) > 0 {
				t.Errorf("the check says %q of a moved tag, want one row naming both commits: %v", said, c.warns)
			}
		})
	}
}

// bundleOpens is Plugins that opens what the bundles it is given hold, once
// this machine approved it, and keeps each module it opened. Open, which reads
// bundles of its own, opens nothing.
type bundleOpens struct {
	port.Plugins
	trust  port.Trust
	opened []string
}

func (o *bundleOpens) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return nil, errors.New("opened by no bundles that were given")
}

func (o *bundleOpens) OpenFrom(ctx context.Context, from port.Bundles, root string, ref model.PluginRef) (port.Plugin, error) {
	b, err := from.Read(ctx, root, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := o.trust.Approved(ctx, b.Locked); err != nil || !ok {
		return nil, errors.Join(port.ErrNotApproved, err)
	}
	o.opened = append(o.opened, string(b.Module))
	return o.Plugins.Open(ctx, root, ref)
}

// TestAPackagesPluginOpensInACheckOnlyVouchedForAndApproved: a check opens a
// plugin of a release it reads from the installed package by the filled copy,
// where the merge base names the release or the tag states its fingerprint, and
// where this machine approved it. Not approved, the check ends on the one
// approval; not vouched for, it is not ready, whatever is approved. The bundles
// every other command has, approve's among them, still find no fetched copy.
//
// Risk: a plugin a pull request brought runs, or the package counts as an
// approval. Planted: lockApproved left out; the bundles of the check given to
// the ports it was called with.
func TestAPackagesPluginOpensInACheckOnlyVouchedForAndApproved(t *testing.T) {
	t.Parallel()
	const module = "plugins/zed/1.0.0/plugin.wasm"
	ships, sum := shippedZed()
	ref := model.PluginRef{Name: "zed", Version: "1.0.0"}
	for _, c := range []struct {
		name            string
		based, approved bool
		stated          bool
		opens           bool
		ends            error
	}{
		{name: "the base's release, approved", based: true, approved: true, opens: true},
		{name: "the base's release, not approved", based: true, ends: port.ErrNotApproved},
		{name: "a tag that states it, approved", stated: true, approved: true, opens: true},
		{name: "a tag that states it, not approved", stated: true, ends: port.ErrNotApproved},
		{name: "a tag that states nothing, approved", approved: true, ends: port.ErrNotFetched},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectWith(t, ships, zedRow(sum))
			if c.based {
				e.based()
			}
			if c.stated {
				e.states("1.0.0", e.book)
			}
			if c.approved {
				e.SeedApproval(model.Approval{Digest: model.Digest(sum), Ref: "zed@1.0.0"})
			}
			e.install(nil)
			e.fillCopy(t)
			servedBy(e.World, e.root, "zed", "1.0.0", "zed")
			p := e.Ports()
			shared := coreapi.NewPinnedBundles(coreapi.PinnedSource{
				Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
				Cache: releasesCache, PinFile: pinFile, Lock: project.LockPath,
			})
			opens := &bundleOpens{Plugins: p.Plugins, trust: p.Trust}
			p.Bundles, p.Plugins = shared, coreapi.LockedPlugins{Plugins: opens, Bundles: shared, Trust: p.Trust}
			ask := e.ask
			ask.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Bundles: p.Bundles, Root: e.root}

			_, err := coreapi.CheckProjectAt(t.Context(), p, string(e.root), pinFile, ask)
			if !errors.Is(err, c.ends) {
				t.Errorf("the check ends on %v, want %v", err, c.ends)
			}
			if c.opens != (len(opens.opened) > 0) {
				t.Errorf("the check opened %d plugins, want the release's own: %v", len(opens.opened), c.opens)
			}
			opens.opened = nil
			_, err = coreapi.PluginsInCheck(t.Context(), p, string(e.root), pinFile, ask).Open(t.Context(), string(e.root), ref)
			if !errors.Is(err, c.ends) || c.opens != (len(opens.opened) == 1 && opens.opened[0] == ships[module]) {
				t.Errorf("opened %d plugins and %v, want the release's own: %v, and %v", len(opens.opened), err, c.opens, c.ends)
			}
			if _, err := shared.Read(t.Context(), string(e.root), ref); !errors.Is(err, port.ErrNotFetched) {
				t.Errorf("the bundles of the other commands answer %v, want the release not fetched", err)
			}
		})
	}
}

// TestAnExportIsMadeAgainFromThePackageOfTheCheck: a check that takes the
// installed package opens the same copy to make the project's exported pages
// again, and says of them what it says over a fetched one. This release holds
// no profile the export names, so that is one row, on why none was made: the release's
// own words, and not that it was not fetched.
//
// Risk: a stale page passes in a project that never fetches, as one that was
// not judged. Planted: the readers of the check not handed to the export.
func TestAnExportIsMadeAgainFromThePackageOfTheCheck(t *testing.T) {
	t.Parallel()
	const page = "a page\n"
	export, err := coreapi.EncodeRenderingManifest(nil, model.RenderingManifest{Profile: "internal", Renderings: []model.Rendering{{
		Path: "guides.md", SourceHash: digest.Prefixed([]byte("older rows")), WrittenHash: digest.Prefixed([]byte(page)), Language: "en",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	said := func(fetched bool) []string {
		e := packageProjectOf(t)
		e.files["docs/"+coreapi.RenderingManifestFile], e.files["docs/guides.md"] = string(export), page
		e.SeedSchemas("v3/document-rendering-manifest.schema.json")
		tracked(t, e.projWorld, project.Loaded{Root: e.root}, maps.Clone(e.files))
		e.states("1.0.0", e.book)
		e.install(nil)
		if fetched {
			e.fetchCopy(t)
		}
		got := e.run(t, "check")
		if got.err != nil {
			t.Fatal(got.err)
		}
		var of []string
		for _, n := range got.check.NotChecked {
			if strings.Contains(n.Msg, "docs/"+coreapi.RenderingManifestFile) {
				of = append(of, n.Msg)
			}
		}
		return of
	}
	want := said(true)
	if len(want) != 1 || !strings.Contains(want[0], `no docs profile is called "internal"`) {
		t.Fatalf("over a fetched copy the check says %q, want one row on the release's own file", want)
	}
	if got := said(false); !slices.Equal(got, want) {
		t.Errorf("over the package the check says %q, want %q", got, want)
	}
}

// TestACheckOpensAPluginOnceWhateverItReadsItFrom: a check handed the plugins as
// the command hands them, over OpenOnce, opens a release's plugin once in the
// run, from a fetched copy and from a filled one alike, though it asks for the
// plugin more than once.
//
// Risk: each question to a plugin reads, judges and compiles it again, and a
// file changed while the check runs is picked up. Planted: the plugins of the
// check not laid under OpenOnce again.
func TestACheckOpensAPluginOnceWhateverItReadsItFrom(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	ref := model.PluginRef{Name: "zed", Version: "1.0.0"}
	for _, fetched := range []bool{true, false} {
		t.Run(map[bool]string{true: "a fetched copy", false: "the package"}[fetched], func(t *testing.T) {
			t.Parallel()
			e := packageProjectWith(t, ships, zedRow(sum))
			e.based()
			e.SeedApproval(model.Approval{Digest: model.Digest(sum), Ref: "zed@1.0.0"})
			e.install(nil)
			if fetched {
				e.fetchCopy(t)
			}
			servedBy(e.World, e.root, "zed", "1.0.0", "zed")
			p := e.Ports()
			p.Bundles = coreapi.NewPinnedBundles(coreapi.PinnedSource{
				Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
				Cache: releasesCache, PinFile: pinFile, Lock: project.LockPath,
			})
			opens := &bundleOpens{Plugins: p.Plugins, trust: p.Trust}
			p.Plugins = coreapi.LockedPlugins{Plugins: opens, Bundles: p.Bundles, Trust: p.Trust}
			ask := e.ask
			ask.Plugins = coreapi.AuditPlugins{Plugins: coreapi.OpenOnce(p.Plugins), Bundles: p.Bundles, Root: e.root}

			if _, err := coreapi.CheckProjectAt(t.Context(), p, string(e.root), pinFile, ask); err != nil {
				t.Fatal(err)
			}
			if len(opens.opened) != 1 {
				t.Errorf("the check opened the plugin %d times, want once", len(opens.opened))
			}
			opens.opened = nil
			plugins := coreapi.PluginsInCheck(t.Context(), p, string(e.root), pinFile, ask)
			for range 2 {
				if _, err := plugins.Open(t.Context(), string(e.root), ref); err != nil {
					t.Fatal(err)
				}
			}
			if len(opens.opened) != 1 {
				t.Errorf("two asks opened the plugin %d times, want once", len(opens.opened))
			}
		})
	}
}
