package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAWaiveBelowTheRootIsTakenByTheNextCheck: what waive --path writes in a
// project below the repository's root, check reads as a path the project holds.
func TestAWaiveBelowTheRootIsTakenByTheNextCheck(t *testing.T) {
	t.Parallel()
	u, sum := parted(t)
	w := upWorld(t, u)
	fetchedInto(t, w, sum)
	held := map[string]string{".git": "gitdir: elsewhere\n", "svc/internal/legacy/a.go": "package a\n"}
	for _, p := range []string{pinFile, upLock} {
		data, _ := w.File(upRepo, p)
		held["svc/"+p] = data
	}
	w.Seed(upRepo, held)
	c, r, err := coreapi.Waive(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1"},
		coreapi.LedgerAsk{Start: upRepo + "/svc", PinFile: pinFile, Project: u.asked(w)},
		model.WaiveRule{Rule: "std.errors.2", Path: "internal/legacy", Reason: "Old code.", Owner: "team-a", Expiry: "2027-01-01"})
	if err != nil || r != nil {
		t.Fatalf("refused %v, err %v; want the change", r, err)
	}
	if out := c.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the waive ended %+v, want done", out)
	}
	a := asked()
	a.Releases = u.asked(w).Releases
	a.Files.Lock = upLock
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo+"/svc", pinFile, a)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.HasPrefix(f.Entity, "skip of ") }) {
		t.Errorf("check finds fault with the line waive wrote: %+v", got.Findings)
	}
}

// TestAWaiveOfAPathUnderALineWithNoEndWritesItsLine: a finding can name waive
// with any path, a file gone or a folder too, and a line with no until excuses
// none of them, so the dated line is written and what stands is left. The
// project has nothing to write. Risk: a finding that names a command that does
// nothing.
func TestAWaiveOfAPathUnderALineWithNoEndWritesItsLine(t *testing.T) {
	t.Parallel()
	const whole, atPin = `{"rule":"std.errors.2","reason":"r"}`, `{"rule":"std.errors.2","in":[".gragas/pin.json"],"reason":"r"}`
	for name, c := range map[string]struct {
		standing, path string
		written        bool
	}{
		"a file":                   {whole, ".gragas/pin.json", true},
		"a folder":                 {whole, ".gragas", true},
		"a file that is gone":      {whole, "gone/x.env", true},
		"a line of that same path": {atPin, ".gragas/pin.json", true},
		"the project":              {whole, ".", false},
	} {
		u, sum := parted(t)
		w := upWorld(t, u)
		fetchedInto(t, w, sum)
		pin, _ := w.File(upRepo, pinFile)
		lock, _ := w.File(upRepo, upLock)
		w.Seed(upRepo, map[string]string{".git": "gitdir: elsewhere\n", upLock: lock, pinFile: strings.Replace(pin, "{", `{"skip":[`+c.standing+`],`, 1)})
		ch, r, err := coreapi.Waive(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1"},
			coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)},
			model.WaiveRule{Rule: "std.errors.2", Path: c.path, Reason: "Old code.", Owner: "team-a", Expiry: "2027-01-01"})
		if err != nil || r != nil {
			t.Fatalf("%s: refused %v, err %v; want the change", name, r, err)
		}
		if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("%s: the waive ended %+v, want done", name, out)
		}
		now, _ := w.File(upRepo, pinFile)
		if got := strings.Contains(now, "2027-01-01"); got != c.written || !strings.Contains(now, c.standing) {
			t.Errorf("%s: a line written is %v, want %v, beside the standing one:\n%s", name, got, c.written, now)
		}
		if got := ch.Unchanged() == ""; got != c.written {
			t.Errorf("%s: what stands is said as %q", name, ch.Unchanged())
		}
	}
}
