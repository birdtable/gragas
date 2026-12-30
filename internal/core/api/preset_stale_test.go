package coreapi_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// preset --apply removes each file below presets/<tool>/ that gragas wrote and
// the book no longer makes, in a folder of the tool and in one of a tool nothing
// builds now, and no file of a person: one with no mark, one that quotes the
// mark below its first line, a marked input of the build, one of a hand-written tool and one of the presets
// folder itself. Risk: a release ships a rule file of a rule that is gone, or
// gragas deletes a person's file.
func TestPresetRemovesWhatItWroteAndNoLongerBuildsAndNoFileOfAPerson(t *testing.T) {
	t.Parallel()
	const marked = "// " + model.PresetMark + "\nold\n"
	gone := []string{"presets/gone/a.conf", "presets/lint-a/old.conf", "presets/lint-a/rules/r.yml"}
	kept := map[string]string{
		"presets/lint-a/mine.conf":  "# mine\n",
		"presets/lint-a/quote.conf": "# mine\n// " + model.PresetMark + "\n",
		"presets/hand/h.conf":       marked,
		"presets/top.conf":          marked,
		"presets/lint-a/in.conf":    marked,
	}
	tree := maps.Clone(kept)
	for _, at := range gone {
		tree[at] = marked
	}
	rules := presetRulesActive()
	rules[0].Bindings = append(rules[0].Bindings, model.Binding{Tool: "hand", Target: model.TargetConfig, Key: "entry", Value: "kept", Severity: model.SeverityWarning})
	w, root := presetBook(t, rules, tree, func(b *model.Book) {
		b.Identity.HandWrittenPresets = []string{"hand"}
	})
	serveWith(w, root, false, "in.conf")
	ctx := context.Background()
	ch, ref, err := coreapi.Preset(ctx, w.Ports(), changeAsk(root, "gragas preset"))
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	done := ch.Apply(ctx, "")
	want := append([]string{presetFile}, gone...)
	slices.Sort(want)
	got := slices.Sorted(slices.Values(done.Changes))
	if done.Word != model.Done || !slices.Equal(got, want) {
		t.Fatalf("apply ended %q, changes %q (%v), want %q", done.Word, got, done.Cause, want)
	}
	for _, at := range gone {
		if _, err := w.Ports().Tree.Read(root, at); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there (%v)", at, err)
		}
	}
	for at, text := range kept {
		if have := read(t, w, root, at); have != text {
			t.Errorf("%s holds %q, want %q", at, have, text)
		}
	}
}
