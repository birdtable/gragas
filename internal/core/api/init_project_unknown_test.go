package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// withKinds is followed with the kinds go and library.
func withKinds(t *testing.T) string {
	t.Helper()
	book := followedBook(t)
	book.Structure.Kinds = []model.ProgramKind{{Slug: "go", Name: "Go"}, {Slug: "library", Name: "Library"}}
	return bookText(t, book)
}

// TestProjectInitEndsUsageOnANameTheReleaseDoesNotHave: a tag the release does
// not declare ends the plan and the yes on usage, each in the one answer as tags
// add says it, with the nearest declared ones; nothing is written.
// Risk: a pin written with a part that check then is not ready on.
func TestProjectInitEndsUsageOnANameTheReleaseDoesNotHave(t *testing.T) {
	t.Parallel()
	const no = "the rulebook declares no tag "
	for name, c := range map[string]struct {
		bundle               string
		parts, kinds, others []string
		says                 []string // none for a project made
	}{
		"a part":                {followed(t), []string{"base", "core"}, nil, nil, []string{no + "part:core"}},
		"several parts":         {followed(t), []string{"core", "std", "web"}, nil, nil, []string{no + "part:core", no + "part:web"}},
		"a kind":                {withKinds(t), []string{"base"}, []string{"go", "rust"}, nil, []string{no + "kind:rust"}},
		"a tag of no dimension": {followed(t), []string{"base"}, nil, []string{"std"}, []string{no + "std; nearest: part:std"}},
		"a part cut in a login": {followed(t), []string{"https://someone:made", "up", "too@host.example"}, nil, nil, []string{no + "(not shown)"}},
		"kinds it states":       {withKinds(t), []string{"base"}, []string{"library"}, nil, nil},
		"a kind, none stated":   {followed(t), []string{"base"}, []string{"rust"}, nil, []string{no + "kind:rust"}},
		"every part it states":  {followed(t), []string{"std", "base"}, nil, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := projectInitWorld(t, c.bundle)
			f.Parts, f.Kinds, f.Others = c.parts, c.kinds, c.others
			plan, planned := newProjectInit(t, w, root, f, true).Preview(t.Context())
			if planned != (c.says == nil) {
				t.Errorf("planned = %t: %+v", planned, plan.Refusal)
			}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if c.says == nil {
				if out.Word != model.Done {
					t.Errorf("ends %s: %+v", out.Word, out.Refusal)
				}
				return
			}
			if out.Word != model.Usage || out.Refusal == nil || slices.ContainsFunc(c.says, func(w string) bool { return !strings.Contains(out.Refusal.Observed(), w) }) {
				t.Errorf("ends %s with %+v, want usage, saying\n%s", out.Word, out.Refusal, c.says)
			}
			if held := heldFiles(t, w, root); len(held) != 0 {
				t.Errorf("the project now holds %v", held)
			}
		})
	}
}

// TestProjectInitJudgesNoNameAPinHolds: a part or a kind the release does not
// have, held by a pin init keeps or replaces, ends no plan, as check says what is
// wrong with it; one a flag gives over the pin that goes ends usage alone.
// Risk: a project that cannot get its lock back for a name in its pin.
func TestProjectInitJudgesNoNameAPinHolds(t *testing.T) {
	t.Parallel()
	source := sourceTree()
	wrong := func(pin string) string {
		return strings.NewReplacer("part:base", "part:gone", "kind:library", "kind:rust").Replace(pin)
	}
	for name, c := range map[string]struct {
		pin   string
		parts []string
		says  string
	}{
		"kept":                      {wrong(builtPin()), []string{"gone", "std"}, ""},
		"replaced":                  {wrong(handPin()), []string{"gone"}, ""},
		"replaced, and a new wrong": {wrong(handPin()), []string{"gone", "core"}, "the rulebook declares no tag part:core"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _, f := projectInitWorld(t, withKinds(t))
			w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", source)
			files := map[string]string{".gragas/pin.json": c.pin}
			root := w.Seed("proj", files)
			f.Parts, f.Kinds = c.parts, []string{"rust"}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if c.says != "" {
				if out.Word != model.Usage || !strings.HasPrefix(out.Refusal.Observed(), c.says) || strings.Contains(out.Refusal.Observed(), "kind:rust") {
					t.Errorf("ends %s with %+v, want usage for core alone", out.Word, out.Refusal)
				}
				if held := heldFiles(t, w, root); !maps.Equal(held, files) {
					t.Errorf("the project now holds %v", held)
				}
				return
			}
			if pin, _ := w.File(root, ".gragas/pin.json"); out.Word != model.Done || !strings.Contains(pin, "part:gone") {
				t.Errorf("ends %s with %+v, %v, and the pin\n%s", out.Word, out.Refusal, out.Cause, pin)
			}
		})
	}
}

// TestTheChoicesSayWhichKindsAreUnknown: what a question says of a kind the
// release does not have is what the plan says of it.
func TestTheChoicesSayWhichKindsAreUnknown(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, withKinds(t))
	f.Kinds = []string{"go", "rust"}
	asked := f
	asked.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	got, err := coreapi.ReadProjectChoices(t.Context(), w.Ports(), asked, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if said := got.UnknownTags([]string{"kind:go", "kind:rust"}); out.Refusal == nil || said == "" || said != out.Refusal.Observed() {
		t.Errorf("the question says %q, and the plan %+v", said, out.Refusal)
	}
	f.Kinds = []string{"go"}
	if said := got.UnknownTags([]string{"kind:go"}); said != "" {
		t.Errorf("of a kind the release has the question says %q", said)
	}
}
