package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/scaletest"
)

// copyingStore is the store with a speed copy over the host's own Writer and
// Lock, and the folder of the copies. A fault of the copy is red: the files
// answer in its place, so nothing else would show it.
func copyingStore(t *testing.T) (port.Store, string) {
	t.Helper()
	return copyingStoreOf(t, scaletest.TableFiles(), scaletest.Fill()...)
}

// copyingStoreOf is copyingStore of the tables and the fill a caller names.
func copyingStoreOf(t *testing.T, files map[string]string, fill ...string) (port.Store, string) {
	t.Helper()
	tree := newTree(t)
	root, err := tree.Open(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return hoststore.WithCache(files, &hoststore.Cache{
		Dir: root, Version: "v1", Threshold: func(context.Context, []model.StoreFile) int { return 1 },
		// the scale tests are not about time: under the race detector a
		// query over 20,000 rules passes the product's 10 s
		QueryTime: 2 * time.Minute,
		Lock:      &hostfs.Lock{Dir: testenv.TempDir(t), Clock: clock.Clock{}}, Writer: hostfs.Writer{Tree: tree},
		Report: func(msg string) { t.Errorf("the copy: %s", msg) },
	}, fill...), string(root)
}

// TestTheSpeedCopyIsKeptAndReadThroughTheHostsWriter: over the disk's Writer,
// which writes in no root its Tree did not open, the first load keeps a copy
// and removes the oldest of another version's, and the second reads that copy.
// Risk: a Writer that refuses the cache's folders fails no load, so every
// command loads the files and nobody is told.
func TestTheSpeedCopyIsKeptAndReadThroughTheHostsWriter(t *testing.T) {
	t.Parallel()
	b, err := scaletest.Rules(45)
	if err != nil {
		t.Fatal(err)
	}
	s, dir := copyingStore(t)
	old := filepath.Join(dir, "v0")
	if err := os.Mkdir(old, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		path := filepath.Join(old, fmt.Sprintf("%d.duckdb", i))
		if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		built := time.Date(2000, 1, 1, 0, i, 0, 0, time.UTC)
		if err := os.Chtimes(path, built, built); err != nil {
			t.Fatal(err)
		}
	}
	var kept []os.FileInfo
	for range 2 {
		rb, err := b.Load(t.Context(), s)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := scaletest.FileRules(t.Context(), rb, b.Written())
		if err != nil || len(rows.Rows) != b.Applying() {
			t.Errorf("%d rules apply, %v; want %d", len(rows.Rows), err, b.Applying())
		}
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
		found, err := filepath.Glob(filepath.Join(dir, "v1", "*.duckdb"))
		if err != nil || len(found) != 1 {
			t.Fatalf("copies %v, %v; want one", found, err)
		}
		info, err := os.Stat(found[0])
		if err != nil {
			t.Fatal(err)
		}
		kept = append(kept, info)
	}
	if !os.SameFile(kept[0], kept[1]) || !kept[0].ModTime().Equal(kept[1].ModTime()) {
		t.Error("the second load wrote the copy again; want it read")
	}
	left, err := filepath.Glob(filepath.Join(old, "*"))
	if err != nil || len(left) != 7 || filepath.Base(left[0]) != "1.duckdb" {
		t.Errorf("the other version has %v, %v; want its 7 newest", left, err)
	}
}
