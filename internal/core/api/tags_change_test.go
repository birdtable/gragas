package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAPartIsAddedToAProjectPinnedToARelease: where the parts change in a
// project of a release, the files the release places are part of the change,
// and the plan is made and applied, the pin keeping its other bytes.
// Planted failure: the placed files stop a change of a release that places
// none, or the change leaves the lock out of its scope.
func TestAPartIsAddedToAProjectPinnedToARelease(t *testing.T) {
	t.Parallel()
	w, root, ask, _ := pinnedProject(t, "1.1.0")
	w.SeedSchemas("v3/history.schema.json")
	p := w.Ports()
	before, err := w.Ports().Tree.ReadWithin(root, ".gragas/pin.json", 1<<20, port.SoleName)
	if err != nil {
		t.Fatal(err)
	}
	ch, ref, err := coreapi.TagsProject(t.Context(), p,
		model.ChangeAsk{Root: root, Command: "gragas tags add part:web", Applies: "gragas tags add part:web --apply", Who: "gragas tags add", Run: "0000000000000000", Engine: "1"},
		coreapi.PlacesAsk{Start: string(root), PinFile: ".gragas/pin.json", Project: ask, Tag: "part:web"})
	if err != nil || ref != nil {
		t.Fatalf("TagsProject: %v %v", ref, err)
	}
	seen, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("Preview: %s %v", seen.Word, seen.Cause)
	}
	if done := ch.Apply(t.Context(), seen.Plan.Digest); done.Word != model.Done {
		t.Fatalf("Apply: %s %v", done.Word, done.Cause)
	}
	after, err := w.Ports().Tree.ReadWithin(root, ".gragas/pin.json", 1<<20, port.SoleName)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(string(before), `"part:go"`, `"part:go","part:web"`, 1); string(after) != want {
		t.Errorf("the pin is %q, want %q", after, want)
	}
}
