package fs_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

func testLimits() hostfs.Limits {
	return hostfs.Limits{Module: 1024, File: 256, Total: 4096, Lock: 4096}
}

func theStandin() model.PluginRef { return model.PluginRef{Name: "standin", Version: "1.0.0"} }

func lockOf(d model.Digest) string {
	return `{"contract": 4, "plugins": [` + entryOf("standin", d) + `]}` + "\n"
}

// entryOf is the lock's entry of name at 1.0.0 with digest d.
func entryOf(name string, d model.Digest) string {
	return `{"name": "` + name + `", "version": "1.0.0", "source": "file:` + name + `", "digest": "` + string(d) + `"}`
}

const aDigest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

// folderAt is the folder of ref under dir.
func folderAt(dir string, ref model.PluginRef) string {
	return filepath.Join(dir, "plugins", ref.Name, ref.Version)
}

// put installs a bundle of these files under ref at dir and locks it at its
// digest, as the lock's writer takes it.
func put(t *testing.T, dir string, ref model.PluginRef, manifest, module []byte, other ...model.File) {
	t.Helper()
	files := append([]model.File{{Path: pluginbundle.ManifestFile, Data: manifest}, {Path: pluginbundle.ModuleFile, Data: module}}, other...)
	for _, f := range files {
		write(t, folderAt(dir, ref), map[string]string{f.Path: string(f.Data)})
	}
	lock := filepath.Join(dir, "plugins", "lock.json")
	var entries []hostfs.LockEntry
	if raw, err := os.ReadFile(lock); err == nil {
		if entries, err = hostfs.DecodePluginLock(raw); err != nil {
			t.Fatal(err)
		}
	}
	entries = append(entries, hostfs.LockEntry{Ref: ref, Source: "file:" + ref.Name, Digest: pluginbundle.Digest(files)})
	write(t, dir, map[string]string{"plugins/lock.json": string(hostfs.EncodePluginLock(entries))})
}

// bundlesIn is the Bundles over a new tree, within limits.
func bundlesIn(t *testing.T, limits hostfs.Limits) hostfs.Bundles {
	t.Helper()
	return hostfs.NewBundles(newTree(t), limits)
}

func TestBundlesAreAPort(t *testing.T) {
	t.Parallel()
	contracttest.Bundles(t, func(t *testing.T) contracttest.BundlesSetup {
		t.Helper()
		dir := testenv.TempDir(t)
		return contracttest.BundlesSetup{
			Bundles: bundlesIn(t, testLimits()),
			Root:    dir,
			Put: func(t *testing.T, ref model.PluginRef, manifest, module []byte, other ...model.File) {
				t.Helper()
				put(t, dir, ref, manifest, module, other...)
			},
			Change: func(t *testing.T, ref model.PluginRef, module []byte) {
				t.Helper()
				write(t, folderAt(dir, ref), map[string]string{"plugin.wasm": string(module)})
			},
			Add: func(t *testing.T, ref model.PluginRef, f model.File) {
				t.Helper()
				write(t, folderAt(dir, ref), map[string]string{f.Path: string(f.Data)})
			},
		}
	})
}

func TestTheLockIsStrict(t *testing.T) {
	t.Parallel()
	ok := lockOf(aDigest)
	one := entryOf("standin", aDigest)
	bad := map[string]string{
		"an unknown key":          strings.Replace(ok, `"contract": 4,`, `"contract": 4, "extra": 1,`, 1),
		"a contract not whole":    strings.Replace(ok, `"contract": 4`, `"contract": "three"`, 1),
		"a newer contract":        strings.Replace(ok, `"contract": 4`, `"contract": 5`, 1),
		"a key twice":             strings.Replace(ok, `"contract": 4,`, `"contract": 4, "contract": 4,`, 1),
		"a digest of a bad form":  strings.Replace(ok, aDigest, "sha256:abc", 1),
		"a name twice":            strings.Replace(ok, one, one+", "+one, 1),
		"an entry key unknown":    strings.Replace(ok, `"source"`, `"other": 1, "source"`, 1),
		"a name of a bad form":    strings.Replace(ok, `"standin"`, `"Stand_In"`, 1),
		"a version of a bad form": strings.Replace(ok, `"1.0.0"`, `"1.0"`, 1),
		"an unsorted list":        strings.Replace(ok, one, entryOf("zeta", aDigest)+", "+one, 1),
		"a lock that is YAML":     "version: 1\nplugins: []\n",
	}
	for name, text := range bad {
		if _, err := hostfs.DecodePluginLock([]byte(text)); err == nil {
			t.Errorf("%s was read", name)
		}
	}
	// The two refusals that read nothing again name the entry.
	for name, want := range map[string][]string{
		"a name twice":     {"standin@1.0.0 is listed twice"},
		"an unsorted list": {"standin@1.0.0 is out of order"},
	} {
		_, err := hostfs.DecodePluginLock([]byte(bad[name]))
		for _, w := range want {
			if err == nil || !strings.Contains(err.Error(), w) {
				t.Errorf("%s: the refusal is %v, want it to hold %q", name, err, w)
			}
		}
	}
	got, err := hostfs.DecodePluginLock([]byte(ok))
	if err != nil || len(got) != 1 || got[0].Ref != theStandin() {
		t.Fatalf("the good lock: %v, %v", got, err)
	}
	written := hostfs.EncodePluginLock(got)
	back, err := hostfs.DecodePluginLock(written)
	if err != nil || len(back) != 1 || back[0] != got[0] {
		t.Errorf("the lock written is not read back: %v, %v\n%s", back, err, written)
	}
	if string(hostfs.EncodePluginLock(back)) != string(written) {
		t.Error("the lock is written two ways")
	}
}

func TestListNamesWhatTheLockHolds(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	put(t, dir, theStandin(), []byte("m"), []byte("w"))
	// A folder the lock does not name is no plugin.
	write(t, dir, map[string]string{"plugins/other/1.0.0/plugin.json": "name: other\n"})
	b := bundlesIn(t, testLimits())
	got, err := b.List(context.Background(), dir)
	if err != nil || len(got) != 1 || got[0] != theStandin() {
		t.Fatalf("List = %v, %v", got, err)
	}
	// An entry with no folder is an error that names it.
	lone := testenv.TempDir(t)
	write(t, lone, map[string]string{"plugins/lock.json": lockOf(aDigest)})
	_, err = b.List(context.Background(), lone)
	if err == nil || !strings.Contains(err.Error(), "standin@1.0.0") || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("List of an entry with no folder = %v", err)
	}
}

func TestAnAmbiguousNameIsRefusedAndNoVersionIsPicked(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	two := `{"contract": 4, "plugins": [` + entryOf("standin", aDigest) + `, {"name": "standin", "version": "1.0.1", "source": "file:standin", "digest": "` + aDigest + `"}]}` + "\n"
	write(t, dir, map[string]string{"plugins/lock.json": two})
	b := bundlesIn(t, testLimits())
	ref, err := b.Find(t.Context(), dir, "standin")
	if err == nil || ref != (model.PluginRef{}) || !strings.Contains(err.Error(), "standin@1.0.0 and standin@1.0.1") {
		t.Errorf("Find = %v, %v: want a refusal naming both and no pick", ref, err)
	}
	if _, err := b.Find(t.Context(), dir, "absent"); !errors.Is(err, port.ErrNotInstalled) {
		t.Errorf("Find of a name not held = %v", err)
	}
	one := testenv.TempDir(t)
	write(t, one, map[string]string{"plugins/lock.json": lockOf(aDigest)})
	if ref, err := b.Find(t.Context(), one, "standin"); err != nil || ref != theStandin() {
		t.Errorf("Find of one version = %v, %v", ref, err)
	}
}

// TestReadRefusesWhatItCannotReadAsTheBundlesOwn: each row makes one bundle
// the reader refuses, with the file named; the bound rows are one byte over.
func TestReadRefusesWhatItCannotReadAsTheBundlesOwn(t *testing.T) {
	t.Parallel()
	limits := hostfs.Limits{Module: 100, File: 50, Total: 70000, Lock: 4096}
	tight := hostfs.Limits{Module: 100, File: 50, Total: 160, Lock: 4096}
	ref := theStandin()
	rows := map[string]struct {
		edit func(t *testing.T, dir string)
		want string
	}{
		"a module a byte over its bound": {func(t *testing.T, dir string) {
			t.Helper()
			write(t, folderAt(dir, ref), map[string]string{"plugin.wasm": strings.Repeat("m", 101)})
		}, "plugin.wasm"},
		"a manifest a byte over its bound": {func(t *testing.T, dir string) {
			t.Helper()
			write(t, folderAt(dir, ref), map[string]string{"plugin.json": strings.Repeat("y", pluginbundle.MaxManifest+1)})
		}, "plugin.json"},
		"another file a byte over its bound": {func(t *testing.T, dir string) {
			t.Helper()
			write(t, folderAt(dir, ref), map[string]string{"testdata/big": strings.Repeat("o", 51)})
		}, "testdata/big"},
		"a bundle a byte over its total": {func(t *testing.T, dir string) {
			t.Helper()
			// 10 + 100 + 50 = 160 holds; one more byte of the last file does not.
			write(t, folderAt(dir, ref), map[string]string{"plugin.json": strings.Repeat("y", 10), "plugin.wasm": strings.Repeat("m", 100), "testdata/a": strings.Repeat("o", 50), "testdata/b": "x"})
		}, "a bundle may hold"},
		"a link to a file inside the root": func() struct {
			edit func(t *testing.T, dir string)
			want string
		} {
			return struct {
				edit func(t *testing.T, dir string)
				want string
			}{func(t *testing.T, dir string) {
				t.Helper()
				write(t, dir, map[string]string{"elsewhere.txt": "x"})
				testenv.Link(t, filepath.Join(dir, "elsewhere.txt"), filepath.Join(folderAt(dir, ref), "linked.txt"))
			}, "linked.txt"}
		}(),
		"a hard link to a file out of the root": {func(t *testing.T, dir string) {
			t.Helper()
			outside := filepath.Join(testenv.TempDir(t), "secret.txt")
			if err := os.WriteFile(outside, []byte("the secret"), 0o600); err != nil {
				t.Fatal(err)
			}
			write(t, folderAt(dir, ref), map[string]string{"testdata/keep": "k"})
			if err := os.Link(outside, filepath.Join(folderAt(dir, ref), "testdata", "x.txt")); err != nil {
				t.Fatal(err)
			}
		}, "x.txt"},
		"the lock a hard link to a file out of the root": {func(t *testing.T, dir string) {
			t.Helper()
			lock := filepath.Join(dir, "plugins", "lock.json")
			raw, err := os.ReadFile(lock)
			if err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(testenv.TempDir(t), "lock.json")
			if err := os.WriteFile(outside, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(lock); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(outside, lock); err != nil {
				t.Fatal(err)
			}
		}, "lock.json"},
		"the version folder linked out of the root": {func(t *testing.T, dir string) {
			t.Helper()
			elsewhere := testenv.TempDir(t)
			write(t, elsewhere, map[string]string{"plugin.json": "m", "plugin.wasm": "w"})
			folder := folderAt(dir, ref)
			if err := os.RemoveAll(folder); err != nil {
				t.Fatal(err)
			}
			testenv.Link(t, elsewhere, folder)
		}, ""},
	}
	for name, row := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := testenv.TempDir(t)
			put(t, dir, ref, []byte("m"), []byte("w"))
			row.edit(t, dir)
			l := limits
			if strings.HasPrefix(name, "a bundle a byte over its total") {
				l = tight
			}
			_, err := bundlesIn(t, l).Read(t.Context(), dir, ref)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Errorf("Read = %v, want a refusal naming %q", err, row.want)
			}
		})
	}
}
