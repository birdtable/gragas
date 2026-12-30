package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const stateFile = ".gragas/state.json"

// stateOf is a state file whose list for the pin's source, "book", was read on
// day and withdraws releases.
func stateOf(day string, releases ...string) string {
	return jsonLine(stateDoc(day, releases...))
}

// stateDoc is stateOf before it is one line.
func stateDoc(day string, releases ...string) string {
	s := "format: 2\nwithdrawn:\n  - source: book\n    read: \"" + day + "\"\n"
	if len(releases) > 0 {
		s += "    releases: [" + strings.Join(releases, ", ") + "]\n"
	}
	return s
}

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
	held := jsonLine("format: 2\nwithdrawn:\n  - {source: book, read: \"2026-11-20\"}\n")
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), map[string]string{stateFile: held}, "go")
	p := w.Ports()
	same := model.ProjectState{Withdrawn: []model.WithdrawnList{{Source: "book", Read: "2026-11-20"}}}
	wrote, err := coreapi.WriteState(p.Tree, p.Writer, l.Root, stateFile, same)
	if now, _ := w.File(l.Root, stateFile); err != nil || wrote || now != held || len(w.Writes) != 0 {
		t.Fatalf("nothing new: wrote %v, %v, %d writes, file %q", wrote, err, len(w.Writes), now)
	}
	next := model.ProjectState{Withdrawn: same.Withdrawn, Tools: []model.StateTool{{Name: "golangci-lint", Version: "2.1.6", Tested: true, Step: "tools-file"}}}
	wrote, err = coreapi.WriteState(p.Tree, p.Writer, l.Root, stateFile, next)
	if now, _ := w.File(l.Root, stateFile); err != nil || !wrote || !strings.Contains(now, `"step":"tools-file"`) {
		t.Fatalf("something new: wrote %v, %v, file %q", wrote, err, now)
	}
	newer := w.Seed("newer", map[string]string{stateFile: jsonLine("format: 99\n")})
	if wrote, err := coreapi.WriteState(p.Tree, p.Writer, newer, stateFile, next); err == nil || wrote {
		t.Fatalf("a newer file: wrote %v, %v; want it refused and left", wrote, err)
	}
}

// tipList is the withdrawn list file naming the releases, as a source's tip
// holds it.
func tipList(versions ...string) string { return tipListWith("", versions...) }

// tipListWith is tipList with more members of the list after its releases, each
// written with the comma before it.
func tipListWith(more string, versions ...string) string {
	entries := make([]string, len(versions))
	for i, v := range versions {
		entries[i] = `{"release":"` + v + `","reason":"a rule that refuses good code","date":"2026-11-01"}`
	}
	return `{"format":1,"withdrawn":[` + strings.Join(entries, ",") + "]" + more + "}"
}

// TestCheckReadsTheWithdrawnList: a state file that is missing or too old
// has the list read at the tip of the pin's source; the run records the day
// and the list, and a second run that finds the same makes no write. A list
// that names the pinned release is a warning finding of its own kind. A
// recent file of this machine's own is not read again, and one git tracks, or
// one whose tracking is not known, is read but never written. A source that
// cannot be reached, with no tip kept, is a row that names no tool. A list
// the cache kept speaks only as of the last fetch: that date stays, and past
// the limit a row says so. A list that drops a release the file keeps is
// refused in a row, and nothing is written.
func TestCheckReadsTheWithdrawnList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, state      string
		tracked, noGit   bool
		tip              []string // nil: the source is not seeded, so a read fails the test
		offline          bool     // the source is down, with the tip read once kept
		down             bool     // the source is down, and no tip was ever kept
		noNames          bool     // no names list is set, so a row says a reason that came ready made
		recorded         []string
		lastFetch        string
		rows             []string // each a prefix of a row
		withdrawnRelease bool
		says             string // the end of the finding's text, when it is held to one
	}{
		{name: "missing", tip: []string{"0.9.0"}, recorded: []string{"0.9.0"}, lastFetch: "2026-11-22"},
		{name: "stale", state: stateOf("2026-11-01"), tip: []string{"1.0.0", "0.9.0"},
			recorded: []string{"0.9.0", "1.0.0"}, lastFetch: "2026-11-22", withdrawnRelease: true},
		{name: "recent and its own", state: stateOf("2026-11-21", "1.0.0"), withdrawnRelease: true},
		{name: "recent but tracked", state: stateOf("2026-11-21"), tracked: true, tip: []string{"1.0.0"}, withdrawnRelease: true},
		{name: "git not read", state: stateOf("2026-11-21"), noGit: true, tip: []string{}},
		{name: "source down, no tip kept", state: stateOf("2026-11-01"), down: true, noNames: true,
			rows: []string{"withdrawn: not checked on this machine: the withdrawn list could not be read: "}},
		{name: "source down, no tip kept, a names list", state: stateOf("2026-11-01"), down: true,
			rows: []string{"withdrawn: not checked on this machine: the withdrawn list could not be read, and this machine has none"}},
		{name: "kept tip, file too old", state: stateOf("2026-11-01", "0.9.0"), tip: []string{"0.9.0", "1.0.0"}, offline: true,
			recorded: []string{"0.9.0", "1.0.0"}, lastFetch: "2026-11-01", withdrawnRelease: true,
			rows: []string{"withdrawn: not checked on this machine: the last fetch, 2026-11-01, is older than 7 days"}},
		{name: "kept tip, tracked and offline", state: stateOf("2026-11-21"), tracked: true, tip: []string{"1.0.0"}, offline: true,
			withdrawnRelease: true, says: "as the cached list says, its date not known",
			rows: []string{"withdrawn: not checked on this machine: the source could not be reached and git tracks "}},
		{name: "kept tip, git not read and offline", state: stateOf("2026-11-21"), noGit: true, tip: []string{"1.0.0"}, offline: true,
			withdrawnRelease: true, says: "as the cached list says, its date not known",
			rows: []string{"withdrawn: not checked on this machine: the source could not be reached and whether git tracks "}},
		{name: "format 1", state: `{"format":1}` + "\n",
			rows: []string{"withdrawn: not checked on this machine: .gragas/state.json:1: format 1 of the state file is no longer read: "}},
		// a list with no day it was read on is not kept, so nothing is written
		{name: "kept tip, no file", tip: []string{"0.9.0"}, offline: true,
			rows: []string{"withdrawn: not checked on this machine: .gragas/state.json is not there"}},
		{name: "a list that takes a withdrawal back", state: stateOf("2026-11-01", "1.0.0"), tip: []string{"0.9.0"},
			rows: []string{"withdrawn: not checked on this machine: the withdrawn list was refused: "}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			if c.state != "" {
				files[stateFile] = c.state
			}
			rules := goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck"))
			w, l := projectOf(t, rules, files, "go")
			releases := releasedPin(t, w, &l, projBook(rules))
			if c.tip != nil {
				w.CommitTip(l.Pin.Source, release.WithdrawnPath, tipList(c.tip...))
			}
			if c.offline {
				if _, err := release.ReadWithdrawn(t.Context(), w.Ports().Medium, l.Pin.Source, model.WithdrawnList{}); err != nil {
					t.Fatal(err)
				}
			}
			if c.offline || c.down {
				w.Unreachable(l.Pin.Source)
			}
			index := map[string]string{}
			if c.tracked {
				index[stateFile] = c.state
			}
			a := tracked(t, w, l, index)
			if c.noGit {
				a.OpenHistory = func() (port.History, error) { return nil, errors.New("no git here") }
			}
			if c.noNames {
				a.NamesFile = ""
			}
			a.Files, a.WithdrawnDays, a.Releases = coreapi.ProjectNames{State: stateFile}, 7, releases
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			rows := withdrawnRows(got)
			if len(rows) != len(c.rows) {
				t.Fatalf("rows %q, want those starting %q", rows, c.rows)
			}
			for i, r := range rows {
				if !strings.HasPrefix(r, c.rows[i]) {
					t.Errorf("row %q, want it to start %q", r, c.rows[i])
				}
			}
			found := ofKind(got, model.GateWithdrawn)
			if (len(found) == 1) != c.withdrawnRelease || len(found) > 1 {
				t.Errorf("withdrawn findings %+v, want one: %v", found, c.withdrawnRelease)
			}
			for _, f := range found {
				if !strings.HasPrefix(f.Msg, "warning: release 1.0.0 is withdrawn") || f.File != stateFile {
					t.Errorf("finding %+v", f)
				}
				if c.says != "" && !strings.HasSuffix(f.Msg, c.says) {
					t.Errorf("finding %q, want it to end %q", f.Msg, c.says)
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
			if err != nil || held.LastFetch != c.lastFetch || !slices.Equal(held.Releases("book"), c.recorded) {
				t.Fatalf("recorded %+v (%v), want the fetch of %q and %q", held, err, c.lastFetch, c.recorded)
			}
			if c.offline {
				return
			}
			writes := len(w.Writes)
			// the file is recent now, so the next run reads it and writes nothing
			if _, err := checkIn(t, w, l, a); err != nil || len(w.Writes) != writes {
				t.Fatalf("a second run: %v, %d writes after %d", err, len(w.Writes), writes)
			}
		})
	}
}

// TestCheckSaysNothingOfTheListWithNoReleasePinned: a project that pins no
// release has no list to be held to, so the source is not asked.
func TestCheckSaysNothingOfTheListWithNoReleasePinned(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), nil, "go")
	a := tracked(t, w, l, nil)
	a.Files, a.WithdrawnDays = coreapi.ProjectNames{State: stateFile}, 7
	got, err := checkIn(t, w, l, a)
	if rows := withdrawnRows(got); err != nil || rows != nil || len(ofKind(got, model.GateWithdrawn)) != 0 {
		t.Errorf("%v: rows %q, findings %+v; want none", err, rows, got.Findings)
	}
}

// archivedTip is the withdrawn list at a source's tip that withdraws 0.9.0
// and says the rulebook is archived, with successor as its unsigned word, and
// more members after that, each with the comma before it.
func archivedTip(successor string, more ...string) string {
	return tipListWith(`,"archived":{"successor":"`+successor+`","date":"2026-11-10"}`+strings.Join(more, ""), "0.9.0")
}

// stateArchived is stateOf with the archive the list named kept.
func stateArchived(day, successor string) string {
	return jsonLine(stateDoc(day, "0.9.0") + "    archived: {successor: \"" + successor + "\", date: \"2026-11-10\"}\n")
}

// TestCheckWarnsOfTheArchiveTheListNames: a rulebook whose withdrawn list
// says it is archived is a warning finding at the pin, as of the list: one
// the state file keeps, or one read at the tip, which the file then keeps.
// Its successor is shown quoted, never followed. A list taken that names no
// archive says nothing of one, and a list not taken leaves the row that says
// the archive was not checked. A list that drops the archive the file keeps
// is refused in a row, so nothing is written and no finding speaks of it.
//
// Risk: a project kept on a rulebook nobody changes any more, unwarned though
// its list says so; or an archive, once read, taken back by a rewritten list.
// Planted: the archive case of releaseChecks taken out, or StillArchived taken
// out of ReadWithdrawn.
func TestCheckWarnsOfTheArchiveTheListNames(t *testing.T) {
	t.Parallel()
	const next = "https://example.com/next.git"
	for _, c := range []struct {
		name, state, tip string // tip "": the source is not seeded, so a read fails the test
		finding, says    string
		recorded         bool // the file keeps the archive after the run
		row, refused     bool // the archive not checked; the list refused
	}{
		{name: "kept in a recent file", state: stateArchived("2026-11-21", next), recorded: true,
			finding: "warning: the rulebook example is archived, as the list read on 2026-11-21 says", says: "the successor \"" + next + "\", archived on 2026-11-10"},
		{name: "read at the tip", state: stateOf("2026-11-01"), tip: archivedTip(next), recorded: true,
			finding: "warning: the rulebook example is archived, as the list read on 2026-11-22 says", says: "the successor \"" + next + "\", archived on 2026-11-10"},
		{name: "a successor that would steer a terminal", state: stateOf("2026-11-01"), tip: archivedTip(`next\u001b[2J`), recorded: true,
			finding: "warning: the rulebook example is archived", says: `the successor "next\x1b[2J", archived on 2026-11-10`},
		{name: "a list with no archive", state: stateOf("2026-11-01"), tip: tipList("0.9.0")},
		{name: "a list that takes the archive back", state: stateArchived("2026-11-01", next), tip: tipList("0.9.0"), row: true, refused: true, recorded: true},
		{name: "a list that names another successor", state: stateArchived("2026-11-01", next), tip: archivedTip("https://example.com/other.git"), row: true, refused: true, recorded: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rules := goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck"))
			w, l := projectOf(t, rules, map[string]string{stateFile: c.state}, "go")
			releases := releasedPin(t, w, &l, projBook(rules))
			if c.tip != "" {
				w.CommitTip(l.Pin.Source, release.WithdrawnPath, c.tip)
			}
			a := tracked(t, w, l, nil)
			a.Files, a.WithdrawnDays, a.Releases = coreapi.ProjectNames{State: stateFile}, 7, releases
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateArchived)
			switch {
			case c.finding == "" && len(f) != 0, c.finding != "" && len(f) != 1:
				t.Fatalf("archived findings %+v, want one: %v", f, c.finding != "")
			case c.finding != "" && (f[0].File != l.PinPath || !strings.HasPrefix(f[0].Msg, c.finding) || !strings.HasSuffix(f[0].Msg, c.says)):
				t.Errorf("finding %+v, want at %s %q ... %q", f[0], l.PinPath, c.finding, c.says)
			}
			if rows := notCheckedWith(got, project.NotCheckedArchived); c.row != (len(rows) == 1) || len(rows) > 1 {
				t.Errorf("archived rows %+v, want one: %v", rows, c.row)
			}
			refused := slices.ContainsFunc(withdrawnRows(got), func(r string) bool { return strings.Contains(r, "the withdrawn list was refused: ") })
			if refused != c.refused {
				t.Errorf("withdrawn rows %q, want the list refused: %v", withdrawnRows(got), c.refused)
			}
			if c.refused && len(w.Writes) != 0 {
				t.Errorf("%d writes after a refused list, want none", len(w.Writes))
			}
			now, _ := w.File(l.Root, stateFile)
			held, err := project.ParseState(stateFile, []byte(now))
			if err != nil || (held.List("book").Archived != nil) != c.recorded {
				t.Errorf("file %q (%v), want the archive kept: %v", now, err, c.recorded)
			}
		})
	}
}
