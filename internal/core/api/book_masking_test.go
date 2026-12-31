package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestALoadsEndingIsMaskedWhileAListIsHeld plants the stand-in name in the
// folder of a rulebook written in a newer format, which the load refuses with
// an error that names the file. With no list the error says the path whole,
// so the plant is shown to reach it; under the list the error must not say
// the name, and errors.Is still sees ErrNotReady. Planted failure: maskErr
// returns its error unchanged, and a load's ending reaches the screen holding
// a name the list refuses.
func TestALoadsEndingIsMaskedWhileAListIsHeld(t *testing.T) {
	t.Parallel()
	const plant = "alex"
	w := tableWorld(t)
	files := tableBook(plant + "/")
	files[plant+"/rulebook.json"] = strings.Replace(files[plant+"/rulebook.json"], `"contract":3`, `"contract":4`, 1)
	root := w.Seed("repo", files)
	w.SeedOutside("/work/scratch/names.txt", "# stand-in list\n\\b"+plant+"\\b\n")
	_, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), plant) {
		t.Fatalf("with no list the ending must say the planted path, or masking is not shown: %v", err)
	}
	_, err = coreapi.LoadBookNamed(t.Context(), w.Ports(), root, "/work/scratch/names.txt")
	if err == nil {
		t.Fatal("LoadBookNamed ended with no error")
	}
	if strings.Contains(err.Error(), plant) {
		t.Errorf("the load's ending says the name: %v", err)
	}
	if !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("err = %v; want ErrNotReady still seen through the mask", err)
	}
}

// TestTheWordsOfAFindingAreMaskedWhileAListIsHeld: a finding that is not the
// names check's, whose Msg or Fix quote a path that holds the stand-in. The run
// with no list shows it saying it, and the run under the list shows none.
// Planted failure: masked leaves the Msg and Fix of a finding that is not the
// names check's.
func TestTheWordsOfAFindingAreMaskedWhileAListIsHeld(t *testing.T) {
	t.Parallel()
	const plant = "alex"
	w, root := checkersTables(t, func(*model.Book) {}, map[string]string{
		"checkers.jsonl": declared(`{"name":"` + plant + `-plugin","tool":"lint-a","publisher":"team-a"}`),
		"book/checkers/" + plant + "-plugin/a.txt": "a case\n",
	})
	w.SeedOutside("/work/scratch/names.txt", "# stand-in list\n\\b"+plant+"\\b\n")
	open, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	var findingWords int
	for _, f := range open.Findings {
		if strings.Contains(f.Msg+f.Fix, plant) {
			findingWords++
		}
	}
	if findingWords == 0 {
		t.Fatalf("with no list, no finding says the name in Msg or Fix: masking is not shown")
	}
	r, err := coreapi.LoadBookNamed(t.Context(), w.Ports(), root, "/work/scratch/names.txt")
	if err != nil || r.NamesOff != "" {
		t.Fatalf("LoadBookNamed: %v, names off %q", err, r.NamesOff)
	}
	for _, f := range r.Findings {
		if f.Msg != format.NamesMsg && f.Msg != format.NamesPathMsg && f.Msg != format.NamesValueMsg && strings.Contains(f.Msg+f.Fix, plant) {
			t.Errorf("a finding's words say the name: %+v", f)
		}
	}
}
