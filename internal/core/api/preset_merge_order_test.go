package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// mergedBindings is go.errors.1 of presetRulesActive bound by lint-a at the
// keys given, in that order, one binding to a key.
func mergedBindings(keys ...string) string {
	var b strings.Builder
	for _, k := range keys {
		b.WriteString("      - tool: lint-a\n        target: source\n        key: " + k + "\n        value: true\n        severity: error\n")
	}
	one := "      - tool: lint-a\n        target: source\n        key: wrap-errors\n        value: true\n        severity: error\n"
	return strings.Replace(presetRulesActive(), one, b.String(), 1)
}

// TestAMergedBindingsListInAnotherOrderPassesThePresetCheck: a merge of two
// sides that bind one rule holds the union in the order git interleaves the
// two lists. The preset the one order writes is the preset of the other, so
// preset --check passes on the merge with no rewrite. The plugin here writes
// the entries in the order it is given them (serveWith), so an engine that
// hands them over in the file's order fails here.
// Risk: a merge the guard lets through that the next preset --check reads as
// a stale preset, though no binding changed.
func TestAMergedBindingsListInAnotherOrderPassesThePresetCheck(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := presetBook(t, mergedBindings("wrap-errors", "no-nil", "log-once"), nil)
	serveWith(w, root, true)
	c, ref, err := coreapi.Preset(ctx, w.Ports(), changeAsk(root, "gragas preset"))
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(ctx, ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	made := read(t, w, root, presetFile)
	for _, k := range []string{"no-nil", "log-once", "wrap-errors"} {
		if !strings.Contains(made, k) {
			t.Fatalf("the preset does not hold %s:\n%s", k, made)
		}
	}
	merged, root2 := presetBook(t, mergedBindings("log-once", "wrap-errors", "no-nil"), map[string]string{presetFile: made})
	serveWith(merged, root2, true)
	rep, err := coreapi.PresetCheck(ctx, merged.Ports(), root2)
	if err != nil || rep.Compared == 0 {
		t.Fatalf("check: %+v, %v", rep, err)
	}
	for _, f := range rep.Files {
		if f.State != coreapi.PresetSame {
			t.Errorf("%s is %s on the merge's order", f.Path, f.State)
		}
	}
}
