package coreapi_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// heldList is a list of lint-a read at 1.0.0 that holds observed.
func heldList(observed ...string) string {
	return `{"version":2,"tool":"lint-a","tool_version":"1.0.0","sets":[{"preset":"base","entries":["dropped"]}],"observed":["` +
		strings.Join(observed, `","`) + `"]}`
}

// entriesOff is each key as an entry that is off.
func entriesOff(keys ...string) []plugin.Entry {
	var out []plugin.Entry
	for _, k := range keys {
		out = append(out, plugin.Entry{Key: k})
	}
	return out
}

// movedRun reads the list have against a tool that answers entries, and applies.
// It answers what preset says of the lists, the state of each file, and the list
// after the yes.
func movedRun(t *testing.T, have string, entries ...plugin.Entry) (notes []string, rep coreapi.PresetReport, after string) {
	t.Helper()
	// go.errors.1 adopts the set "base" of the held list too
	rules := presetRulesActive()
	adopted := rules[0].Bindings[0]
	adopted.Tool, adopted.Target, adopted.Key, adopted.Rung = "lint-a", model.TargetSource, "base", 0
	rules[0].Bindings = append(rules[0].Bindings, adopted)
	files := presetBookFiles(rules)
	files[listFile] = have
	w, root, reads := upstreamWorld(t, files, entries...)
	ctx := context.Background()
	if err := coreapi.ReadUpstreamLists(ctx, w.Ports(), root, reads, "", &rep); err != nil {
		t.Fatal(err)
	}
	c, ref, err := coreapi.PresetWithLists(ctx, w.Ports(), changeAsk(root, "gragas preset"), rep)
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(ctx, ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	return rep.Notes, rep, read(t, w, root, listFile)
}

// TestPresetSaysWhatCameAndWentOfAList: a list that moves is said with both tool
// versions, what was added and what is gone, and how many entries no rule
// covers before and after. An entry gone that only an adopted set lists holds
// nothing up.
// Risk: "differs" alone, so nobody sees what the new version brought.
func TestPresetSaysWhatCameAndWentOfAList(t *testing.T) {
	t.Parallel()
	notes, _, after := movedRun(t, heldList("dropped", "wrap-errors"), entriesOff("zeta", "wrap-errors", "alpha")...)
	want := "book/upstream/lint-a.flat.json: read from lint-a 1.0.0, now 1.4.0; 2 entries added: alpha, zeta; 1 entry gone: dropped; no rule covers 0 before and 2 after"
	if !slices.Equal(notes, []string{want}) {
		t.Errorf("notes %q\nwant %q", notes, want)
	}
	if !strings.Contains(after, `"zeta"`) || !strings.Contains(after, `"tool_version": "1.4.0"`) {
		t.Errorf("the list was not written:\n%s", after)
	}
}

// TestPresetKeepsAListWhoseGoneEntryARuleIsBoundTo: an entry that is gone and
// bound is named with its rule, and that list stays as it is.
// Risk: the old list written over, so no later run can say what went.
func TestPresetKeepsAListWhoseGoneEntryARuleIsBoundTo(t *testing.T) {
	t.Parallel()
	have := heldList("wrap-errors")
	notes, rep, after := movedRun(t, have, entriesOff("alpha")...)
	want := "book/upstream/lint-a.flat.json: kept as it is: wrap-errors is gone and bound by go.errors.1; change the binding, then run gragas preset --apply"
	if !slices.Contains(notes, want) {
		t.Errorf("notes %q\nwant %q", notes, want)
	}
	if after != have {
		t.Errorf("the list was written:\n%s", after)
	}
	if len(rep.Files) != 1 || rep.Files[0].State != coreapi.PresetDiffers || !rep.Files[0].Kept() {
		t.Errorf("files %+v, want the list differing and kept", rep.Files)
	}
}

// TestAListWhoseVersionAloneMovesOwesNoHistoryLine: the same entries at a newer
// version are written and said, and no line is added to the history.
// Risk: a line at each release of a tool that says nothing changed.
func TestAListWhoseVersionAloneMovesOwesNoHistoryLine(t *testing.T) {
	t.Parallel()
	w, root, reads := upstreamWorld(t, map[string]string{listFile: heldList("alpha")}, entriesOff("alpha")...)
	var rep coreapi.PresetReport
	if err := coreapi.ReadUpstreamLists(t.Context(), w.Ports(), root, reads, "", &rep); err != nil {
		t.Fatal(err)
	}
	history := read(t, w, root, "book/history.jsonl")
	c, ref, err := coreapi.PresetWithLists(t.Context(), w.Ports(), changeAsk(root, "gragas preset"), rep)
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	if got := read(t, w, root, "book/history.jsonl"); got != history {
		t.Errorf("the history is %q, was %q", got, history)
	}
	if after := read(t, w, root, listFile); !strings.Contains(after, `"tool_version": "1.4.0"`) || len(rep.Notes) != 1 || !strings.Contains(rep.Notes[0], "0 entries added; 0 entries gone;") {
		t.Errorf("notes %q, list:\n%s", rep.Notes, after)
	}
}

// TestALongListOfMovedEntriesIsCutWithItsCount: a line holds the first 20
// names and counts the rest, each name a plugin's and escaped.
// Risk: a line of thousands of names, or a plugin's bytes on the screen.
func TestALongListOfMovedEntriesIsCutWithItsCount(t *testing.T) {
	t.Parallel()
	keys := []string{"a\u202e"}
	for i := range 24 {
		keys = append(keys, fmt.Sprintf("n%02d", i))
	}
	notes, _, _ := movedRun(t, heldList("alpha"), entriesOff(append(keys, "alpha")...)...)
	if len(notes) != 1 || !strings.Contains(notes[0], `25 entries added: a\u202e, n00, `) || !strings.Contains(notes[0], "n18 and 5 more; 0 entries gone;") {
		t.Errorf("notes %q", notes)
	}
}
