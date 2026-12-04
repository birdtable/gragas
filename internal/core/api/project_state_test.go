package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const stateFile = ".gragas/state.yaml"

func stateOf(day string) string { return "format: 1\nlast_fetch: \"" + day + "\"\n" }

func withdrawnRows(p model.ProjectCheck) []string {
	var out []string
	for _, n := range p.NotChecked {
		if strings.HasPrefix(n.Msg, "withdrawn:") {
			out = append(out, n.Msg)
			if n.Tool != "" {
				out = append(out, "the row names the tool "+n.Tool+", which would end the run not ready")
			}
		}
	}
	return out
}

// TestCheckSaysWhenTheWithdrawnListWasNotChecked: a project pinned to a
// release says in a row that names no tool why the withdrawn list was not
// checked: the state file is missing, records no fetch, one too old or one
// dated after today, or lists the release. A recent one that does not says
// nothing, since fetch --apply read the list that day, and so does a project
// with no version. Planted failure: a recent fetch still read as not checked,
// or Stale taken out of withdrawnWhy.
func TestCheckSaysWhenTheWithdrawnListWasNotChecked(t *testing.T) {
	t.Parallel()
	const said = "withdrawn: not checked on this machine: .gragas/state.yaml"
	for _, c := range []struct {
		name, version, state string
		want                 []string
	}{
		{"missing", "1.0.0", "", []string{said + " is not there"}},
		{"no fetch recorded", "1.0.0", "format: 1\n", []string{said + " records no fetch"}},
		{"stale", "1.0.0", stateOf("2026-11-14"), []string{"withdrawn: not checked on this machine: the last fetch, 2026-11-14, is older than 7 days"}},
		{"as old as allowed", "1.0.0", stateOf("2026-11-15"), nil},
		{"dated after today", "1.0.0", stateOf("2099-01-01"), []string{"withdrawn: not checked on this machine: the last fetch, 2099-01-01, is dated after today"}},
		{"lists the release", "1.0.0", stateOf("2026-11-21") + "withdrawn:\n  - 1.0.0\n", []string{said + " lists release 1.0.0 as withdrawn, and check does not say why: run gragas fetch --apply"}},
		{"no release pinned", "", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			if c.state != "" {
				files[stateFile] = c.state
			}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), files, "go")
			l.Pin.Version = c.version
			a := tracked(t, w, l, map[string]string{})
			a.Files, a.WithdrawnDays = coreapi.ProjectNames{State: stateFile}, 7
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if rows := withdrawnRows(got); !slices.Equal(rows, c.want) {
				t.Errorf("rows %q, want %q", rows, c.want)
			}
		})
	}
}

// TestCheckWarnsOfATrackedStateFile: a state file git's index holds is a
// finding of the tracked files, and its recent last fetch is not taken as
// this machine's; one on disk alone is neither; and when the index cannot be
// read, the last fetch is not taken either. Planted failure: a tracked file's
// last fetch read as this machine's, or an index not read taken as one that
// does not hold the file.
func TestCheckWarnsOfATrackedStateFile(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{true, false} {
		files := map[string]string{stateFile: stateOf("2026-11-22")}
		w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), files, "go")
		index := map[string]string{}
		if held {
			index[stateFile] = files[stateFile]
		}
		l.Pin.Version = "1.0.0"
		a := tracked(t, w, l, index)
		a.Files, a.WithdrawnDays = coreapi.ProjectNames{State: stateFile}, 7
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		if held {
			want = []string{"withdrawn: not checked on this machine: git tracks .gragas/state.yaml, so its last fetch may be another machine's"}
		}
		if rows := withdrawnRows(got); !slices.Equal(rows, want) {
			t.Errorf("tracked %v: rows %q, want %q", held, rows, want)
		}
		warned := slices.ContainsFunc(ofKind(got, model.GateTrackedFiles), func(f model.GateFinding) bool {
			return f.File == stateFile && strings.HasPrefix(f.Msg, "warning: git tracks")
		})
		if warned != held {
			t.Errorf("tracked %v: warned %v, findings %+v", held, warned, got.Findings)
		}
	}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), map[string]string{stateFile: stateOf("2026-11-22")}, "go")
	l.Pin.Version = "1.0.0"
	a := tracked(t, w, l, nil)
	a.Files, a.WithdrawnDays = coreapi.ProjectNames{State: stateFile}, 7
	a.OpenHistory = func() (port.History, error) { return nil, errors.New("no git here") }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"withdrawn: not checked on this machine: whether git tracks .gragas/state.yaml is not known, so its last fetch may be another machine's"}
	if rows := withdrawnRows(got); !slices.Equal(rows, want) {
		t.Errorf("an index not read: rows %q, want %q", rows, want)
	}
}

// TestWriteStateLeavesAFileThatSaysTheSame: a run that found nothing new
// makes no write, so the file keeps its bytes and its time; one that found
// something replaces it whole; a newer file is never written over.
func TestWriteStateLeavesAFileThatSaysTheSame(t *testing.T) {
	t.Parallel()
	// written by hand, in a form the renderer does not write
	const held = "# this machine\nformat: 1\nlast_fetch: \"2026-11-20\"\n"
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), map[string]string{stateFile: held}, "go")
	p := w.Ports()
	same := model.ProjectState{LastFetch: "2026-11-20"}
	wrote, err := coreapi.WriteState(p.Tree, p.Writer, l.Root, stateFile, same)
	if now, _ := w.File(l.Root, stateFile); err != nil || wrote || now != held || len(w.Writes) != 0 {
		t.Fatalf("nothing new: wrote %v, %v, %d writes, file %q", wrote, err, len(w.Writes), now)
	}
	next := model.ProjectState{LastFetch: "2026-11-22", Tools: []model.StateTool{{Name: "golangci-lint", Version: "2.1.6", Tested: true, Step: "tools-file"}}}
	wrote, err = coreapi.WriteState(p.Tree, p.Writer, l.Root, stateFile, next)
	if now, _ := w.File(l.Root, stateFile); err != nil || !wrote || !strings.Contains(now, "step: tools-file") {
		t.Fatalf("something new: wrote %v, %v, file %q", wrote, err, now)
	}
	newer := w.Seed("newer", map[string]string{stateFile: "format: 99\n"})
	if wrote, err := coreapi.WriteState(p.Tree, p.Writer, newer, stateFile, next); err == nil || wrote {
		t.Fatalf("a newer file: wrote %v, %v; want it refused and left", wrote, err)
	}
}
