package coreapi_test

import (
	"errors"
	"path"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const licenseText = "Licensed to everyone.\r\nNo newline at the end."

// writeInto writes one more file into the seeded rulebook.
func writeInto(t *testing.T, w *porttest.World, root model.Root, at, text string) {
	t.Helper()
	if err := w.Ports().Writer.Replace(root, at, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

// TestARulebooksLicenseGoesIntoTheRelease: a LICENSE at the rulebook's root
// is in the written release as it is, and counts in its fingerprint; without
// one the release holds the same files as before. Risk: a rulebook published
// without the terms it is offered under.
func TestARulebooksLicenseGoesIntoTheRelease(t *testing.T) {
	t.Parallel()
	bare, askBare := ownerWorld(t, "package wrap\n")
	without := plannedOf(t, bare, askBare)
	w, ask := ownerWorld(t, "package wrap\n")
	writeInto(t, w, ask.Root, "LICENSE", licenseText)
	with := plannedOf(t, w, ask)
	if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, with); err != nil {
		t.Fatalf("WriteRelease: %v", err)
	}
	if got, ok := w.File(releaseOut, path.Join(with.Version, "LICENSE")); !ok || got != licenseText {
		t.Errorf("the release's LICENSE is %q, written %v; want the rulebook's", got, ok)
	}
	if len(with.Files) != len(without.Files)+1 {
		t.Errorf("the release holds %d files with a LICENSE and %d without", len(with.Files), len(without.Files))
	}
	if with.Fingerprint == without.Fingerprint {
		t.Errorf("a LICENSE left the fingerprint %q", with.Fingerprint)
	}
	for _, f := range without.Files {
		if f.Path == "LICENSE" {
			t.Error("a rulebook with no LICENSE released one")
		}
	}
}

// TestALicenseThatIsNotAFileIsRefused: a link or a folder named LICENSE
// ends the plan with an error, so no release is made without it.
func TestALicenseThatIsNotAFileIsRefused(t *testing.T) {
	t.Parallel()
	t.Run("a link", func(t *testing.T) {
		t.Parallel()
		w, ask := ownerWorld(t, "package wrap\n")
		w.Link(ask.Root, "LICENSE", "../elsewhere")
		got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
		if !errors.Is(err, port.ErrOutside) {
			t.Errorf("PlanRelease = fingerprint %q, %v; want the link refused", got.Fingerprint, err)
		}
	})
	t.Run("a folder", func(t *testing.T) {
		t.Parallel()
		w, ask := ownerWorld(t, "package wrap\n")
		writeInto(t, w, ask.Root, "LICENSE/MIT.txt", licenseText)
		got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
		if err == nil {
			t.Errorf("PlanRelease = fingerprint %q and no error; want the folder refused", got.Fingerprint)
		}
	})
}
