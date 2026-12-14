package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// isLockTable is whether a published table is one of the lock's five.
func isLockTable(name string) bool {
	return name == "lock" || strings.HasPrefix(name, "lock_")
}

// storeLockFilesOf is the record as the lock's tables' files hold it.
func storeLockFilesOf(t *testing.T, l model.LockRecord) []model.StoreFile {
	t.Helper()
	rows, err := project.LockRows(l)
	if err != nil {
		t.Fatal(err)
	}
	names := contract.TableFiles()
	var files []model.StoreFile
	for table, data := range rows {
		files = append(files, model.StoreFile{Name: names[table], Data: data})
	}
	return files
}

// A lock written to its files, loaded through the adapter and read back with
// Select, writes byte-equal to what it was read from. It fails until the
// adapter loads files, which waits for go-sql's load from bytes to be tagged
// (the attach point is write in internal/host/store/rulebook.go).
func TestTheLockLoadedThroughTheStoreWritesBackByteEqual(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"full", "least"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, err := os.ReadFile("../../internal/core/project/testdata/lock/" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			rec, err := project.ReadLockRecord(name+".json", want)
			if err != nil {
				t.Fatal(err)
			}
			lockTables := contract.Tables()[:0:0]
			for _, tb := range contract.Tables() {
				if isLockTable(tb.Name) {
					lockTables = append(lockTables, tb)
				}
			}
			rb, err := store.New(contract.TableFiles()).Load(t.Context(), lockTables, nil, nil, storeLockFilesOf(t, rec))
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			t.Cleanup(func() { _ = rb.Close() })
			got, ok := selectStoredLock(t, rb)
			if !ok {
				t.Fatal("the lock table holds no row: the store loaded none of the lock's files")
			}
			out, err := project.WriteLockRecord(got)
			if err != nil {
				t.Fatalf("write back: %v", err)
			}
			if !bytes.Equal(out, want) {
				t.Fatalf("the lock read through the store writes back as\n%s\nwant\n%s", out, want)
			}
		})
	}
}

// selectLock reads the record back from the five tables. It answers false when
// the lock table holds no row, which is a store that loaded no files.
func selectStoredLock(t *testing.T, rb port.Rulebook) (model.LockRecord, bool) {
	t.Helper()
	ask := func(q string) [][]any {
		t.Helper()
		rows, err := rb.Select(t.Context(), q)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return rows.Rows
	}
	s := func(v any) string {
		if v == nil {
			return ""
		}
		return v.(string)
	}
	head := ask(`SELECT release, version, fingerprint, "commit", format FROM lock`)
	if len(head) == 0 {
		return model.LockRecord{}, false
	}
	l := model.LockRecord{Release: s(head[0][0]), Version: s(head[0][1]), Fingerprint: s(head[0][2]), Commit: s(head[0][3]), Format: int(head[0][4].(int64))}
	for _, r := range ask(`SELECT path, digest FROM lock_files ORDER BY path`) {
		l.Files = append(l.Files, model.LockFile{Path: s(r[0]), Digest: s(r[1])})
	}
	for _, r := range ask(`SELECT path, digest FROM lock_tools ORDER BY path`) {
		l.Tools = append(l.Tools, model.LockFile{Path: s(r[0]), Digest: s(r[1])})
	}
	for _, r := range ask(`SELECT name, version, digest FROM lock_plugins ORDER BY name`) {
		l.Plugins = append(l.Plugins, model.LockPlugin{Name: s(r[0]), Version: s(r[1]), Digest: s(r[2])})
	}
	for _, r := range ask(`SELECT who, day, plan, command FROM lock_accepted ORDER BY entry`) {
		l.Accepted = append(l.Accepted, model.LockAccepted{Who: s(r[0]), When: s(r[1]), Plan: s(r[2]), Command: s(r[3])})
	}
	return l, true
}
