package coreapi_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const recorded = "testdata/recordings/1.4.2/"

// earlier are the files an earlier call of case 7 left, a later round's and a
// read's among them, that the next call does not write.
func earlier() []string {
	return []string{"7-entries-0-0.stderr", "7-entries-1-0.stdout", "7-entries-1-0.exit", "7-entries-0-1.files/a/b.json"}
}

// kept are files of other cases, of the names before a file carried its case,
// and of no name the recorder gives.
func kept() []string {
	return []string{"8-findings-0-0.stderr", "17-entries-0-0.stderr", "0-0.stderr", "notes.txt", "7-entries-1-0.log"}
}

// staleWorld holds earlier and kept in the version folder, and a plugin whose
// call runs one step; stderr is what that step prints there.
func staleWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "t", Argv: []string{"--version"}}}}}, nil
	})
	prints(w, "")
	files := map[string]string{"plugin.wasm": "MODULE"}
	for _, name := range append(earlier(), kept()...) {
		files[recorded+name] = "before\n"
	}
	w.Seed("/repo/author/p/1.0.0", files)
	return w, root
}

func prints(w *porttest.World, stderr string) {
	exit, out, cut := 0, "clean\n", false
	w.SeedStep("t", plugin.Result{Exit: &exit, Stdout: &plugin.Bytes{Text: &out}, Stderr: &plugin.Bytes{Text: &stderr}, Cut: &cut})
}

func staleAsk(root model.Root, number, run string, apply bool) coreapi.PluginRecordAsk {
	ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0", Op: "entries", Case: number, Apply: apply}
	ask.Ask.Run = run
	return ask
}

// record makes the call ask says and answers what its plan shows; with
// ask.Apply it writes.
func record(t *testing.T, w *porttest.World, ask coreapi.PluginRecordAsk) string {
	t.Helper()
	ch, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), ask)
	if err != nil || ref != nil {
		t.Fatalf("PluginRecord: %v, %+v", err, ref)
	}
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	if ask.Apply {
		ch.Apply(t.Context(), "")
	}
	return planText(out.Plan)
}

func there(t *testing.T, w *porttest.World, name string) bool {
	t.Helper()
	_, err := w.Ports().Tree.Read("/repo/author/p/1.0.0", recorded+name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s: %v", name, err)
	}
	return err == nil
}

// Planted failure: a recording leaves an earlier call's files of its case
// beside its own, so the folder shows a run that never happened; or removes a
// file of another case or of no name it gives, or one its plan did not show.
func TestARecordingRemovesWhatItsCaseNoLongerWrites(t *testing.T) {
	t.Parallel()
	w, root := staleWorld(t)
	for _, apply := range []bool{false, true} {
		shown := record(t, w, staleAsk(root, "7", "run-"+map[bool]string{false: "1", true: "2"}[apply], apply))
		for _, name := range earlier() {
			if !strings.Contains(shown, "file:"+recorded+name+"\n") {
				t.Errorf("apply %v: the plan does not name %s:\n%s", apply, name, shown)
			}
			if there(t, w, name) == apply {
				t.Errorf("apply %v: %s is there: %v", apply, name, !apply)
			}
		}
		for _, name := range kept() {
			if strings.Contains(shown, "file:"+recorded+name+"\n") || !there(t, w, name) {
				t.Errorf("apply %v: %s is named or gone:\n%s", apply, name, shown)
			}
		}
	}
	for _, name := range []string{"7-entries-0-0.stdout", "7-entries-0-0.exit"} {
		if !there(t, w, name) {
			t.Errorf("%s is not written", name)
		}
	}
}

// Planted failure: two cases recorded at one round and step overwrite each
// other, or a case recorded again keeps the stderr it no longer prints.
func TestARecordingNamesItsFilesByItsCase(t *testing.T) {
	t.Parallel()
	w, root := staleWorld(t)
	prints(w, "found\n")
	record(t, w, staleAsk(root, "1", "run-1", true))
	record(t, w, staleAsk(root, "2", "run-2", true))
	for _, name := range []string{"1-entries-0-0.stdout", "1-entries-0-0.stderr", "2-entries-0-0.stdout", "2-entries-0-0.stderr"} {
		if !there(t, w, name) {
			t.Errorf("%s is not there", name)
		}
	}
	prints(w, "")
	record(t, w, staleAsk(root, "1", "run-3", true))
	if there(t, w, "1-entries-0-0.stderr") || !there(t, w, "2-entries-0-0.stderr") {
		t.Error("want case 1's stderr gone and case 2's kept")
	}
}

// Planted failure: a call whose read does not finish removes the files of the
// call before it.
func TestARecordingThatFailsRemovesNothing(t *testing.T) {
	t.Parallel()
	w, root := staleWorld(t)
	w.SeedTool("t", model.Found{Path: "/tools/t", Version: "9.0.0"})
	ch, _, err := coreapi.PluginRecord(t.Context(), w.Ports(), staleAsk(root, "7", "run-1", true))
	if err == nil && ch != nil {
		t.Fatal("the read finished; the test plants one that does not")
	}
	for _, name := range earlier() {
		if !there(t, w, name) {
			t.Errorf("a failed call removed %s", name)
		}
	}
}
