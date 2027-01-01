package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	placedAt   = ".gragas/presets/standin/standin.conf"
	placedText = "the release's own lines\n"
	places     = `"delivery": "place", "extends": false, "place": ["standin.conf"], "setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}`
	extending  = `"delivery": "place", "extends": true, "place": ["other.conf"], "setting": {"file": "other.conf", "argv": ["--config", "{file}"]}`
)

// shipsPlugin adds the plugin of tool as a built release ships it: its
// manifest and its module at plugins/<tool>/1.0.0/. replace changes the
// manifest, each old text to the new one after it.
func shipsPlugin(t *testing.T, tree map[string]string, tool, wiring string, replace ...string) {
	t.Helper()
	mod := "\x00asm\x01\x00\x00\x00" + tool
	man := `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "1.0.0", "tool": "` + tool + `", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], ` + wiring + `, "warning": false, ` +
		`"programs": [{"id": "` + tool + `", "path": "bin/` + tool + `", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
	for i := 0; i+1 < len(replace); i += 2 {
		if !strings.Contains(man, replace[i]) {
			t.Fatalf("the plant %q is not in the manifest", replace[i])
		}
		man = strings.Replace(man, replace[i], replace[i+1], 1)
	}
	tree["plugins/"+tool+"/1.0.0/plugin.json"], tree["plugins/"+tool+"/1.0.0/plugin.wasm"] = man, mod
}

// placingRelease is a release with one tool that places a file and one that
// extends an installed build, each with its preset file.
func placingRelease(t *testing.T) map[string]string {
	t.Helper()
	return placingReleaseOf(t, followed(t))
}

// placingReleaseOf is placingRelease of the rulebook book.
func placingReleaseOf(t *testing.T, book string) map[string]string {
	t.Helper()
	tree, _ := parentRelease(book)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	shipsPlugin(t, tree, "other", extending)
	tree["presets/standin/standin.conf"], tree["presets/other/other.conf"] = placedText, "other lines\n"
	return tree
}

// placingWorld is projectInitWorldOf of a release whose plugins this machine
// has approved and opens: the one of standin builds the file it places.
func placingWorld(t *testing.T, tree map[string]string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	w, root, f := projectInitWorldOf(t, tree, "")
	approvesShipped(w, tree)
	hosted(w, root)
	return w, root, f
}

// hosted installs in root the two plugins placingRelease ships.
func hosted(w *porttest.World, root model.Root) {
	joins(w, root)
	servedBy(w, root, "other", "1.0.0", "other")
}

// lockTools is the tool files the project's lock holds, by path.
func lockTools(t *testing.T, w *porttest.World, root model.Root) map[string]string {
	t.Helper()
	text, _ := w.File(root, ".gragas/lock.json")
	lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(text))
	if err != nil {
		t.Fatalf("the lock written does not read: %v", err)
	}
	out := map[string]string{}
	for _, f := range lock.Tools {
		out[f.Path] = f.Digest
	}
	return out
}

// placedLines is what the plan says of the files the release places.
func placedLines(p model.Plan) string {
	for _, s := range p.Sections {
		if s.Title == "files the release places" {
			return strings.Join(s.Lines, "\n")
		}
	}
	return ""
}

// TestProjectInitPlacesTheFileOfAToolThatCannotExtend: of two tools of a
// release only the one whose config cannot extend an installed build gets a
// file, with the release's bytes, at its own path, and the lock holds its
// digest; the plan names it. Planted failure: a file for the tool that
// extends, other bytes, or a lock without the file.
func TestProjectInitPlacesTheFileOfAToolThatCannotExtend(t *testing.T) {
	t.Parallel()
	w, root, f := placingWorld(t, placingRelease(t))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("outcome = %+v", out)
	}
	if got, ok := w.File(root, placedAt); !ok || got != placedText {
		t.Errorf("%s holds %q, %v; want the release's bytes", placedAt, got, ok)
	}
	if _, ok := w.File(root, ".gragas/presets/other/other.conf"); ok {
		t.Error("a tool that extends an installed build got a file")
	}
	held := lockTools(t, w, root)
	if len(held) != 1 || held[placedAt] != digest.Prefixed([]byte(placedText)) {
		t.Errorf("the lock holds the tool files %v; want %s alone, at its digest", held, placedAt)
	}
	if text := placedLines(out.Plan); !strings.Contains(text, placedAt+": placed, for standin") {
		t.Errorf("the plan does not name the file placed:\n%s", text)
	}
}

// TestProjectInitRefusesWhatLiesWhereAFileIsPlaced: what someone wrote at a
// placed path, and anything there that is no plain file, is refused by name
// and nothing is written. The same bytes are taken over, and the plan says so.
// Planted failure: a person's file overwritten, a write through a link, or a
// half-made project.
func TestProjectInitRefusesWhatLiesWhereAFileIsPlaced(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		plant func(w *porttest.World) model.Root
		says  string
	}{
		"other bytes": {func(w *porttest.World) model.Root {
			return w.Seed("taken", map[string]string{placedAt: "mine\n"})
		}, `gragas did not place it, and what it holds that would go is "mine"`},
		"a login": {func(w *porttest.World) model.Root {
			return w.Seed("taken", map[string]string{placedAt: loginOverTheCut})
		}, "gragas did not place it, and what it holds that would go is " + loginSaid},
		"its lines and more": {func(w *porttest.World) model.Root {
			return w.Seed("taken", map[string]string{placedAt: placedText + strings.Repeat("mine\n", 12)})
		}, `would go is ` + strings.Repeat(`"mine", `, 9) + `"mine" and 2 more`},
		"its lines, twice ended": {func(w *porttest.World) model.Root {
			return w.Seed("taken", map[string]string{placedAt: strings.TrimSuffix(placedText, "\n")})
		}, "the release's file has all its lines"},
		"a link": {func(w *porttest.World) model.Root {
			root := w.Seed("taken", map[string]string{"mine.conf": "mine\n"})
			w.Link(root, placedAt, "../../../mine.conf")
			return root
		}, "is a link"},
		"a second name": {func(w *porttest.World) model.Root {
			root := w.Seed("taken", map[string]string{placedAt: placedText})
			w.Name(root, placedAt, "mine.conf")
			return root
		}, "has a second name"},
		"a folder": {func(w *porttest.World) model.Root {
			return w.Seed("taken", map[string]string{placedAt + "/mine": "mine\n"})
		}, "is a folder"},
		"a file larger than a release's": {func(w *porttest.World) model.Root {
			return w.Seed("taken", map[string]string{placedAt: strings.Repeat("x", release.MaxFile+1)})
		}, "is larger than any file of a release"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _, f := placingWorld(t, placingRelease(t))
			root := c.plant(w)
			hosted(w, root)
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Refused || out.Refusal == nil {
				t.Fatalf("outcome = %+v, want refused", out)
			}
			if says := out.Refusal.Observed(); !strings.Contains(says, placedAt) || !strings.Contains(says, c.says) {
				t.Errorf("the refusal says %q; want the path and %q", says, c.says)
			}
			if !strings.Contains(out.Refusal.Hint(), placedAt) {
				t.Errorf("the hint is %q; want it to name the file to move", out.Refusal.Hint())
			}
			if _, ok := w.File(root, ".gragas/pin.json"); ok {
				t.Error("a refused init wrote the pin")
			}
		})
	}
	t.Run("the same bytes", func(t *testing.T) {
		t.Parallel()
		w, _, f := placingWorld(t, placingRelease(t))
		root := w.Seed("taken", map[string]string{placedAt: placedText})
		hosted(w, root)
		out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		if out.Word != model.Done || !strings.Contains(placedLines(out.Plan), placedAt+": already there") {
			t.Fatalf("outcome = %+v, want done and the file taken over", out)
		}
		if held := lockTools(t, w, root); held[placedAt] != digest.Prefixed([]byte(placedText)) {
			t.Errorf("the lock holds %v, want the file taken over", held)
		}
	})
}

// TestProjectInitNamesEveryFileInTheWayAtOnce: of three files a release places,
// one path holds a person's file, one a link and one the release's own bytes.
// One refusal names the first two, each with its reason and in the hint, and
// not the third, and nothing is written. Risk: a person who runs init once for
// each file in the way.
func TestProjectInitNamesEveryFileInTheWayAtOnce(t *testing.T) {
	t.Parallel()
	const linked, same = ".gragas/presets/standin/linked.conf", ".gragas/presets/standin/same.conf"
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, append(mergesOwn(), `"place": ["standin.conf"]`, `"place": ["linked.conf", "same.conf", "standin.conf"]`,
		`"names": ["standin.conf"]`, `"names": ["linked.conf", "same.conf", "standin.conf"]`)...)
	tree["presets/standin/linked.conf"], tree["presets/standin/same.conf"] = placedText, placedText
	w, _, f := placingWorld(t, tree)
	root := w.Seed("taken", map[string]string{placedAt: "mine\n", same: placedText, "mine.conf": "mine\n"})
	hosted(w, root)
	p := joins(w, root)
	p.Facts.Build.Names = []string{"linked.conf", "same.conf", "standin.conf"}
	p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
		var out plugin.BuildResponse
		for _, at := range []string{"linked.conf", "same.conf", "standin.conf"} {
			out.Files = append(out.Files, plugin.BuiltFile{Path: at, Text: placedText, Role: plugin.RoleBuilt})
		}
		return out, nil
	}
	w.Link(root, linked, "../../../mine.conf")
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil {
		t.Fatalf("outcome = %+v, want refused", out)
	}
	says, hint := out.Refusal.Observed(), out.Refusal.Hint()
	for _, want := range []string{linked + " is a link", placedAt + " is there and gragas did not place it"} {
		if !strings.Contains(says, want) {
			t.Errorf("the refusal says %q; want %q in it", says, want)
		}
	}
	if !strings.Contains(hint, linked+" and "+placedAt) || strings.Contains(says+hint, same) {
		t.Errorf("the refusal says %q, with the hint %q; want the two files in the way and not %s", says, hint, same)
	}
	if _, ok := w.File(root, ".gragas/pin.json"); ok {
		t.Error("a refused init wrote the pin")
	}
}

// TestASecondProjectInitWritesAPlacedFileThatIsGone: over the project the first
// init made, a second one changes nothing; with the placed file gone it writes
// that file and its yes, and nothing else; with it changed it is refused by name. Planted
// failure: a gone file reported as nothing to do, or a changed one replaced.
func TestASecondProjectInitWritesAPlacedFileThatIsGone(t *testing.T) {
	t.Parallel()
	set := func(t *testing.T) (*porttest.World, model.Root, func() apply.Outcome) {
		t.Helper()
		w, root, f := placingWorld(t, placingRelease(t))
		if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the first init = %+v", out)
		}
		return w, root, func() apply.Outcome {
			f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
			c, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "c", Who: "w"}, "run-2", "e")
			if err != nil {
				t.Fatal(err)
			}
			return c.Apply(t.Context(), "")
		}
	}
	t.Run("as it was", func(t *testing.T) {
		t.Parallel()
		_, _, again := set(t)
		if out := again(); out.Word != model.Done || !out.Nothing {
			t.Errorf("a second init = %+v, want nothing to change", out)
		}
	})
	t.Run("gone", func(t *testing.T) {
		t.Parallel()
		w, root, again := set(t)
		if err := w.Ports().Writer.Remove(root, placedAt); err != nil {
			t.Fatal(err)
		}
		out := again()
		if out.Word != model.Done || out.Nothing || !slices.Equal(out.Changes, []string{placedAt, ".gragas/history.jsonl"}) || !strings.Contains(placedLines(out.Plan), "written again") {
			t.Fatalf("a second init = %+v, want the one file written again", out)
		}
		if got, _ := w.File(root, placedAt); got != placedText {
			t.Errorf("%s holds %q", placedAt, got)
		}
	})
	t.Run("changed", func(t *testing.T) {
		t.Parallel()
		w, root, again := set(t)
		if err := w.Ports().Writer.Replace(root, placedAt, []byte("mine\n")); err != nil {
			t.Fatal(err)
		}
		out := again()
		if out.Word != model.Refused || !strings.Contains(out.Refusal.Observed(), placedAt+" was changed after it was placed") {
			t.Fatalf("a second init = %+v, want the changed file refused by name", out)
		}
		if got, _ := w.File(root, placedAt); got != "mine\n" {
			t.Errorf("a refused init left %q", got)
		}
	})
}

// TestAFileThatMovedUnderAnInitsPlanRefusesTheYes: a yes to the plan shown is
// refused when a placed file's path was taken since. Planted failure: a plan
// whose inputs leave the placed paths out.
func TestAFileThatMovedUnderAnInitsPlanRefusesTheYes(t *testing.T) {
	t.Parallel()
	w, root, f := placingWorld(t, placingRelease(t))
	shown, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("preview = %+v", shown)
	}
	if !slices.ContainsFunc(shown.Plan.Inputs, func(in model.Input) bool { return in.Path == placedAt && in.Digest == "" }) {
		t.Errorf("the plan's inputs are %+v; want %s, absent", shown.Plan.Inputs, placedAt)
	}
	if err := w.Ports().Writer.Replace(root, placedAt, []byte(placedText)); err != nil {
		t.Fatal(err)
	}
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), shown.Plan.Digest)
	if out.Word != model.Refused {
		t.Fatalf("outcome = %+v, want the moved plan refused", out)
	}
	if _, ok := w.File(root, ".gragas/pin.json"); ok {
		t.Error("a moved plan wrote the pin")
	}
}

// TestProjectInitRefusesAReleaseWhosePluginIsNotItsOwn: what a release places
// is read from its plugin's manifest, and one that is not of the tool, the
// version and the module it lies with, that this engine does not take, or that
// names a file the release does not ship for an entry it holds, refuses the
// release and writes nothing: the run ends refused, and says who mends it.
// Planted failure: a file placed on the word of a manifest nobody judged, or a
// run ended failed.
func TestProjectInitRefusesAReleaseWhosePluginIsNotItsOwn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		replace []string
		says    string
	}{
		"another tool":            {[]string{`"tool": "standin"`, `"tool": "stand"`, `"id": "standin"`, `"id": "stand"`}, "its manifest is of"},
		"another version":         {[]string{`"version": "1.0.0"`, `"version": "1.0.1"`}, "its manifest is of"},
		"another module":          {[]string{digest.Prefixed([]byte("\x00asm\x01\x00\x00\x00standin")), digest.Prefixed([]byte("x"))}, "another module"},
		"no grant of its tool":    {[]string{`"id": "standin"`, `"id": "stand"`}, "no grant's id is"},
		"an older contract":       {[]string{`"contract": 4`, `"contract": 3`}, "contract"},
		"a name of two steps":     {[]string{`"place": ["standin.conf"]`, `"place": ["../standin.conf"]`}, "place"},
		"a file it does not ship": {[]string{`"place": ["standin.conf"]`, `"place": ["standin.conf", "more.conf"]`}, "presets/standin/more.conf"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := followedBook(t)
			book.Rules = slices.Clone(book.Rules)
			book.Rules[1].Bindings = []model.Binding{{Tool: "standin", Target: model.TargetSource, Key: "a", Value: true, Severity: model.SeverityError}}
			tree := placingReleaseOf(t, bookText(t, book))
			shipsPlugin(t, tree, "standin", places, append(mergesOwn(), c.replace...)...)
			w, root, f := placingWorld(t, tree)
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), c.says) {
				t.Fatalf("outcome = %+v, want it refused, saying %q", out, c.says)
			}
			if want := "ask the maintainer of fixture-parent to mend release 0.9.0, or name another one with --version"; out.Refusal.Hint() != want {
				t.Errorf("next = %q, want %q", out.Refusal.Hint(), want)
			}
			if got := filesOf(t, w, root); len(got) != 0 {
				t.Errorf("a refused release left %v", got)
			}
		})
	}
}
