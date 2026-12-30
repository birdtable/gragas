package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// movedRelease is release 1.2.0 of the stand-in with std.errors.2 retired, and
// std.errors.3 retired and replaced by std.errors.30.
func movedRelease(t *testing.T) map[string]string {
	t.Helper()
	files := upRelease(t, "1.2.0")
	b := files[format.RulebookFile]
	at := strings.Index(b, `"id": "std.errors.2"`)
	if at < 0 {
		t.Fatal("the stand-in holds no rule std.errors.2")
	}
	b = b[:at] + strings.Replace(b[at:], `"status": "active"`, `"status": "retired"`, 1)
	// the retired one stands where it stood, and its replacement before the next
	was := strings.Index(b, `"id": "std.errors.3"`)
	end := strings.Index(b, `"id": "std.errors.4"`)
	if was < 0 || end < was {
		t.Fatal("the stand-in holds no rule std.errors.3 before std.errors.4")
	}
	rule := b[was:end]
	retired := strings.Replace(rule, `"status": "active"`, `"status": "retired", "replaced_by": "std.errors.30"`, 1)
	b = b[:was] + retired + strings.Replace(rule, `"id": "std.errors.3"`, `"id": "std.errors.30"`, 1) + b[end:]
	files[format.RulebookFile] = releaseJSON(b)
	return files
}

// skippedPin is the pin at version with each of skips as a line of its own.
func skippedPin(version string, skips ...string) string {
	return strings.Replace(upPin(version), "\n  ]\n}\n", "\n  ],\n  \"skip\": [\n    "+strings.Join(skips, ",\n    ")+"\n  ]\n}\n", 1)
}

// skipLine is a line of skip that leaves rule out in the folder in.
func skipLine(rule, in string) string {
	return `{"rule": "` + rule + `", "in": ["` + in + `"],"reason":"r"}`
}

// fourSkips are skips of one rule the move to movedRelease retires, one it
// replaces and two it leaves alone, the first named by the caller.
func fourSkips(renamed string) []string {
	return []string{skipLine("std.errors.2", "internal/legacy"), skipLine("std.errors.3", "internal/legacy"),
		skipLine(renamed, "internal/legacy"), skipLine("std.errors.1", "internal/legacy")}
}

// oldWaivers is a waivers file left in the project, which nothing reads.
const oldWaivers = "{}\n"

// upMoved is a project on 1.0.0 whose source lists movedRelease as 1.2.0, with
// fourSkips in its pin and a waivers file beside it.
func upMoved(t *testing.T) upProject {
	t.Helper()
	return upMovedWith(t, fourSkips("std.errors.4")...)
}

// upMovedWith is upMoved with skips as the pin's lines of skip.
func upMovedWith(t *testing.T, skips ...string) upProject {
	t.Helper()
	return upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0",
		files: map[string]string{pinFile: skippedPin("1.0.0", skips...), upWaivers: oldWaivers},
		plant: func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			w.SeedFolderRelease(upFrom, "v1.2.0", movedRelease(t))
		}}
}

// upFiles is each file of the project's .gragas folder an upgrade may write,
// "" for one that is not there.
func upFiles(w *porttest.World) map[string]string {
	out := map[string]string{}
	for _, p := range []string{pinFile, upLock, upState, upWaivers, format.ProjectHistoryFile, placedAt, ownAt} {
		out[p], _ = w.File(upRepo, p)
	}
	return out
}

// planned is the change of u's upgrade in w, which must be one to make.
func planned(t *testing.T, w *porttest.World, u upProject) *coreapi.Change {
	t.Helper()
	ch, r, err := upgradeIn(t, w, u)
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want a change", r, err)
	}
	return ch
}

// TestAnUpgradeWritesTheMoveAndItsYes: the yes writes the state file, the pin
// at the release moved to with each skip as it was, the lock, and one line of the
// project's history; the waivers file is left as it is, and a second upgrade
// has nothing to do.
//
// Risk: a pin at one release and a lock at another, or a move with no record.
func TestAnUpgradeWritesTheMoveAndItsYes(t *testing.T) {
	t.Parallel()
	u := upMoved(t)
	w := upWorld(t, u)
	ch := planned(t, w, u)
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Done || out.Nothing {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	got, to := upFiles(w), movedRelease(t)
	sum := porttest.TreeSum(to)
	if want := skippedPin("1.2.0", fourSkips("std.errors.4")...); got[pinFile] != want {
		t.Errorf("the pin is\n%s\nwant\n%s", got[pinFile], want)
	}
	if want := upgradedLock("1.0.0", "1.2.0", sum, to); got[upLock] != want {
		t.Errorf("the lock is\n%s\nwant\n%s", got[upLock], want)
	}
	if got[upWaivers] != oldWaivers {
		t.Errorf("the upgrade changed the waivers file to\n%s", got[upWaivers])
	}
	if !strings.Contains(got[upState], upFrom) {
		t.Errorf("the state file does not name the source read:\n%s", got[upState])
	}
	h := got[format.ProjectHistoryFile]
	if strings.Count(h, "\n") != 1 || !strings.Contains(h, `"entity":"release:fixture-parent@1.2.0"`) || !strings.Contains(h, `"kind":"upgrade"`) || !strings.Contains(h, `"who":"`+testWho+`"`) {
		t.Errorf("the history is\n%s\nwant one line for the upgrade", h)
	}
	if what, next := ch.Closing(); what != "the project is at release 1.2.0 of fixture-parent" || next != "gragas check" {
		t.Errorf("the run closes on %q and %q", what, next)
	}
	if _, r, err := upgradeIn(t, w, u); r != nil || err == nil || !strings.Contains(err.Error(), "nothing to upgrade") {
		t.Errorf("a second upgrade = %+v, %v; want nothing to upgrade", r, err)
	}
}

// TestAnUpgradeWritesOnlyWhatTheMoveChanges: a pin no skip of which moves and
// that names the release already is left as it is, even one gragas would write
// otherwise, and a state file git tracks is not written.
//
// Risk: an upgrade that rewrites a person's file for nothing.
func TestAnUpgradeWritesOnlyWhatTheMoveChanges(t *testing.T) {
	t.Parallel()
	stays := skippedPin("1.2.0", `{ "rule" :"std.errors.1" ,"reason":"r"}`)
	tracked := `{"format":2,"withdrawn":[]}` + "\n"
	u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.2.0", lock: "1.0.0", files: map[string]string{pinFile: stays, upState: tracked},
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedRepo(upRepo, porttest.Repo{Index: map[string]string{upState: tracked}})
		}}
	w := upWorld(t, u)
	before := upFiles(w)
	if out := planned(t, w, u).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	after := upFiles(w)
	for _, p := range []string{pinFile, upState} {
		if after[p] != before[p] {
			t.Errorf("the upgrade changed %s to\n%s", p, after[p])
		}
	}
	if after[upLock] == before[upLock] || after[format.ProjectHistoryFile] == "" {
		t.Errorf("the upgrade left the lock or the history as it was: %+v", after)
	}
}

// TestAnUpgradeWritesOverNoEdit: a file the yes writes that a person changed
// while the source was read ends the run refused, naming the file, with
// nothing written.
//
// Risk: an edit lost because the file's digest was taken after the fetch.
// Planted: the digests taken after the source is read.
func TestAnUpgradeWritesOverNoEdit(t *testing.T) {
	t.Parallel()
	for _, file := range []string{pinFile, upLock, upState} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			u := upMoved(t)
			w := upWorld(t, u)
			armed, edited := false, ""
			u.ask = func(a *coreapi.ProjectAsk) {
				open := a.OpenHistory
				// the history is asked about the state file as the source is read
				a.OpenHistory = func() (port.History, error) {
					if armed && edited == "" {
						was, _ := w.File(upRepo, file)
						edited = was + "\n"
						if err := w.Ports().Writer.Replace(upRepo, file, []byte(edited)); err != nil {
							return nil, err
						}
					}
					return open()
				}
			}
			ch := planned(t, w, u)
			before := upFiles(w)
			armed = true
			out := ch.Apply(t.Context(), "")
			if edited == "" {
				t.Fatal("no edit was made while the source was read")
			}
			if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), file) {
				t.Errorf("the upgrade ended %+v (%v), want it refused over %s", out, out.Refusal, file)
			}
			before[file] = edited
			if after := upFiles(w); !maps.Equal(after, before) {
				t.Errorf("a refused upgrade wrote: %+v", after)
			}
		})
	}
}

// TestAnUpgradeAnotherRunMadeFirstIsDone: a project moved between the plan and
// the lock is done with nothing to do, and no second line. Risk: two lines of
// history for one move.
func TestAnUpgradeAnotherRunMadeFirstIsDone(t *testing.T) {
	t.Parallel()
	u := upMoved(t)
	w := upWorld(t, u)
	first := planned(t, w, u)
	u.run = "run-2"
	second := planned(t, w, u)
	if out := first.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the first upgrade ended %+v, want done", out)
	}
	before := upFiles(w)
	if out := second.Apply(t.Context(), ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("the second upgrade ended %+v, want done with nothing to do", out)
	}
	if after := upFiles(w); !maps.Equal(after, before) {
		t.Errorf("the second upgrade wrote: %+v", after)
	}
}

// TestAnUpgradeWritesNoPinThatIsNotRead: a pin at its cap, moved to a version
// whose number is a byte longer, ends the upgrade refused by the pin's bound,
// with the folder as it was. Risk: a project whose pin no command reads.
func TestAnUpgradeWritesNoPinThatIsNotRead(t *testing.T) {
	t.Parallel()
	const most = 1 << 20
	line := func(reason string) string { return `{"rule": "std.errors.1", "reason": "` + reason + `"}` }
	u := upMovedWith(t, line(strings.Repeat("a", most-len(skippedPin("1.0.0", line(""))))))
	u.run = "run-1"
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		w.SeedFolderRelease(upFrom, "v1.10.0", upRelease(t, "1.10.0"))
	}
	w := upWorld(t, u)
	was := upFiles(w)
	if len(was[pinFile]) != most {
		t.Fatalf("the pin planted is %d bytes, want %d", len(was[pinFile]), most)
	}
	ch, r, err := upgradeIn(t, w, u)
	if ch != nil || err != nil || r == nil {
		t.Fatalf("got a change %t, %+v, %v; want a refusal", ch != nil, r, err)
	}
	if r.Word() != model.Refused || !strings.Contains(r.Observed(), pinFile+" cannot be written") || !strings.Contains(r.Observed(), "longer than 1048576 bytes") {
		t.Errorf("got %s %q; want refused by the pin's bound", r.Word(), r.Observed())
	}
	if now := upFiles(w); !maps.Equal(now, was) {
		t.Error("the refused upgrade wrote")
	}
}
