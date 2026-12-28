package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// mineLines is a placed file of n lines a person wrote.
func mineLines(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "mine-%d\n", i+1)
	}
	return b.String()
}

// TestAFreshCopyReplacesAChangedPlacedFileAndNamesEveryLineThatGoes: without
// --fresh the changed file is refused and the refusal names the option; with it
// the plan names every line that goes and applying writes the release's file,
// while the project's own file stays byte for byte. A file gragas did not place
// is refused still. Risk: a person's lines lost unseen, or a file of theirs
// written over.
func TestAFreshCopyReplacesAChangedPlacedFileAndNamesEveryLineThatGoes(t *testing.T) {
	t.Parallel()
	const own = "my own linter file\n"
	mine := mineLines(mostShown + 2)
	for name, c := range map[string]struct {
		fresh, held bool
		refused     string
	}{
		"without the option it is refused and the option is named": {held: true, refused: "was changed after it was placed"},
		"with the option it is replaced":                           {fresh: true, held: true},
		"a file gragas did not place is refused with it too":       {fresh: true, refused: "is there and gragas did not place it"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
			held := ""
			if c.held {
				held = placedText
			}
			u.files = map[string]string{upLock: presetHolds(t, u, held), placedAt: mine, "mine.conf": own}
			u.ask = func(a *coreapi.ProjectAsk) { a.Fresh = c.fresh }
			w, root, _, change := presetIn(t, u)
			ch, err := change()
			if err != nil {
				t.Fatal(err)
			}
			out, ok := ch.Preview(t.Context())
			if c.refused != "" {
				if ok || out.Word != model.Refused || !strings.Contains(out.Refusal.Observed(), placedAt+" "+c.refused) {
					t.Fatalf("preview = %+v, want %s refused as %q", out, placedAt, c.refused)
				}
				if named := strings.Contains(out.Refusal.Hint(), "--fresh"); named != c.held && !c.fresh {
					t.Errorf("the hint names --fresh: %t: %s", named, out.Refusal.Hint())
				}
				if got, _ := w.File(root, placedAt); got != mine {
					t.Errorf("the file was written: %q", got)
				}
				return
			}
			if !ok {
				t.Fatalf("preview refused: %s", out.Refusal.Observed())
			}
			var lines []string
			for _, s := range out.Plan.Sections {
				lines = append(lines, s.Lines...)
			}
			all := strings.Join(lines, "\n")
			if !strings.Contains(all, placedAt+" is replaced by the release's") || !strings.Contains(all, fmt.Sprintf("%q", fmt.Sprintf("mine-%d", mostShown+2))) {
				t.Errorf("the plan does not name every line that goes:\n%s", all)
			}
			if done := ch.Apply(t.Context(), out.Plan.Digest); done.Word != model.Done {
				t.Fatalf("apply = %+v", done)
			}
			if got, _ := w.File(root, placedAt); got != placedText {
				t.Errorf("the file holds %q, want the release's", got)
			}
			if got, _ := w.File(root, "mine.conf"); got != own {
				t.Errorf("the project's own file holds %q", got)
			}
		})
	}
}

// mostShown is as many lines as a refusal shows before it counts the rest.
const mostShown = 10

// TestAnUpgradeWithAFreshCopyNamesTheFileItReplaces: upgrade takes the same
// option. Risk: upgrade refusing for ever what preset replaces.
func TestAnUpgradeWithAFreshCopyNamesTheFileItReplaces(t *testing.T) {
	t.Parallel()
	const before, after = "the lines of 1.0.0\n", "the lines of 1.1.0\n"
	u := builtFor(upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.0.0": before, "1.1.0": after}, files: map[string]string{placedAt: "mine\n"}}, "1.1.0")
	r := u.release(t, "1.0.0")
	u.files[upLock] = holding(upLockOf("1.0.0", porttest.TreeSum(r), r), before)
	u.ask = func(a *coreapi.ProjectAsk) { a.Fresh = true }
	_, plan, refused, err := upgraded(t, u)
	if err != nil || refused != nil {
		t.Fatalf("upgrade = %+v, %v", refused, err)
	}
	var lines []string
	for _, s := range plan.Sections {
		if s.Title == project.UpgradePlaced {
			lines = s.Lines
		}
	}
	want := placedAt + ` is replaced by the release's, and what it holds that would go is "mine"`
	if !slices.Contains(lines, want) {
		t.Errorf("the plan says %q, want %q among them", lines, want)
	}
}

// TestAProjectInitWithAFreshCopyWritesOverAChangedPlacedFile: init takes the
// same option. Risk: a second init refusing for ever what preset replaces.
func TestAProjectInitWithAFreshCopyWritesOverAChangedPlacedFile(t *testing.T) {
	t.Parallel()
	w, root, f := placingWorld(t, placingRelease(t))
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the first init = %+v", out)
	}
	writeInto(t, w, root, placedAt, "mine\n")
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Refused {
		t.Fatalf("a second init = %+v, want the changed file refused", out)
	}
	f.Fresh = true
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("a second init with a fresh copy = %+v, %+v", out, out.Refusal)
	}
	if got, _ := w.File(root, placedAt); got != placedText {
		t.Errorf("the file holds %q, want the release's", got)
	}
}

// TestAFreshCopysPlanIsOneUnderEveryNamesList: the plan's own line holds the
// true words, its shown form hides the listed one, and the digest is the same
// with the list and without. Risk: a plan that moves with a person's list, or
// one masked in its own lines and so asked about.
func TestAFreshCopysPlanIsOneUnderEveryNamesList(t *testing.T) {
	t.Parallel()
	var digests []model.Digest
	for _, names := range []string{"", "/names"} {
		u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
		u.files = map[string]string{upLock: presetHolds(t, u, placedText), placedAt: "keep zorbquux\n"}
		u.ask = func(a *coreapi.ProjectAsk) { a.Fresh, a.NamesFile = true, names }
		w, _, _, change := presetIn(t, u)
		if names != "" {
			w.SeedOutside(names, "zorbquux\n")
		}
		ch, err := change()
		if err != nil {
			t.Fatal(err)
		}
		out, ok := ch.Preview(t.Context())
		if !ok || len(out.Plan.Sections) == 0 || out.Plan.Sections[0].Shown == nil {
			t.Fatalf("preview = %+v", out)
		}
		digests = append(digests, out.Plan.Digest)
		lines, shown := strings.Join(out.Plan.Sections[0].Lines, "\n"), strings.Join(out.Plan.Sections[0].Shown.Lines, "\n")
		if !strings.Contains(lines, "keep zorbquux") || (names != "") == strings.Contains(shown, "zorbquux") {
			t.Errorf("list %q: the plan holds %q and shows %q", names, lines, shown)
		}
	}
	if digests[0] != digests[1] {
		t.Errorf("the digest moves with the list: %s and %s", digests[0], digests[1])
	}
}

// TestAListedNameAcrossTheCutIsNotDrawnInPartByInit: a listed name that
// crosses byte 60 of a replaced line is masked before the line is cut, so no
// part of it is shown. Risk: the head of a private name on the screen, with the
// plan asked about. Planted: init's section with no shown form.
func TestAListedNameAcrossTheCutIsNotDrawnInPartByInit(t *testing.T) {
	t.Parallel()
	w, root, f := placingWorld(t, placingRelease(t))
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the first init = %+v", out)
	}
	writeInto(t, w, root, placedAt, strings.Repeat("a", 55)+" zorbquux\n")
	w.SeedOutside("/names", "zorbquux\n")
	f.Fresh, f.NamesFile = true, "/names"
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("preview = %+v, %+v", out, out.Refusal)
	}
	for _, s := range out.Plan.Sections {
		if !strings.Contains(strings.Join(s.Lines, "\n"), "is replaced by the release's") {
			continue
		}
		if s.Shown == nil || strings.Contains(strings.Join(s.Shown.Lines, "\n"), "zorb") || !strings.Contains(strings.Join(s.Lines, "\n"), "zorb") {
			t.Errorf("the plan holds %q and shows %+v", s.Lines, s.Shown)
		}
		return
	}
	t.Fatalf("no section names the replaced file: %+v", out.Plan.Sections)
}
