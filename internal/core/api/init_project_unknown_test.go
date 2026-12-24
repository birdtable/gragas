package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// withKinds is followed with the kinds go and library.
func withKinds(t *testing.T) string {
	t.Helper()
	book := followedBook(t)
	book.Structure.Kinds = []model.ProgramKind{{Slug: "go", Name: "Go"}, {Slug: "library", Name: "Library"}}
	return bookText(t, book)
}

// TestProjectInitEndsUsageOnANameTheReleaseDoesNotHave: a part or a kind the
// release does not have ends the plan and the yes on usage, each name in the one
// answer by the flag that gives it, with what the release has; nothing is
// written. Kinds are judged only where the release states some.
// Risk: a pin written with a part that check then is not ready on.
func TestProjectInitEndsUsageOnANameTheReleaseDoesNotHave(t *testing.T) {
	t.Parallel()
	const lacks = ", which release 0.9.0 of fixture-parent does not have; "
	for name, c := range map[string]struct {
		bundle       string
		parts, kinds []string
		says         string // "" for a project made
	}{
		"a part":                {followed(t), []string{"base", "core"}, nil, "--parts gives core" + lacks + "its parts are base, std"},
		"several parts":         {followed(t), []string{"core", "std", "web"}, nil, "--parts gives core, web" + lacks + "its parts are base, std"},
		"no part to follow":     {standIn(t), []string{"base"}, nil, "--parts gives base" + lacks + "it has no part"},
		"a kind":                {withKinds(t), []string{"base"}, []string{"go", "rust"}, "--kinds gives rust" + lacks + "its kinds are go, library"},
		"parts and kinds":       {withKinds(t), []string{"core"}, []string{"rust", "c"}, "--parts gives core" + lacks + "its parts are base, std; --kinds gives rust, c" + lacks + "its kinds are go, library"},
		"a part cut in a login": {followed(t), []string{"https://someone:made", "up", "too@host.example"}, nil, "--parts gives (not shown)" + lacks + "its parts are base, std"},
		"a kind cut in a login": {withKinds(t), []string{"base"}, []string{"someone:made", "up", "too@host.example"}, "--kinds gives (not shown)" + lacks + "its kinds are go, library"},
		"kinds it states":       {withKinds(t), []string{"base"}, []string{"library"}, ""},
		"a kind, none stated":   {followed(t), []string{"base"}, []string{"rust"}, ""},
		"every part it states":  {followed(t), []string{"std", "base"}, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := projectInitWorld(t, c.bundle)
			f.Parts, f.Kinds = c.parts, c.kinds
			plan, planned := newProjectInit(t, w, root, f, true).Preview(t.Context())
			if planned != (c.says == "") {
				t.Errorf("planned = %t: %+v", planned, plan.Refusal)
			}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if c.says == "" {
				if out.Word != model.Done {
					t.Errorf("ends %s: %+v", out.Word, out.Refusal)
				}
				return
			}
			if out.Word != model.Usage || out.Refusal == nil || out.Refusal.Observed() != c.says {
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
	_, builtSum := parentRelease(withKinds(t))
	for name, c := range map[string]struct {
		pin   string
		parts []string
		says  string
	}{
		"kept":                      {wrong(builtPin(builtSum)), []string{"gone", "std"}, ""},
		"replaced":                  {wrong(handPin(porttest.TreeSum(source))), []string{"gone"}, ""},
		"replaced, and a new wrong": {wrong(handPin(porttest.TreeSum(source))), []string{"gone", "core"}, "--parts gives core, which"},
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
				if out.Word != model.Usage || !strings.HasPrefix(out.Refusal.Observed(), c.says) || strings.Contains(out.Refusal.Observed(), "--kinds") {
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
	if said := got.UnknownKinds(f); out.Refusal == nil || said == "" || said != out.Refusal.Observed() {
		t.Errorf("the question says %q, and the plan %+v", said, out.Refusal)
	}
	f.Kinds = []string{"go"}
	if said := got.UnknownKinds(f); said != "" {
		t.Errorf("of a kind the release has the question says %q", said)
	}
}
