package scaletest

import (
	"bytes"
	"errors"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"testing"

	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// rowsOf is the rows of each file the store is handed for a book of n rules.
func rowsOf(t *testing.T, n int) map[string][][]byte {
	t.Helper()
	b, err := Rules(n)
	if err != nil {
		t.Fatal(err)
	}
	w := porttest.NewWorld(t)
	w.SeedStore(porttest.StoreSeed{})
	rb, err := b.Load(t.Context(), w.Ports().Store)
	if err != nil {
		t.Fatal(err)
	}
	if err := rb.Close(); err != nil {
		t.Fatal(err)
	}
	rows := map[string][][]byte{}
	for _, f := range w.StoreLoaded()[0].Files {
		rows[f.Name] = bytes.Split(bytes.TrimSuffix(f.Data, []byte("\n")), []byte("\n"))
	}
	return rows
}

// seedFiles is every seed under testdata, by its folder and name.
func seedFiles(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := fs.WalkDir(seeds, "testdata", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := seeds.ReadFile(p)
		out[p] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEverySeedIsRepeatedForItsFolder(t *testing.T) {
	t.Parallel()
	const n = 45 // three areas, the last of five rules
	want := map[string]int{}
	for p, data := range seedFiles(t) {
		folder := path.Base(path.Dir(p))
		// Of rules 1 to 45, 10 have pairs and 9 relate to their area's first.
		copies, ok := map[string]int{"once": 1, "area": 3, "rule": n, "paired": 10, "related": 9}[folder]
		if !ok {
			t.Fatalf("%s is in no folder the generator reads", p)
		}
		want[path.Base(p)] += copies * bytes.Count(data, []byte("\n"))
	}
	got := map[string]int{}
	for name, rows := range rowsOf(t, n) {
		got[name] = len(rows)
		for _, row := range rows {
			if bytes.ContainsAny(row[1:len(row)-1], "{}") {
				t.Errorf("%s keeps a placeholder: %s", name, row)
			}
		}
	}
	// A seed whose name is no table's file would be missing here.
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the rows of each file = %v, want %v", got, want)
	}
}

func TestAnAreasMatcherIsNumberedAfterTheOnesWrittenOnce(t *testing.T) {
	t.Parallel()
	matchers := 0
	for p, data := range seedFiles(t) {
		if path.Base(path.Dir(p)) == "once" {
			matchers += bytes.Count(data, []byte(`"matcher_kind"`))
		}
	}
	if matchers != onceMatchers {
		t.Errorf("once/ holds %d matchers and the first area's is numbered %d", matchers, onceMatchers+1)
	}
}

func TestABookIsTheSameEachTimeAndHoldsARule(t *testing.T) {
	t.Parallel()
	a, errA := Rules(21)
	b, errB := Rules(21)
	if err := errors.Join(errA, errB); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("two books of 21 rules differ")
	}
	if got := []int{a.Applying(), a.areas()}; !slices.Equal(got, []int{13, 2}) {
		t.Errorf("a book of 21 rules has %v applying rules and areas, want 13 and 2", got)
	}
	if _, err := Rules(0); err == nil {
		t.Error("a book of no rules was made")
	}
}
