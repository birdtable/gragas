package project_test

import (
	"bytes"
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// FuzzParseWeakerRecord: the record is a file any pull request can write. No
// bytes crash the reader, and what reads is written and read again the same.
func FuzzParseWeakerRecord(f *testing.F) {
	for _, seed := range []string{
		`{"format":1,"kind":"tool","tool":"lint"}`,
		`{"everywhere":true,"file":"a.cfg","format":1,"kind":"weaker","rule":"a.1","text":"x","theirs":"off","tool":"lint"}`,
		`{"file":"a.cfg","format":1,"kind":"weaker","rule":"a.1","text":"x","theirs":"off","tool":"lint"}`,
		`{"file":"a.cfg","folder":"pkg","format":1,"kind":"weaker-value","rule":"a.1","theirs":"9","tool":"lint"}`,
		`{"format":1,"kind":"comment-tool","tool":"lint"}`,
		`{"file":"a.go","format":1,"kind":"comment","rule":"a.1","text":"//nolint","tool":"lint"}`,
		`{"format":1,"kind":"findings-tool","tool":"lint"}`,
		`{"count":3,"file":"a.go","format":1,"kind":"findings","rule":"a.1","tool":"lint"}`,
	} {
		f.Add([]byte(seed + "\n"))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		first, err := project.ParseWeakerRecord("record", data)
		if err != nil {
			return
		}
		written, err := project.RenderWeakerRecord(first)
		if err != nil {
			t.Fatalf("what was read is not written: %v", err)
		}
		again, err := project.ParseWeakerRecord("record", written)
		if err != nil {
			t.Fatalf("what was written is not read: %v\n%s", err, written)
		}
		if a, b := inOneOrder(first), inOneOrder(again); !reflect.DeepEqual(a, b) {
			t.Fatalf("read %+v\nand then %+v", a, b)
		}
		if twice, err := project.RenderWeakerRecord(again); err != nil || !bytes.Equal(twice, written) {
			t.Fatalf("written twice differs (%v):\n%s\n%s", err, written, twice)
		}
	})
}

// inOneOrder is r with its lines in one order, whatever the file's.
func inOneOrder(r project.WeakerRecord) project.WeakerRecord {
	r.Lines, r.Comments, r.Findings = sortedByText(r.Lines), sortedByText(r.Comments), sortedByText(r.Findings)
	return r
}

func sortedByText[T any](in []T) []T {
	return slices.SortedFunc(slices.Values(in), func(a, b T) int { return cmp.Compare(fmt.Sprintf("%#v", a), fmt.Sprintf("%#v", b)) })
}
