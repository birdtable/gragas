package root

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
)

const weakerOwn = ".gragas/presets/" + presetNamed + "/project.json"

// weakerInit is a run of init, not run yet, of a release that ships a plugin
// which finds line 1 of the project's own file weaker than a rule.
func weakerInit(t *testing.T, more ...string) *journalProcess {
	t.Helper()
	args := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base"}
	j, _ := releasedInit(t, presetShipped(), append(args, more...)...)
	j.sc.out.ShipsWeaker(string(j.root), presetShipped())
	return j
}

// weakerProject is a project after init, with a line of its own that is weaker.
func weakerProject(t *testing.T) *journalProcess {
	t.Helper()
	j := weakerInit(t, "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json"), weakerOwn: "a off\n"})
	return j
}

// weakerAnswer runs args and is the answer, decoded and as printed.
func weakerAnswer(t *testing.T, j *journalProcess, args ...string) (coreapi.Result, string) {
	t.Helper()
	var doc bytes.Buffer
	j.p.Args, j.p.Stdout = args, &doc
	if code := j.run(); code != exit.Declined {
		t.Fatalf("exit %d, want %d\n%s\n%s", code, exit.Declined, doc.String(), j.told())
	}
	var r coreapi.Result
	if err := json.Unmarshal(doc.Bytes(), &r); err != nil {
		t.Fatalf("%v in:\n%s", err, doc.String())
	}
	return r, doc.String()
}

// TestAPresetNobodyCanAnswerNamesAWeakerLine: with a file to write and a line
// of the project's own that is weaker than a rule, a run with nobody to ask
// names the line in the plan, on the screen and in --json, and ends declined
// with the files as they were. The document hides a listed name as the screen
// does, and has no weaker member where no line is weaker. Risk: the line is
// said only to who can answer. Planted: a document with no weaker lines.
func TestAPresetNobodyCanAnswerNamesAWeakerLine(t *testing.T) {
	t.Parallel()
	named := func(release string) []string {
		return []string{weakerOwn + ":1: " + presetNamed + ` a is "off" in your line, and release ` + release + ` asks "error"; take out line 1: "a off"`}
	}
	want := named("1.0.0")
	t.Run("screen", func(t *testing.T) {
		t.Parallel()
		j := weakerProject(t)
		placed := j.file(".gragas/presets/" + presetNamed + "/standin.conf")
		screens := len(j.sc.out.Shown)
		j.p.Args = []string{"preset"}
		code := j.run()
		var screen []string
		for _, s := range j.sc.out.Shown[screens:] {
			screen = append(screen, said(s))
		}
		if all := strings.Join(screen, "\n"); code != exit.Declined || !strings.Contains(all, "take out line 1") {
			t.Errorf("exit %d, want %d with the weaker line named:\n%s", code, exit.Declined, all)
		}
		if got := j.file(".gragas/presets/" + presetNamed + "/standin.conf"); got != placed {
			t.Errorf("the placed file holds %q, want %q", got, placed)
		}
	})
	t.Run("json", func(t *testing.T) {
		t.Parallel()
		r, doc := weakerAnswer(t, weakerProject(t), "preset", "--json")
		if !slices.Equal(r.Weaker, want) {
			t.Errorf("weaker is %q, want %q:\n%s", r.Weaker, want, doc)
		}
	})
	t.Run("json, a listed name", func(t *testing.T) {
		t.Parallel()
		j := weakerProject(t)
		j.sc.out.SeedOutside("/outside/names", presetNamed+"\n")
		j.p.Config.NamesFile = "/outside/names"
		r, doc := weakerAnswer(t, j, "preset", "--json")
		if hidden := []string{strings.ReplaceAll(want[0], presetNamed, "<name>")}; !slices.Equal(r.Weaker, hidden) {
			t.Errorf("weaker is %q, want %q:\n%s", r.Weaker, hidden, doc)
		}
	})
	t.Run("json, no weaker line", func(t *testing.T) {
		t.Parallel()
		j := weakerProject(t)
		kept := map[string]string{".git": "gitdir: x\n"}
		for _, at := range []string{pinPath, ".gragas/lock.json"} {
			kept[at] = j.file(at)
		}
		j.sc.out.Seed(".", maps.Clone(kept))
		if _, doc := weakerAnswer(t, j, "preset", "--json"); strings.Contains(doc, `"weaker"`) {
			t.Errorf("a run with no weaker line has the member:\n%s", doc)
		}
	})
	t.Run("init --json", func(t *testing.T) {
		t.Parallel()
		j := weakerInit(t)
		j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", weakerOwn: "a off\n"})
		r, doc := weakerAnswer(t, j, append(j.p.Args, "--json")...)
		if !slices.Equal(r.Weaker, want) {
			t.Errorf("weaker is %q, want %q:\n%s", r.Weaker, want, doc)
		}
	})
	t.Run("upgrade --json", func(t *testing.T) {
		t.Parallel()
		j := weakerProject(t)
		next := releaseFile(strings.NewReplacer(`"name": "fixture-parent"`, `"name": "demo"`, `"version": "0.9.0"`, `"version": "1.1.0"`).Replace(demoBundle(t)))
		tree := presetShipped()
		tree[rulebookFile] = next
		tree["presets/"+presetNamed+"/standin.conf"] = "other lines\n"
		j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", tree)
		r, doc := weakerAnswer(t, j, "upgrade", "--json")
		if !slices.Equal(r.Weaker, named("1.1.0")) {
			t.Errorf("weaker is %q, want %q:\n%s", r.Weaker, named("1.1.0"), doc)
		}
	})
}
