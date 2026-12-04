package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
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

// TestCheckSaysWhenTheWithdrawnListWasNotChecked: in a build that fetches
// no withdrawn list, a project pinned to a release says in a row that names
// no tool why the list was not checked: the state file is missing, records no
// fetch, one too old or one dated after today, lists the release, or is
// recent but tracked by git, so its word is not taken. A recent file of this
// machine's own speaks, and a project with no version says nothing.
func TestCheckSaysWhenTheWithdrawnListWasNotChecked(t *testing.T) {
	t.Parallel()
	const said = "withdrawn: not checked on this machine: .gragas/state.yaml"
	const unread = "withdrawn: not checked on this machine: git tracks .gragas/state.yaml, so its list is not taken, and this build does not read the withdrawn list yet"
	for _, c := range []struct {
		name, version, state string
		tracked              bool
		want                 []string
	}{
		{"missing", "1.0.0", "", false, []string{said + " is not there"}},
		{"no fetch recorded", "1.0.0", "format: 1\n", false, []string{said + " records no fetch"}},
		{"stale", "1.0.0", stateOf("2026-11-14"), false, []string{"withdrawn: not checked on this machine: the last fetch, 2026-11-14, is older than 7 days"}},
		{"as old as allowed", "1.0.0", stateOf("2026-11-15"), false, nil},
		{"recent but tracked", "1.0.0", stateOf("2026-11-21"), true, []string{unread}},
		{"dated after today", "1.0.0", stateOf("2099-01-01"), false, []string{"withdrawn: not checked on this machine: the last fetch, 2099-01-01, is dated after today"}},
		{"tracked and lists the release", "1.0.0", stateOf("2026-11-21") + "withdrawn:\n  - 1.0.0\n", true, []string{said + " lists release 1.0.0 as withdrawn, and this build does not confirm the list"}},
		{"no release pinned", "", "", false, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			if c.state != "" {
				files[stateFile] = c.state
			}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), files, "go")
			l.Pin.Version = c.version
			index := map[string]string{}
			if c.tracked {
				index[stateFile] = c.state
			}
			a := tracked(t, w, l, index)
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
// finding of the tracked files, and one on disk alone is none.
func TestCheckWarnsOfATrackedStateFile(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{true, false} {
		files := map[string]string{stateFile: stateOf("2026-11-22")}
		w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), files, "go")
		index := map[string]string{}
		if held {
			index[stateFile] = files[stateFile]
		}
		a := tracked(t, w, l, index)
		a.Files = coreapi.ProjectNames{State: stateFile}
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatal(err)
		}
		warned := slices.ContainsFunc(ofKind(got, model.GateTrackedFiles), func(f model.GateFinding) bool {
			return f.File == stateFile && strings.HasPrefix(f.Msg, "warning: git tracks")
		})
		if warned != held {
			t.Errorf("tracked %v: warned %v, findings %+v", held, warned, got.Findings)
		}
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

// fetchedList is a withdrawn list read through the port: the versions it
// answers, or err, and how many times it was asked.
type fetchedList struct {
	versions []string
	err      error
	asked    int
}

func (f *fetchedList) read(_ context.Context, pin model.Pin) ([]string, error) {
	f.asked++
	if pin.Version == "" {
		return nil, errors.New("asked for a pin with no release")
	}
	return f.versions, f.err
}

// TestCheckFetchesTheWithdrawnList: a state file that is missing or too old
// has the list fetched; the run records the day and the list, and a second run
// that finds the same makes no write. A list that names the pinned release is
// a warning finding of its own kind; one that could not be read is a row that
// names no tool. A recent file of this machine's own is not fetched again,
// and one git tracks, or one whose tracking is not known, is fetched but never
// written.
func TestCheckFetchesTheWithdrawnList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, state      string
		tracked, noGit   bool
		list             fetchedList
		asked            int
		recorded         []string
		rows             []string
		withdrawnRelease bool
	}{
		{name: "missing", list: fetchedList{versions: []string{"0.9.0"}}, asked: 1, recorded: []string{"0.9.0"}},
		{name: "stale", state: stateOf("2026-11-01"), list: fetchedList{versions: []string{"1.0.0", "0.9.0"}}, asked: 1,
			recorded: []string{"0.9.0", "1.0.0"}, withdrawnRelease: true},
		{name: "recent and its own", state: stateOf("2026-11-21") + "withdrawn:\n  - 1.0.0\n", list: fetchedList{versions: []string{}},
			withdrawnRelease: true},
		{name: "recent but tracked", state: stateOf("2026-11-21"), tracked: true, list: fetchedList{versions: []string{"1.0.0"}}, asked: 1,
			withdrawnRelease: true},
		{name: "git not read", state: stateOf("2026-11-21"), noGit: true, list: fetchedList{versions: []string{}}, asked: 1},
		{name: "could not be read", state: stateOf("2026-11-01"), list: fetchedList{err: errors.New("the host did not answer")}, asked: 1,
			rows: []string{"withdrawn: not checked on this machine: the withdrawn list could not be read: the host did not answer"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			if c.state != "" {
				files[stateFile] = c.state
			}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), files, "go")
			l.Pin.Version = "1.0.0"
			index := map[string]string{}
			if c.tracked {
				index[stateFile] = c.state
			}
			a := tracked(t, w, l, index)
			if c.noGit {
				a.OpenHistory = func() (port.History, error) { return nil, errors.New("no git here") }
			}
			list := c.list
			a.Files, a.WithdrawnDays, a.Withdrawn = coreapi.ProjectNames{State: stateFile}, 7, list.read
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if list.asked != c.asked {
				t.Errorf("the list was asked for %d times, want %d", list.asked, c.asked)
			}
			if rows := withdrawnRows(got); !slices.Equal(rows, c.rows) {
				t.Errorf("rows %q, want %q", rows, c.rows)
			}
			found := ofKind(got, model.GateWithdrawn)
			if (len(found) == 1) != c.withdrawnRelease || len(found) > 1 {
				t.Errorf("withdrawn findings %+v, want one: %v", found, c.withdrawnRelease)
			}
			for _, f := range found {
				if !strings.HasPrefix(f.Msg, "warning: release 1.0.0 is withdrawn") || f.File != stateFile {
					t.Errorf("finding %+v", f)
				}
			}
			if c.recorded == nil {
				if len(w.Writes) != 0 {
					t.Fatalf("%d writes, want none", len(w.Writes))
				}
				return
			}
			now, _ := w.File(l.Root, stateFile)
			held, err := project.ParseState(stateFile, []byte(now))
			if err != nil || held.LastFetch != "2026-11-22" || !slices.Equal(held.Withdrawn, c.recorded) {
				t.Fatalf("recorded %+v (%v), want the fetch of 2026-11-22 and %q", held, err, c.recorded)
			}
			writes := len(w.Writes)
			// the file is recent now, so the next run reads it and writes nothing
			if _, err := checkIn(t, w, l, a); err != nil || len(w.Writes) != writes || list.asked != c.asked {
				t.Fatalf("a second run: %v, %d writes after %d, asked %d times", err, len(w.Writes), writes, list.asked)
			}
		})
	}
}
