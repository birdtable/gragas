package proof_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// runFolder is a run's files by their paths: outputs, and the run.json that names each with its size and sum.
func runFolder(t *testing.T, name string, outputs map[string]string) map[string]string {
	t.Helper()
	type output struct {
		Name   string `json:"name"`
		Size   int    `json:"size"`
		SHA256 string `json:"sha256"`
	}
	dir := proof.RunsDir + "/" + name + "/"
	named, files := []output{}, map[string]string{}
	for _, n := range slices.Sorted(maps.Keys(outputs)) {
		named = append(named, output{n, len(outputs[n]), digest.Hex([]byte(outputs[n]))})
		files[dir+n] = outputs[n]
	}
	list, err := json.Marshal(named)
	if err != nil {
		t.Fatal(err)
	}
	files[dir+"run.json"] = runOf(`{"tool":"shelf","version":"1.0.0","args":["list"],"exit":0,"env":{},"outputs":` + string(list) + `}`)
	return files
}

// opened opens the runs of a project with files, once plant has changed it.
func opened(t *testing.T, files map[string]string, plant func(*porttest.World, model.Root)) ([]proof.OpenedRun, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("/project", files)
	if plant != nil {
		plant(w, root)
	}
	return proof.OpenRecordedRuns(w.Ports().Tree, root)
}

func joined(all ...map[string]string) map[string]string {
	out := map[string]string{"README.md": "a project\n"}
	for _, files := range all {
		maps.Copy(out, files)
	}
	return out
}

// TestARecordedRunIsOpened reads two runs, one with a record, in the order of their names.
func TestARecordedRunIsOpened(t *testing.T) {
	t.Parallel()
	runs, err := opened(t, joined(
		runFolder(t, "list", map[string]string{"list.out": "notes  3\n"}),
		runFolder(t, "gate", map[string]string{"record.jsonl": acceptedRecord, "empty.err": ""}),
	), nil)
	if err != nil || len(runs) != 2 {
		t.Fatalf("got %d runs and %v, want two", len(runs), err)
	}
	gate, list := runs[0], runs[1]
	if gate.Name != "gate" || gate.Err != nil || gate.Run == nil || gate.Record == nil || len(gate.Record.Items) == 0 {
		t.Errorf("the run with a record is not read: %+v", gate)
	}
	if list.Name != "list" || list.Err != nil || list.Run == nil || list.Record != nil {
		t.Errorf("the run with no record is not read as one: %+v", list)
	}
}

// TestTheRunsFolderHoldsAtMostItsBoundOfRuns: the bound of runs is opened, and
// one run more is refused. Risk: a bound one too low, or none.
//
// boundary: maxRuns
func TestTheRunsFolderHoldsAtMostItsBoundOfRuns(t *testing.T) {
	t.Parallel()
	of := func(n int) map[string]string {
		all := joined()
		for i := range n {
			maps.Copy(all, runFolder(t, "run-"+strconv.Itoa(i), nil))
		}
		return all
	}
	if runs, err := opened(t, of(proof.MaxRuns), nil); err != nil || len(runs) != proof.MaxRuns {
		t.Errorf("at the bound: %d runs, %v", len(runs), err)
	}
	_, err := opened(t, of(proof.MaxRuns+1), nil)
	refused(t, "one past the bound", err, "over "+strconv.Itoa(proof.MaxRuns)+" runs")
}

// TestARecordedRunIsNoneOnlyWhereNothingIsThere tells a project with no runs from one whose folder is not one.
func TestARecordedRunIsNoneOnlyWhereNothingIsThere(t *testing.T) {
	t.Parallel()
	link := func(at string) func(*porttest.World, model.Root) {
		return func(w *porttest.World, root model.Root) { w.Link(root, at, "elsewhere") }
	}
	many := joined()
	for i := range 33 {
		maps.Copy(many, runFolder(t, "run-"+strconv.Itoa(i), nil))
	}
	for name, c := range map[string]struct {
		files map[string]string
		plant func(*porttest.World, model.Root)
		want  string
	}{
		"no folder of gragas": {joined(), nil, ""},
		"no folder of runs":   {joined(map[string]string{".gragas/config.yml": "a: b\n"}), nil, ""},
		"gragas is a file":    {joined(map[string]string{".gragas": "x"}), nil, ".gragas is not a folder"},
		"gragas is a link":    {joined(), link(".gragas"), ".gragas is not a folder"},
		"runs is a file":      {joined(map[string]string{".gragas/runs": "x"}), nil, ".gragas/runs is not a folder"},
		"runs is a link":      {joined(map[string]string{".gragas/a": "x"}), link(".gragas/runs"), ".gragas/runs is not a folder"},
		"33 runs":             {many, nil, "over 32 runs"},
	} {
		runs, err := opened(t, c.files, c.plant)
		held(t, name, err, c.want)
		if len(runs) > 0 {
			t.Errorf("%s: %d runs answered, want none", name, len(runs))
		}
	}
}

// TestARecordedRunFolderRefusals plants one fault in a run's folder. The run is refused by its place, the file is
// named, and the run beside it is read.
func TestARecordedRunFolderRefusals(t *testing.T) {
	t.Parallel()
	const dir = proof.RunsDir + "/bad/"
	add := func(at, content string) func(*testing.T, map[string]string) {
		return func(_ *testing.T, files map[string]string) { files[at] = content }
	}
	for name, c := range map[string]struct {
		change       func(*testing.T, map[string]string)
		plant        func(*porttest.World, model.Root)
		want, output string
	}{
		"no run.json":    {func(_ *testing.T, files map[string]string) { delete(files, dir+"run.json") }, nil, "no run.json", ""},
		"run.json large": {add(dir+"run.json", strings.Repeat(" ", 1<<20+1)), nil, "run.json is over 1 MiB", ""},
		"output large":   {add(dir+"list.out", strings.Repeat(" ", 16<<20+1)), nil, "over 16 MiB", "list.out"},
		"output edited":  {add(dir+"list.out", "notes  4\n"), nil, "commands[0].outputs[0].sha256: the file has another sum", "list.out"},
		"file not named": {add(dir+"acme.txt", "x"), nil, "a file run.json does not name", "acme.txt"},
		"folder inside":  {add(dir+"acme/list.out", "x"), nil, "not an ordinary file", "acme"},
		"record not read": {func(t *testing.T, files map[string]string) {
			t.Helper()
			maps.Copy(files, runFolder(t, "bad", map[string]string{"list.out": "x", "record.jsonl": "acme\n"}))
		}, nil, "line 1: bad syntax at byte 0", ""},
		"65 outputs": {func(_ *testing.T, files map[string]string) {
			for i := range 64 {
				files[dir+"out-"+strconv.Itoa(i)] = ""
			}
		}, nil, "over 64 outputs", ""},
		"link inside": {nil, func(w *porttest.World, root model.Root) {
			w.Link(root, dir+"acme.out", "list.out")
		}, "not an ordinary file", "acme.out"},
		"second name": {nil, func(w *porttest.World, root model.Root) {
			w.Name(root, dir+"list.out", "acme.out")
		}, "a file with more than one name", "list.out"},
	} {
		files := joined(runFolder(t, "bad", map[string]string{"list.out": "notes  3\n"}),
			runFolder(t, "whole", map[string]string{"list.out": "notes  3\n"}))
		if c.change != nil {
			c.change(t, files)
		}
		runs, err := opened(t, files, c.plant)
		if err != nil || len(runs) != 2 {
			t.Errorf("%s: got %d runs and %v, want two", name, len(runs), err)
			continue
		}
		oneRefused(t, name, runs[0], c.want, c.output)
		if runs[1].Err != nil || runs[1].Run == nil {
			t.Errorf("%s: the run beside it is not read: %v", name, runs[1].Err)
		}
	}
}

// oneRefused holds a run to its refusal, the file it names, and to answering nothing of what was read.
func oneRefused(t *testing.T, name string, run proof.OpenedRun, want, output string) {
	t.Helper()
	refused(t, name, run.Err, want)
	var r *proof.RecordRefusal
	if errors.As(run.Err, &r) && (r.Name != run.Name || r.Output != output) {
		t.Errorf("%s: refused at %q, %q, want %q, %q", name, r.Name, r.Output, run.Name, output)
	}
	if run.Run != nil || run.Record != nil {
		t.Errorf("%s: a refused run answers what was read of it", name)
	}
}

// TestARecordedRunEntryRefusals holds an entry beside the runs that is none.
func TestARecordedRunEntryRefusals(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		plant func(*porttest.World, model.Root)
		want  string
	}{
		"capitals":                {runFolder(t, "Acme", nil), nil, "not a run's name"},
		"device":                  {runFolder(t, "aux", nil), nil, "not a run's name"},
		"file":                    {map[string]string{proof.RunsDir + "/acme": "x"}, nil, "not a folder"},
		"file with no run's name": {map[string]string{proof.RunsDir + "/Acme.txt": "x"}, nil, "not a run's name"},
		"link": {nil, func(w *porttest.World, root model.Root) {
			w.Link(root, proof.RunsDir+"/acme", "whole")
		}, "not a folder"},
	} {
		runs, err := opened(t, joined(c.files, runFolder(t, "whole", nil)), c.plant)
		if err != nil || len(runs) != 2 {
			t.Errorf("%s: got %d runs and %v, want two", name, len(runs), err)
			continue
		}
		oneRefused(t, name, runs[0], c.want, "")
	}
}

// TestARecordedRunOverWhatIsLeft refuses the run that takes all of them over the bound, and reads the one after it.
func TestARecordedRunOverWhatIsLeft(t *testing.T) {
	t.Parallel()
	large := strings.Repeat(" ", 16<<20)
	runs, err := opened(t, joined(
		runFolder(t, "a", map[string]string{"first.out": large, "second.out": large}),
		runFolder(t, "b", map[string]string{"first.out": large, "second.out": large}),
		runFolder(t, "c", map[string]string{"first.out": "x"}),
	), nil)
	if err != nil || len(runs) != 3 {
		t.Fatalf("got %d runs and %v, want three", len(runs), err)
	}
	oneRefused(t, "b", runs[1], "over 64 MiB, with the runs read before it", "")
	if runs[0].Err != nil || runs[2].Err != nil {
		t.Errorf("the runs beside it are not read: %v, %v", runs[0].Err, runs[2].Err)
	}
}
