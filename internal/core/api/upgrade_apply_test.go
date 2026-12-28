package coreapi_test

import (
	"maps"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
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

// threeWaivers is a waivers file of one waiver the move to movedRelease makes
// redundant as retired, one it closes as replaced and one it leaves alone.
func threeWaivers() model.Waivers {
	out := model.Waivers{Format: project.WaiversFormat}
	for i, rule := range []string{"std.errors.2", "std.errors.3", "std.errors.4"} {
		out.Waivers = append(out.Waivers, model.Waiver{ID: "w-" + string(rune('1'+i)), Rule: rule, Path: "internal/legacy", Reason: "Old code.",
			Kind: model.WaiverKinds()[0], Owner: "team-a", Expiry: "2027-01-01", Created: model.Stamp{By: "gragas waive", On: "2026-11-01"}, State: model.WaiverActive})
	}
	return out
}

// upMoved is a project on 1.0.0 whose source lists movedRelease as 1.2.0, with
// waivers as its waivers file.
func upMoved(t *testing.T, waivers string) upProject {
	t.Helper()
	return upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", files: map[string]string{upWaivers: waivers},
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

// waiversText is w as gragas writes the waivers file.
func waiversText(t *testing.T, w model.Waivers) string {
	t.Helper()
	b, err := project.RenderWaivers(w)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// offForm is w with an empty ticket written out, which reads the same and is
// not how gragas writes the file.
func offForm(t *testing.T, w model.Waivers) string {
	t.Helper()
	text := waiversText(t, w)
	out := strings.ReplaceAll(text, `"state":"active"}`, `"state":"active","ticket":""}`)
	if out == text {
		t.Fatal("no waiver was given a ticket")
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

// TestAnUpgradeWritesTheMoveAndItsYes: the yes writes the waivers, those of a
// retired and of a replaced rule closed with the record kept, the state file, the pin and the lock at the
// release moved to, and one line of the project's history; and a second
// upgrade has nothing to do.
//
// Risk: a pin at one release and a lock at another, or a move with no record.
func TestAnUpgradeWritesTheMoveAndItsYes(t *testing.T) {
	t.Parallel()
	u := upMoved(t, waiversText(t, threeWaivers()))
	w := upWorld(t, u)
	ch := planned(t, w, u)
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Done || out.Nothing {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	got, to := upFiles(w), movedRelease(t)
	sum := porttest.TreeSum(to)
	if want := upPin("1.2.0"); got[pinFile] != want {
		t.Errorf("the pin is\n%s\nwant\n%s", got[pinFile], want)
	}
	if want := upLockOf("1.2.0", sum, to); got[upLock] != want {
		t.Errorf("the lock is\n%s\nwant\n%s", got[upLock], want)
	}
	want := threeWaivers()
	want.Waivers[0].State = model.WaiverClosed
	want.Waivers[0].Closed = &model.WaiverClosing{By: testWho, On: "2026-11-22", Why: model.ClosedRedundant}
	want.Waivers[1].State = model.WaiverClosed
	want.Waivers[1].Closed = &model.WaiverClosing{By: testWho, On: "2026-11-22", Why: model.ClosedRedundant}
	if s := waiversText(t, want); got[upWaivers] != s {
		t.Errorf("the waivers are\n%s\nwant\n%s", got[upWaivers], s)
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

// TestAnUpgradeWritesOnlyWhatTheMoveChanges: a waivers file no waiver of which
// moves is left as it is, even one gragas would write otherwise, a pin that names the
// release already stays, and a state file git tracks is not written.
//
// Risk: an upgrade that rewrites a person's file for nothing.
func TestAnUpgradeWritesOnlyWhatTheMoveChanges(t *testing.T) {
	t.Parallel()
	stays := threeWaivers()
	stays.Waivers = stays.Waivers[2:]
	other := offForm(t, stays)
	tracked := `{"format":2,"withdrawn":[]}` + "\n"
	u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.2.0", lock: "1.0.0", files: map[string]string{upWaivers: other, upState: tracked},
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedRepo(upRepo, porttest.Repo{Index: map[string]string{upState: tracked}})
		}}
	w := upWorld(t, u)
	before := upFiles(w)
	if out := planned(t, w, u).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	after := upFiles(w)
	for _, p := range []string{pinFile, upWaivers, upState} {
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
	for _, file := range []string{pinFile, upLock, upWaivers, upState} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			u := upMoved(t, waiversText(t, threeWaivers()))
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
	u := upMoved(t, waiversText(t, threeWaivers()))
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

// TestAnUpgradeWritesNoPinThatIsNotRead: a pin short enough on one line, and
// too long as the upgrade would write it, ends the upgrade refused by its
// bound, with the folder as it was. Risk: a project whose pin no command reads.
func TestAnUpgradeWritesNoPinThatIsNotRead(t *testing.T) {
	t.Parallel()
	tags := []string{`"part:base"`}
	for i := range 4500 {
		tags = append(tags, `"kind:k`+strconv.Itoa(1000+i)+`"`)
	}
	pin := `{"format":1,"rulebooks":[{"name":"fixture-parent","source":"` + upFrom + `","version":"1.0.0"}],"tags":[` + strings.Join(tags, ",") + "]}\n"
	u := upMoved(t, waiversText(t, threeWaivers()))
	u.files[pinFile], u.run = pin, "run-1"
	w := upWorld(t, u)
	was := upFiles(w)
	ch, r, err := upgradeIn(t, w, u)
	if ch != nil || err != nil || r == nil {
		t.Fatalf("got %v, %+v, %v; want a refusal", ch, r, err)
	}
	if r.Word() != model.Refused || !strings.Contains(r.Observed(), pinFile+" cannot be written") || !strings.Contains(r.Observed(), "at most 65536 bytes") {
		t.Errorf("got %s %q; want refused by the pin's bound", r.Word(), r.Observed())
	}
	if now := upFiles(w); !maps.Equal(now, was) {
		t.Errorf("the refused upgrade wrote: %v", now)
	}
}

// TestAnUpgradeRewritesNoWaiversFileOffItsForm: a waivers file the move
// changes a waiver of, in another form than gragas writes, is refused by its
// line. Risk: a whole-file write over lines the move does not own.
func TestAnUpgradeRewritesNoWaiversFileOffItsForm(t *testing.T) {
	t.Parallel()
	_, _, r, err := upgraded(t, upMoved(t, offForm(t, threeWaivers())))
	if err != nil || r == nil || r.Word() != model.Refused || !strings.Contains(r.Observed(), upWaivers+" is not in gragas's own form from line") {
		t.Errorf("got %+v, %v; want %s refused by its line", r, err, upWaivers)
	}
}
