package git_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// putAll is the files a Fill is handed: each of files, by its path.
func putAll(files map[string]string) func(func(string, []byte) error) error {
	return func(put func(string, []byte) error) error {
		for at, text := range files {
			if err := put(at, []byte(text)); err != nil {
				return err
			}
		}
		return nil
	}
}

// printOf is the fingerprint of a folder that holds files.
func printOf(t *testing.T, g *git.Git, files map[string]string) string {
	t.Helper()
	sum, err := g.SumFiles(t.Context(), model.Root(filepath.ToSlash(filepath.Join(versions(t, files), "1.2.3"))))
	if err != nil {
		t.Fatal(err)
	}
	return sum.Fingerprint
}

// nothingFilled fails t when the releases cache holds a filled copy or what
// is left of one.
func nothingFilled(t *testing.T, rels string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(rels, "filled"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("the cache holds %v; want nothing left behind", entries)
	}
}

// TestAFilledCopyIsFoundByItsFingerprintAlone: a copy is placed under the
// fingerprint of its files and answered for that one, and another release's
// fingerprint meets neither it nor its folder.
func TestAFilledCopyIsFoundByItsFingerprintAlone(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	one, two := map[string]string{"bundle.json": "{}", "p/x.txt": "x"}, map[string]string{"bundle.json": "{}", "p/x.txt": "y"}
	first, second := printOf(t, g, one), printOf(t, g, two)
	if _, err := g.Filled(t.Context(), first); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("Filled before any Fill = %v; want port.ErrNotFetched", err)
	}
	root, err := g.Fill(t.Context(), first, putAll(one))
	if err != nil {
		t.Fatalf("Fill: %v", err)
	}
	if got, err := g.Filled(t.Context(), first); err != nil || got != root {
		t.Errorf("Filled = %q, %v; want %q", got, err, root)
	}
	if sum, err := g.SumFiles(t.Context(), root); err != nil || sum.Fingerprint != first {
		t.Errorf("the copy has the fingerprint %s, %v; want %s", sum.Fingerprint, err, first)
	}
	if _, err := g.Filled(t.Context(), second); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("Filled of another release's fingerprint = %v; want port.ErrNotFetched", err)
	}
	other, err := g.Fill(t.Context(), second, putAll(two))
	if err != nil || other == root {
		t.Errorf("Fill of another release = %q, %v; want a folder of its own", other, err)
	}
}

// TestACopyThatIsNotTheReleaseIsNotPlaced: files with another fingerprint, a
// name that leads out, a file no fingerprint covers, too many bytes and an
// error of the caller each end the Fill, and the cache is left with nothing.
func TestACopyThatIsNotTheReleaseIsNotPlaced(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	release := map[string]string{"bundle.json": "{}", "p/x.txt": "x"}
	want := printOf(t, g, release)
	with := func(at, text string) map[string]string {
		out := map[string]string{at: text}
		for k, v := range release {
			if k != at {
				out[k] = v
			}
		}
		return out
	}
	stop := errors.New("stop")
	for _, c := range []struct {
		name  string
		files func(func(string, []byte) error) error
		says  string
	}{
		{"a file changed", putAll(with("p/x.txt", "y")), "was asked for"},
		{"a file more", putAll(with("p/y.txt", "y")), "was asked for"},
		{"a file less", putAll(map[string]string{"bundle.json": "{}"}), "was asked for"},
		{"a name that leads out", putAll(with("../x.txt", "x")), "not a clean name inside a release"},
		{"a name from the root", putAll(with("/x.txt", "x")), "not a clean name inside a release"},
		{"a file below .git", putAll(with(".git/config", "x")), "no fingerprint covers"},
		{"more bytes than a release may hold", func(put func(string, []byte) error) error {
			return put("bundle.json", make([]byte, 256<<20+1))
		}, "bytes a release may hold"},
		{"an error of the caller", func(put func(string, []byte) error) error {
			return errors.Join(putAll(release)(put), stop)
		}, "stop"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, err := g.Fill(t.Context(), want, c.files)
			if err == nil || !strings.Contains(err.Error(), c.says) || root != "" {
				t.Errorf("Fill = %q, %v; want no folder and an error with %q", root, err, c.says)
			}
			nothingFilled(t, w.rels)
		})
	}
}

// TestAFingerprintInAnotherFormNamesNoFolder: only "t2:" and 64 lowercase hex
// digits name a filled copy, so no other text reaches a path of the cache.
func TestAFingerprintInAnotherFormNamesNoFolder(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	for _, c := range []struct{ name, hash string }{
		{"none", ""},
		{"the digits alone", strings.Repeat("a", 64)},
		{"another scheme", "t1:" + strings.Repeat("a", 64)},
		{"too short", "t2:" + strings.Repeat("a", 63)},
		{"upper case", "t2:" + strings.Repeat("A", 64)},
		{"a path", "t2:../" + strings.Repeat("a", 61)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := g.Filled(t.Context(), c.hash); err == nil || errors.Is(err, port.ErrNotFetched) {
				t.Errorf("Filled = %v; want the form refused", err)
			}
			if _, err := g.Fill(t.Context(), c.hash, putAll(map[string]string{"a": "a"})); err == nil {
				t.Error("Fill took the form")
			}
			nothingFilled(t, w.rels)
		})
	}
}

// TestACopyHoldsNoMoreFilesThanARelease: the file past the most a release may
// hold ends the Fill, and the cache is left with nothing.
func TestACopyHoldsNoMoreFilesThanARelease(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	handed := 0
	_, err := g.Fill(t.Context(), "t2:"+strings.Repeat("a", 64), func(put func(string, []byte) error) error {
		for ; handed < 20_100; handed++ {
			if err := put(fmt.Sprintf("f%d", handed), nil); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil || handed != 20_000 {
		t.Errorf("Fill took %d files, %v; want it ended after 20000", handed, err)
	}
	nothingFilled(t, w.rels)
}

// TestTwoFillsAtOnceLeaveOneCopy: runs that fill the same release at once all
// answer the one folder, and it holds the release.
func TestTwoFillsAtOnceLeaveOneCopy(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	release := map[string]string{"bundle.json": "{}", "p/x.txt": "x"}
	want := printOf(t, g, release)
	ctx := context.WithoutCancel(t.Context())
	roots, errs := make([]model.Root, 4), make([]error, 4)
	var all sync.WaitGroup
	for i := range roots {
		all.Go(func() { roots[i], errs[i] = g.Fill(ctx, want, putAll(release)) })
	}
	all.Wait()
	for i := range roots {
		if errs[i] != nil || roots[i] != roots[0] {
			t.Errorf("Fill %d = %q, %v; want %q", i, roots[i], errs[i], roots[0])
		}
	}
	if sum, err := g.SumFiles(ctx, roots[0]); err != nil || sum.Fingerprint != want {
		t.Errorf("the copy has the fingerprint %s, %v; want %s", sum.Fingerprint, err, want)
	}
	entries, err := os.ReadDir(filepath.Join(w.rels, "filled"))
	if err != nil || len(entries) != 1 {
		t.Errorf("the cache holds %v, %v; want the one copy", entries, err)
	}
}
