package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// ownManifest is listManifest of a plugin that has the name of its tool, as
// each plugin a release ships does.
func ownManifest(name, version string) []byte {
	return []byte(strings.NewReplacer(`"tool": "standin"`, `"tool": "`+name+`"`, `"id": "standin"`, `"id": "`+name+`"`).Replace(string(listManifest(name, version))))
}

// shippedZed is the files of the plugin zed 1.0.0 as a release ships them, and
// the digest of their bundle.
func shippedZed() (map[string]string, string) {
	manifest, module := ownManifest("zed", "1.0.0"), listWasm()
	b := pluginbundle.BundleOf([]model.File{{Path: "plugin.json", Data: manifest}, {Path: "plugin.wasm", Data: module}, {Path: "testdata/a.txt", Data: []byte("a\n")}})
	return map[string]string{
		"plugins/zed/1.0.0/plugin.json": string(manifest), "plugins/zed/1.0.0/plugin.wasm": string(module), "plugins/zed/1.0.0/testdata/a.txt": "a\n",
	}, string(b.Read)
}

// pinnedPlugins is a project whose pin names a release that ships zed 1.0.0,
// with rows for its lock's plugins, and its bundles. The folder of the project
// holds a plugin of its own, "own", which only the disk's reader answers.
func pinnedPlugins(t *testing.T, rows []model.LockPlugin, edit func(map[string]string)) (*porttest.World, *coreapi.PinnedBundles, project.Loaded) {
	t.Helper()
	ships, _ := shippedZed()
	w, b, l, _ := pinnedWith(t, ships, rows, edit)
	return w, b, l
}

// pinnedWith is pinnedPlugins over a release that ships the files ships, with
// what reads the releases cache.
func pinnedWith(t *testing.T, ships map[string]string, rows []model.LockPlugin, edit func(map[string]string)) (*porttest.World, *coreapi.PinnedBundles, project.Loaded, coreapi.Releases) {
	t.Helper()
	w, l, a := releasePinFrom(t, bookFrom, func(*model.Book) {}, ships)
	doc, err := w.Ports().Tree.Read(l.Rulebook, format.RulebookFile)
	if err != nil && ships[format.RulebookFile] != leftOut {
		t.Fatal(err)
	}
	lock, err := project.WriteLockRecord(model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     l.Pin.Rulebook,
			Version:     l.Pin.Version,
			Fingerprint: l.Records.Lock.First().Fingerprint,
			Files:       []model.LockFile{{Path: format.RulebookFile, Digest: digest.Prefixed(doc)}},
			Plugins:     rows,
		}},
		Tools: []model.LockFile{},
	})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		".git": "gitdir: elsewhere\n", ".gragas/lock.json": string(lock), "sub/a.txt": "a\n",
		".gragas/pin.json": onePin(`"name":"example","source":"`+l.Pin.Source+`","version":"0.9.0"`, `"part:base"`),
	}
	if edit != nil {
		edit(files)
	}
	// the folder below is a root of its own, as one a command runs in is
	if _, err := w.Ports().Tree.OpenIn(w.Seed("/proj", files), "sub"); err != nil {
		t.Fatal(err)
	}
	own := &porttest.Bundles{}
	for _, root := range []string{"/proj", "/proj/sub"} {
		own.Put(root, model.PluginRef{Name: "own", Version: "1.0.0"}, listManifest("own", "1.0.0"), listWasm())
	}
	own.Put("/proj/book", model.PluginRef{Name: "book", Version: "1.0.0"}, listManifest("book", "1.0.0"), listWasm())
	p := w.Ports()
	return w, coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own: own, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
		Cache: a.Releases.Cache, PinFile: ".gragas/pin.json", Lock: ".gragas/lock.json",
	}), l, a.Releases
}

func zedRow(sum string) []model.LockPlugin {
	return []model.LockPlugin{{Name: "zed", Version: "1.0.0", Digest: sum}}
}

// TestAPinnedProjectsPluginsAreTheReleases: the plugins of a project with a pin
// are its lock's rows, from the project's root and from a folder below it, and
// a bundle is the files the release ships, with the lock's digest and the sum
// of the bytes. The plugin that lies in the project's own folder is not one.
//
// Risk: a file of the project decides what runs. Planted: Own read for a
// project with a pin.
func TestAPinnedProjectsPluginsAreTheReleases(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	_, b, _ := pinnedPlugins(t, zedRow(sum), nil)
	ref := model.PluginRef{Name: "zed", Version: "1.0.0"}
	for _, root := range []string{"/proj", "/proj/sub"} {
		refs, err := b.List(t.Context(), root)
		if err != nil || !slices.Equal(refs, []model.PluginRef{ref}) {
			t.Fatalf("List(%s) = %v, %v; want zed 1.0.0 alone", root, refs, err)
		}
		got, err := b.Read(t.Context(), root, ref)
		if err != nil {
			t.Fatalf("Read(%s) = %v", root, err)
		}
		if string(got.Manifest) != ships["plugins/zed/1.0.0/plugin.json"] || string(got.Module) != ships["plugins/zed/1.0.0/plugin.wasm"] || len(got.Other) != 1 {
			t.Errorf("Read(%s) is not the files the release ships: %d others", root, len(got.Other))
		}
		if string(got.Locked) != sum || string(got.Read) != sum {
			t.Errorf("Read(%s): the lock's digest %s and the read's %s, want both %s", root, got.Locked, got.Read, sum)
		}
		if _, err := b.Read(t.Context(), root, model.PluginRef{Name: "own", Version: "1.0.0"}); !errors.Is(err, port.ErrNotInstalled) {
			t.Errorf("the project's own plugin: %v, want ErrNotInstalled", err)
		}
	}
}

// TestAPinnedProjectsBundleCarriesTheLocksDigest: a lock whose digest is not
// the one of the release's files is answered with both, so the opener refuses
// the bundle; a row the release ships no folder for is not installed.
//
// Risk: the digest that was approved is not the one of what runs. Planted: the
// sum of the files given as the lock's digest.
func TestAPinnedProjectsBundleCarriesTheLocksDigest(t *testing.T) {
	t.Parallel()
	_, sum := shippedZed()
	other := digest.Prefixed([]byte("other"))
	_, b, _ := pinnedPlugins(t, append([]model.LockPlugin{{Name: "gone", Version: "1.0.0", Digest: other}}, zedRow(other)...), nil)
	got, err := b.Read(t.Context(), "/proj", model.PluginRef{Name: "zed", Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Locked) != other || string(got.Read) != sum {
		t.Errorf("the lock's digest %s and the read's %s, want %s and %s", got.Locked, got.Read, other, sum)
	}
	if _, err := pluginbundle.Judge(model.PluginRef{Name: "zed", Version: "1.0.0"}, got); !errors.Is(err, port.ErrDigest) {
		t.Errorf("Judge = %v, want ErrDigest", err)
	}
	if _, err := b.Read(t.Context(), "/proj", model.PluginRef{Name: "gone", Version: "1.0.0"}); !errors.Is(err, port.ErrNotInstalled) {
		t.Errorf("a row the release does not ship: %v, want ErrNotInstalled", err)
	}
}

// TestAPinnedProjectThatCannotBeReadHasNoOtherPlugins: a pin or a lock that is
// refused, a row that is no plugin's name, and a lock at another fingerprint
// than the copy's each end the read, and the project's own folder is not read
// in their place. A pin with no lock has no plugin.
//
// Risk: breaking the pin is a way to have the project's own files run. Planted:
// Own read after any refusal of the pin.
func TestAPinnedProjectThatCannotBeReadHasNoOtherPlugins(t *testing.T) {
	t.Parallel()
	_, sum := shippedZed()
	ref := model.PluginRef{Name: "zed", Version: "1.0.0"}
	for name, c := range map[string]struct {
		rows  []model.LockPlugin
		edit  func(map[string]string)
		lists bool
	}{
		"a pin that is no JSON":  {zedRow(sum), func(f map[string]string) { f[".gragas/pin.json"] = "{" }, false},
		"a lock that is no JSON": {zedRow(sum), func(f map[string]string) { f[".gragas/lock.json"] = "{" }, false},
		"a row of no plugin's name": {[]model.LockPlugin{{Name: "../zed", Version: "1.0.0", Digest: sum}},
			nil, false},
		"another fingerprint": {zedRow(sum), func(f map[string]string) {
			var held model.LockRecord
			held, err := project.ReadLockRecord("lock.json", []byte(f[".gragas/lock.json"]))
			if err != nil {
				t.Fatal(err)
			}
			f[".gragas/lock.json"] = strings.Replace(f[".gragas/lock.json"], held.First().Fingerprint, digest.Prefixed([]byte("another")), 1)
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, b, _ := pinnedPlugins(t, c.rows, c.edit)
			refs, err := b.List(t.Context(), "/proj")
			if (err == nil) != c.lists || (err != nil && len(refs) != 0) {
				t.Errorf("List = %v, %v", refs, err)
			}
			for _, r := range []model.PluginRef{ref, {Name: "own", Version: "1.0.0"}} {
				if got, err := b.Read(t.Context(), "/proj", r); err == nil {
					t.Errorf("Read(%v) = a bundle of %d bytes, want a refusal", r, len(got.Module))
				}
			}
		})
	}
	_, b, _ := pinnedPlugins(t, nil, func(f map[string]string) { delete(f, ".gragas/lock.json") })
	if refs, err := b.List(t.Context(), "/proj"); err != nil || len(refs) != 0 {
		t.Errorf("a pin with no lock: List = %v, %v; want none", refs, err)
	}
}

// TestAFolderWithNoPinHasThePluginsOnItsDisk: a folder that holds a rulebook,
// below a pin too, and one with no pin, are read by the disk's reader.
//
// Risk: a rulebook's author can no longer run the plugins of the rulebook.
// Planted: the rulebook's file not looked for.
func TestAFolderWithNoPinHasThePluginsOnItsDisk(t *testing.T) {
	t.Parallel()
	_, sum := shippedZed()
	for name, edit := range map[string]func(map[string]string){
		"no pin":              func(f map[string]string) { delete(f, ".gragas/pin.json") },
		"no repository":       func(f map[string]string) { delete(f, ".gragas/pin.json"); delete(f, ".git") },
		"a rulebook's folder": func(f map[string]string) { f["sub/"+format.RulebookFile] = "{}\n" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, b, _ := pinnedPlugins(t, zedRow(sum), edit)
			refs, err := b.List(t.Context(), "/proj/sub")
			if want := []model.PluginRef{{Name: "own", Version: "1.0.0"}}; err != nil || !slices.Equal(refs, want) {
				t.Errorf("List = %v, %v; want %v", refs, err, want)
			}
		})
	}
}

// TestAProjectThatPinsAFolderHasThePluginsOfThatFolder: a pin of a rulebook's
// folder in the same repository gives the plugins that folder holds, from the
// project's root and from below it, and not those of the folder asked.
//
// Risk: a project beside its rulebook runs plugins nobody keeps there. Planted:
// Own read at the folder asked.
func TestAProjectThatPinsAFolderHasThePluginsOfThatFolder(t *testing.T) {
	t.Parallel()
	_, b, _ := pinnedPlugins(t, nil, func(f map[string]string) {
		delete(f, ".gragas/lock.json")
		f[".gragas/pin.json"] = onePin(`"name":"example","source":"book"`, `"part:base"`)
		f["book/"+format.RulebookFile] = "{}\n"
	})
	want := model.PluginRef{Name: "book", Version: "1.0.0"}
	for _, root := range []string{"/proj", "/proj/sub"} {
		if refs, err := b.List(t.Context(), root); err != nil || !slices.Equal(refs, []model.PluginRef{want}) {
			t.Errorf("List(%s) = %v, %v; want %v alone", root, refs, err, want)
		}
		if got, err := b.Read(t.Context(), root, want); err != nil || len(got.Module) == 0 {
			t.Errorf("Read(%s) = a module of %d bytes, %v; want the folder's bundle", root, len(got.Module), err)
		}
	}
}

// TestARulebookBesideAReleasesPinIsRefused: a folder that holds a rulebook and
// the pin of a release has the plugins of neither, asked for from that folder
// and from one below it, and both files are named. A pin there that cannot be
// read is refused too, and the pin of a folder leaves the rulebook its own.
//
// Risk: a rulebook's file laid beside a pin has the project's own plugins run
// in place of the release's. Planted: the rulebook's file looked at alone, and
// the pin's folder not looked at from below.
func TestARulebookBesideAReleasesPinIsRefused(t *testing.T) {
	t.Parallel()
	_, sum := shippedZed()
	own := model.PluginRef{Name: "own", Version: "1.0.0"}
	for name, c := range map[string]struct {
		pin  string
		root string
		says []string
	}{
		"a release's pin":        {"", "/proj", []string{format.RulebookFile, ".gragas/pin.json"}},
		"a release's pin, below": {"", "/proj/sub", []string{format.RulebookFile, ".gragas/pin.json"}},
		"a pin that is no JSON":  {"{", "/proj", []string{".gragas/pin.json"}},
		"the pin of a folder":    {onePin(`"name":"example","source":"book"`, `"part:base"`), "/proj", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, b, _ := pinnedPlugins(t, zedRow(sum), func(f map[string]string) {
				f[format.RulebookFile] = "{}\n"
				if c.pin != "" {
					f[".gragas/pin.json"] = c.pin
				}
			})
			refs, err := b.List(t.Context(), c.root)
			got, rerr := b.Read(t.Context(), c.root, own)
			if c.says == nil {
				if err != nil || rerr != nil || !slices.Equal(refs, []model.PluginRef{own}) || len(got.Module) == 0 {
					t.Errorf("List = %v, %v, and Read = %d bytes, %v; want the rulebook's own", refs, err, len(got.Module), rerr)
				}
				return
			}
			for call, err := range map[string]error{"List": err, "Read": rerr} {
				if !errors.Is(err, coreapi.ErrNotReady) {
					t.Fatalf("%s = %v, want ErrNotReady", call, err)
				}
				for _, want := range c.says {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("%s says %q, and does not name %s", call, err, want)
					}
				}
			}
			if len(refs) != 0 || len(got.Module) != 0 {
				t.Errorf("the refusal came with %v and a module of %d bytes", refs, len(got.Module))
			}
		})
	}
}

// TestThePluginsOfEachRulebookAreItsOwnReleases: a project that holds two
// rulebooks has the plugins of both, each read from the release of its own
// rulebook and held to that one's lock; a plugin of the second with no row ends
// the plan, and a second lock at another fingerprint ends the read of its plugin
// alone.
//
// Risk: a plugin of the second rulebook is taken from the first one's release, or
// is held to nothing. Planted: the first entry's copy given for each.
func TestThePluginsOfEachRulebookAreItsOwnReleases(t *testing.T) {
	t.Parallel()
	const from, table, at = "https://example.com/other.git", "rulebook.json", "plugins/yak/2.0.0/"
	zed, yak := model.PluginRef{Name: "zed", Version: "1.0.0"}, model.PluginRef{Name: "yak", Version: "2.0.0"}
	manifest, module := ownManifest("yak", "2.0.0"), listWasm()
	bundle := pluginbundle.BundleOf([]model.File{{Path: "plugin.json", Data: manifest}, {Path: "plugin.wasm", Data: module}})
	for name, c := range map[string]struct {
		edit          func(*model.LockRecord)
		lacks, unread bool
	}{
		"both whole":                  {func(*model.LockRecord) {}, false, false},
		"no row in the second":        {func(l *model.LockRecord) { l.Head().Plugins = nil }, true, true},
		"nor its files":               {func(l *model.LockRecord) { l.Head().Plugins, l.Head().Files = nil, nil }, true, true},
		"the second at another print": {func(l *model.LockRecord) { l.Head().Fingerprint = digest.Prefixed([]byte("another")) }, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, sum := shippedZed()
			w, b, l := pinnedPlugins(t, zedRow(sum), nil)
			p := w.Ports()
			doc, err := p.Tree.Read(l.Rulebook, format.RulebookFile)
			if err != nil {
				t.Fatal(err)
			}
			tag := map[string]string{format.RulebookFile: string(doc), at + "plugin.json": string(manifest), at + "plugin.wasm": string(module)}
			hash := porttest.TreeSum(tag)
			w.SeedRelease(from, parentTag, tag)
			if _, err := release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, releasesCache, release.Want{Source: from, Version: "0.9.0", ContentHash: hash}, nil); err != nil {
				t.Fatal(err)
			}
			lock := model.LockRecord{
				Rulebooks: []model.LockRulebook{{
					Release:     "other",
					Version:     "0.9.0",
					Fingerprint: hash,
					Files:       []model.LockFile{{Path: table}, {Path: at + "plugin.json"}, {Path: at + "plugin.wasm"}},
					Plugins:     []model.LockPlugin{{Name: "yak", Version: "2.0.0", Digest: string(bundle.Read)}},
				}},
			}
			c.edit(&lock)
			other := project.Loaded{PinPath: l.PinPath, Pin: model.Pin{Rulebook: "other", Source: from, Version: "0.9.0", Format: 1}}
			other.Records.Lock = &lock
			coreapi.HoldsToo(b, other)

			want := []model.PluginRef{zed, yak}
			if c.lacks {
				want = want[:1]
			}
			if refs, err := b.List(t.Context(), "/proj"); err != nil || !slices.Equal(refs, want) {
				t.Errorf("List = %v, %v; want %v", refs, err, want)
			}
			if got, err := b.Read(t.Context(), "/proj", zed); err != nil || string(got.Read) != sum {
				t.Errorf("the first rulebook's plugin: %s, %v; want %s", got.Read, err, sum)
			}
			got, err := b.Read(t.Context(), "/proj", yak)
			if c.unread != (err != nil) || (err == nil && (string(got.Manifest) != string(manifest) || got.Read != bundle.Read || got.Locked != bundle.Read)) {
				t.Errorf("the second rulebook's plugin: %s, locked %s, %v; want %s of its own release, refused %v", got.Read, got.Locked, err, bundle.Read, c.unread)
			}
			_, err = coreapi.ShowLock(t.Context(), b, p.Trust, p.Tree, "/proj")
			if _, ok := errors.AsType[*coreapi.UnrowedLock](err); ok != c.lacks {
				t.Errorf("the plan ends on %v; want a lock that lacks a row: %v", err, c.lacks)
			}
		})
	}
}

// TestAPluginFileChangedInTheCacheIsRefused: a file of the copy that is not the
// one the release lists is refused, before the first bundle is read and after
// the copy was held in the same run.
//
// Risk: the bytes that run are not those that were held. Planted: listedFile's
// digest not compared.
func TestAPluginFileChangedInTheCacheIsRefused(t *testing.T) {
	t.Parallel()
	_, sum := shippedZed()
	ref := model.PluginRef{Name: "zed", Version: "1.0.0"}
	for name, first := range map[string]bool{"before the copy is held": false, "after it was held": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, b, l := pinnedPlugins(t, zedRow(sum), nil)
			if first {
				if _, err := b.Read(t.Context(), "/proj", ref); err != nil {
					t.Fatal(err)
				}
			}
			files, _ := shippedZed()
			doc, err := w.Ports().Tree.Read(l.Rulebook, format.RulebookFile)
			if err != nil {
				t.Fatal(err)
			}
			files[format.RulebookFile] = string(doc)
			files["plugins/zed/1.0.0/plugin.wasm"] = "\x00asm\x01\x00\x00\x00another"
			w.Seed(string(l.Rulebook), files)
			if got, err := b.Read(t.Context(), "/proj", ref); err == nil {
				t.Errorf("Read = a bundle of %d bytes, want a refusal", len(got.Module))
			}
		})
	}
}
