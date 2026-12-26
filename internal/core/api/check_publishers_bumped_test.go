package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestABumpedReleaseOnlyAddsFindings: where the pin names a release past its
// lock's, the finding on a check of the lock's release stays, whatever the
// pin's release holds, and the pin's own checks add to it.
//
// Risk: moving the pin by hand to a release with fewer checks or named
// publishers takes a finding away.
func TestABumpedReleaseOnlyAddsFindings(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		next []bookCheck
		want []string
	}{
		"the pin's release has no check":            {next: []bookCheck{}, want: []string{"release 0.9.0 of fixture-parent has the check no-loops"}},
		"the pin's release has another publisher's": {next: []bookCheck{{name: "no-dots", publisher: "birch", text: "b"}}, want: []string{"release 0.9.0 of fixture-parent has the check no-loops", "release 1.0.0 of fixture-parent has the check no-dots"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, ask := heldTo{next: c.next}.project(t, "@oak")
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			var found []string
			for _, f := range ofKind(got, model.GateCheckPublisher) {
				found = append(found, f.Msg[:strings.Index(f.Msg, " by ")])
			}
			slices.Sort(found)
			if !slices.Equal(found, c.want) {
				t.Errorf("findings on %v, want %v", found, c.want)
			}
		})
	}
}
