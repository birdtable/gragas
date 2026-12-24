package coreapi_test

import (
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestADeclaredVersionIsTheLastReleasesOrTheNextOnes: after release 1.3.0, a
// rulebook whose changes make 1.4.0 is released when it declares either of the
// two, and its bundle's identity is 1.4.0 both ways. One that declares any
// other version is refused by that version, with no folder. Risk: a version
// typed by hand is published, or written over unseen.
func TestADeclaredVersionIsTheLastReleasesOrTheNextOnes(t *testing.T) {
	t.Parallel()
	added := [2]string{"  - id: base.errors.2\n", "  - id: base.errors.3\n" +
		"    statement: Wrap an error once, where it crosses a boundary.\n" +
		"    strength: should\n    status: active\n    owner: alex\n    origin: authored\n" +
		"    sources:\n      - {ref: outage-note, says: The outage message named no cause., backs: rule}\n" +
		"  - id: base.errors.2\n"}
	for _, tc := range []struct {
		name, declared string
		refused        bool
	}{
		{"the last release's", "1.3.0", false},
		{"this release's", "1.4.0", false},
		{"one past this release's", "1.5.0", true},
		{"one before the last release's", "1.2.0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, ask := ownerWorld(t, "package wrap\n")
			w.Seed(string(ask.Root), chainBook(t, "1.3.0"))
			keptAsTables(t, w, ask.Root)
			if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, plannedOf(t, w, ask)); err != nil {
				t.Fatalf("WriteRelease of the first release: %v", err)
			}
			ask.Previous = path.Join(releaseOut, "1.3.0")
			w.Seed(string(ask.Root), chainBook(t, tc.declared, added))
			keptAsTables(t, w, ask.Root)
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			if got.Version != "1.4.0" {
				t.Fatalf("control: the changes make release %s; want 1.4.0", got.Version)
			}
			if !tc.refused {
				if len(got.Refused) != 0 || got.Fingerprint == "" || got.Bundle.Book.Identity.Version != "1.4.0" {
					t.Errorf("refused %v, fingerprint %q, identity %s; want a release to write whose identity is 1.4.0", got.Refused, got.Fingerprint, got.Bundle.Book.Identity.Version)
				}
				return
			}
			if len(got.Refused) != 1 || got.Refused[0].Subject != "rulebook.json" || got.Files != nil || got.Fingerprint != "" {
				t.Fatalf("refused %v, %d files, fingerprint %q; want rulebook.json alone refused and no folder", got.Refused, len(got.Files), got.Fingerprint)
			}
			for _, want := range []string{"version " + tc.declared, "1.3.0, the last release", "set it to 1.4.0"} {
				if !strings.Contains(got.Refused[0].Why, want) {
					t.Errorf("the refusal is %q; want it to say %q", got.Refused[0].Why, want)
				}
			}
		})
	}
}
