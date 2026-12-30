package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestCitedFilesOverTheBoundTogetherAreNotRead: two files under the bound each, and over it together.
//
// Risk: a record that names many goldens has a check read all of them into memory.
//
// boundary: MaxCitedTotal
func TestCitedFilesOverTheBoundTogetherAreNotRead(t *testing.T) {
	t.Parallel()
	const half = proof.MaxCitedTotal / 2
	golden := func(path string) proof.RecordItem {
		return proof.RecordItem{Name: "golden", Values: proof.RecordValues{"path": path}}
	}
	record := &proof.Record{Items: []proof.RecordItem{golden("a"), golden("b")}}
	for _, c := range []struct {
		name     string
		size     int64
		tooLarge bool
		read     int
	}{{"at the bound", half, false, 2}, {"one byte over", half + 1, true, 0}} {
		read := 0
		check := &recordedCheck{files: rowFiles{
			entries: map[string]model.Entry{"a": {Size: half}, "b": {Size: c.size}},
			blobs: func(paths []string) ([][]byte, error) {
				read += len(paths)
				return make([][]byte, len(paths)), nil
			},
		}}
		_, tooLarge, err := check.named(record)
		if err != nil || tooLarge != c.tooLarge || read != c.read {
			t.Errorf("%s: tooLarge %t, read %d, %v", c.name, tooLarge, read, err)
		}
	}
}
