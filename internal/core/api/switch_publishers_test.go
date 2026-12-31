package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestASwitchAsksForThePublishersOfTheTargetsChecks: a switch to another
// rulebook asks for the publisher of each of the target's checks, whatever the
// pin names for the rulebook it leaves, and takes a yes only to a name one of
// them bears. Risk: a yes given to a publisher under one rulebook carries over
// to what another rulebook ships under the same name.
func TestASwitchAsksForThePublishersOfTheTargetsChecks(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		given             []string
		open, taken, next string
		says              string // what a refusal says, "" for a plan
	}{
		"none given":            {open: "no-dots by birch, ", next: "gragas switch --apply --publisher birch"},
		"the publisher given":   {given: []string{"birch"}, taken: "no-dots by birch, "},
		"a name no check bears": {given: []string{"maple"}, says: "no check of release 0.9.0 of globex is by maple"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _, _ := switchWorld(t, "fixture-parent", "", false)
			target, _ := parentRelease(strings.Replace(withThePart(t, standIn(t)), `"name": "fixture-parent"`, `"name": "globex"`, 1))
			withChecks(t, target, bookCheck{name: "no-dots", publisher: "birch", text: "b"})
			hash := sumOf(t, switchTarget, target)
			w.SeedRelease(switchTarget, "v0.9.0", target)
			want := release.Want{Source: switchTarget, Version: "0.9.0", ContentHash: hash}
			if _, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache, want, nil); err != nil {
				t.Fatal(err)
			}
			pin, _ := w.File(switchRepo, pinFile)
			lock, _ := w.File(switchRepo, lockPath)
			w.Seed(switchRepo, map[string]string{".git": "gitdir: elsewhere\n", pinFile: pinTaking(pin, "birch"), lockPath: lock})
			ch, r, err := coreapi.Switch(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas switch", Applies: "gragas switch --apply", Who: testWho, Run: "run-1"},
				coreapi.SwitchAsk{Start: switchRepo, PinFile: pinFile, Rulebook: "globex", Source: switchTarget, Version: "0.9.0", ContentHash: hash, Publishers: c.given,
					Project: coreapi.ProjectAsk{Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}}})
			if err != nil {
				t.Fatal(err)
			}
			if c.says != "" {
				if r == nil || r.Word() != model.Refused || !strings.Contains(said(r), c.says) {
					t.Errorf("got %s, want refused saying %q", said(r), c.says)
				}
				return
			}
			if r != nil {
				t.Fatalf("got refused: %s", said(r))
			}
			shown, ok := ch.Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", shown)
			}
			for title, want := range map[string]string{openTitle: c.open, takenTitle: c.taken} {
				if got := sectionOf(shown.Plan, title); (got == "") != (want == "") || !strings.HasPrefix(got, want) {
					t.Errorf("under %q the plan says %q, want %q", title, got, want)
				}
			}
			if _, next, words := ch.Unanswered(); next != c.next || words {
				t.Errorf("the way on is %q (words: %v), want %q", next, words, c.next)
			}
		})
	}
}
