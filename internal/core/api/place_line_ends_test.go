package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// A placed file of three lines, as a checkout that turns \n to \r\n writes it,
// and that one with a word of a person's in it.
const (
	threeLines  = "one\ntwo\nthree\n"
	checkedOut  = "one\r\ntwo\r\nthree\r\n"
	oneWordMine = "one\r\nmine\r\nthree\r\n"
	wordWouldGo = `and what it holds that would go is "mine"`
)

// TestAPlacedFileCheckedOutWithOtherLineEndsIsNoPersonsChange: init, preset
// and upgrade refuse no file that differs from the one placed in its line ends
// alone, and write nothing over it; check and preset --check do not call it
// changed, and the lock holds the digest of the release's bytes. The same file
// with one word changed is refused by each, naming that line and no other, and
// found by both checks. Risk: every placed file of a checkout with \r\n read
// as a person's, or a person's word lost among the line ends.
func TestAPlacedFileCheckedOutWithOtherLineEndsIsNoPersonsChange(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		have    string
		refused bool
	}{
		"the line ends alone":      {checkedOut, false},
		"and one word of a person": {oneWordMine, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ended := func(t *testing.T, w *porttest.World, root model.Root, out coreapi.Outcome) {
				t.Helper()
				if got, _ := w.File(root, placedAt); got != c.have {
					t.Errorf("%s holds %q, want it left alone", placedAt, got)
				}
				if c.refused {
					if out.Word != model.Refused || out.Refusal == nil || !strings.HasSuffix(out.Refusal.Observed(), wordWouldGo) {
						t.Fatalf("outcome = %+v, want refused with the one line", out)
					}
					return
				}
				if out.Word != model.Done {
					t.Fatalf("outcome = %+v, want done", out)
				}
				if held := lockTools(t, w, root); held[placedAt] != digest.Prefixed([]byte(threeLines)) {
					t.Errorf("the lock holds %v, want the digest of the release's bytes", held)
				}
			}
			t.Run("init", func(t *testing.T) {
				t.Parallel()
				tree := placingRelease(t)
				tree["presets/standin/standin.conf"] = threeLines
				w, _, f := placingWorld(t, tree)
				root := w.Seed("taken", map[string]string{placedAt: c.have})
				hosted(w, root)
				ended(t, w, root, newProjectInit(t, w, root, f, true).Apply(t.Context(), ""))
			})
			t.Run("preset", func(t *testing.T) {
				t.Parallel()
				u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": threeLines}}
				u.files = map[string]string{upLock: presetHolds(t, u, threeLines), placedAt: c.have}
				w, root, check, change := presetIn(t, u)
				rep, err := check()
				if err != nil {
					t.Fatal(err)
				}
				if got := rep.Files[0]; (got.State == coreapi.PresetDiffers) != c.refused || c.refused && !strings.HasPrefix(got.First, `line 2 holds "mine`) {
					t.Errorf("the check says %+v", got)
				}
				ch, err := change()
				if err != nil {
					t.Fatal(err)
				}
				out := ch.Apply(t.Context(), "")
				ended(t, w, root, out)
				if !c.refused && !out.Nothing {
					t.Errorf("outcome = %+v, want nothing to do", out)
				}
			})
			t.Run("upgrade", func(t *testing.T) {
				t.Parallel()
				u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.0.0": threeLines, "1.1.0": "one\ntwo\nthree\nfour\n"}}
				u.spoil = mergesOwn()
				u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
					joins(w, rootOf(t, w))
					approvesShipped(w, u.release(t, "1.1.0"))
				}
				u.files = map[string]string{upLock: presetHolds(t, u, threeLines), placedAt: c.have}
				_, _, r, err := upgraded(t, u)
				if err != nil {
					t.Fatal(err)
				}
				if (r != nil) != c.refused || c.refused && !strings.HasSuffix(r.Observed(), wordWouldGo) {
					t.Errorf("refusal = %+v, want one only for the changed word", r)
				}
			})
			t.Run("check", func(t *testing.T) {
				t.Parallel()
				w, l, a := releaseWorldOf(t, testedIdentity("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n", placedAt: c.have})
				tree := placingRelease(t)
				tree["presets/standin/standin.conf"] = threeLines
				approvesShipped(w.World, tree)
				hosted(w.World, l.Root)
				readStandIns(w.World)
				// the placing release has no parts for a pin to name
				l.Pin.Tags = nil
				heldAs(t, w, &l, &a, "1.0.0", tree)
				l.Records.Lock.Tools = []model.LockFile{{Path: placedAt, Digest: digest.Prefixed([]byte(threeLines))}}
				got, err := checkIn(t, w, l, a)
				if err != nil {
					t.Fatal(err)
				}
				f := ofKind(got, model.GateInstalledFileDiffers)
				if (len(f) == 1 && f[0].File == placedAt) != c.refused || !c.refused && len(f) != 0 {
					t.Errorf("findings = %+v, want one only for the changed word", f)
				}
			})
		})
	}
}

// TestAnInstalledFileWithOtherLineEndsIsAFinding: a package manager writes a
// build's bytes as they are, so the line ends of one count. Risk: the rule for
// a placed file read for every file of the lock.
func TestAnInstalledFileWithOtherLineEndsIsAFinding(t *testing.T) {
	t.Parallel()
	const preset = "presets/lint-a/a.json"
	files := installedFiles("1.0.0")
	files[preset] = strings.ReplaceAll(files[preset], "\n", "\r\n")
	w, l, a := installedWorld(t, true, below(installedAt, files))
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if f := ofKind(got, model.GateInstalledFileDiffers); len(f) != 1 || f[0].File != installedAt+"/"+preset {
		t.Errorf("findings = %+v, want the one file", f)
	}
}

// TestPresetCheckNamesAHeldFileTheReleaseDropped: a placed file the lock holds
// and its release places no more is named by the check, with what --apply does
// to it, and is then as the check said. Risk: a file taken away that the check
// was silent on.
func TestPresetCheckNamesAHeldFileTheReleaseDropped(t *testing.T) {
	t.Parallel()
	const dropped = ".gragas/presets/standin/dropped.conf"
	for name, c := range map[string]struct {
		have, says string
		word       model.Word
	}{
		"as placed": {"old\n", "release 1.0.0 places it no more, so gragas preset --apply takes it away", model.Done},
		"gone":      {"", "release 1.0.0 places it no more and it is not there, so gragas preset --apply takes it out of the lock", model.Done},
		"changed":   {"mine\n", "release 1.0.0 places it no more, and it was changed after it was placed, so gragas preset --apply refuses it", model.Refused},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
			lock := strings.Replace(presetHolds(t, u, placedText), `"tools":[`, `"tools":[{"digest":"`+digest.Prefixed([]byte("old\n"))+`","path":"`+dropped+`"},`, 1)
			u.files = map[string]string{upLock: lock, placedAt: placedText, dropped: c.have}
			w, root, check, change := presetIn(t, u)
			rep, err := check()
			want := coreapi.PresetFileState{Path: dropped, Tool: "standin", State: coreapi.PresetDropped, First: c.says}
			if err != nil || rep.Compared != 2 || !slices.Contains(rep.Files, want) {
				t.Fatalf("the check answers %+v, %v; want %+v in it", rep, err, want)
			}
			ch, err := change()
			if err != nil {
				t.Fatal(err)
			}
			if out := ch.Apply(t.Context(), ""); out.Word != c.word {
				t.Fatalf("outcome = %+v, want %s", out, c.word)
			}
			if _, there := w.File(root, dropped); there != (c.word == model.Refused) {
				t.Errorf("%s is there: %v", dropped, there)
			}
		})
	}
}

// TestPresetCheckAndApplyAgreeOnAFileOfTwoLineEnds: a release's file that
// itself ends its lines both ways, checked out with one of them, differs for
// neither the check nor the change. Risk: a check that names a file the apply
// has nothing to do for, so the finding never goes away.
func TestPresetCheckAndApplyAgreeOnAFileOfTwoLineEnds(t *testing.T) {
	t.Parallel()
	const mixed = "one\r\ntwo\n"
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": mixed}}
	u.files = map[string]string{upLock: presetHolds(t, u, mixed), placedAt: "one\ntwo\n"}
	_, _, check, change := presetIn(t, u)
	rep, err := check()
	if err != nil || len(rep.Files) != 1 || rep.Files[0].State == coreapi.PresetDiffers {
		t.Errorf("the check says %+v, %v; want one file and no difference", rep.Files, err)
	}
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("outcome = %+v, want nothing to do", out)
	}
}

// TestAPresetsYesIsALineOfTheProjectsHistory: preset --apply that writes adds
// one line naming the release and the plan to the history beside the pin, and
// one with nothing to do adds none. Risk: a yes that changed the project and
// that no record holds.
func TestAPresetsYesIsALineOfTheProjectsHistory(t *testing.T) {
	t.Parallel()
	const history = ".gragas/history.jsonl"
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
	u.files = map[string]string{upLock: presetHolds(t, u, "")}
	w, root, _, change := presetIn(t, u)
	run := func() coreapi.Outcome {
		ch, err := change()
		if err != nil {
			t.Fatal(err)
		}
		return ch.Apply(t.Context(), "")
	}
	out := run()
	if out.Word != model.Done || !slices.Equal(out.Changes, []string{placedAt, upLock, history}) {
		t.Fatalf("outcome = %+v, want the file, the lock and the history written, in that order", out)
	}
	line, _ := w.File(root, history)
	for _, want := range []string{`"kind":"preset"`, `"entity":"release:` + "fixture-parent@1.0.0" + `"`, `"who":"` + testWho + `"`, `"plan":"` + string(out.Plan.Digest) + `"`, `"number":1`} {
		if strings.Count(line, "\n") != 1 || !strings.Contains(line, want) {
			t.Errorf("the history holds %q, want one line with %s", line, want)
		}
	}
	if out = run(); out.Word != model.Done || !out.Nothing {
		t.Fatalf("a second preset = %+v, want nothing to do", out)
	}
	if again, _ := w.File(root, history); again != line {
		t.Errorf("a preset with nothing to do wrote the history:\n%s", again)
	}
}

// TestAPresetsYesLiesBesideTheProjectsOwnPin: in a project below the
// repository's root, preset writes its file, its lock and its history line
// below that project's folder. Risk: the yes of one project in the history of
// another, or a write refused as out of scope.
func TestAPresetsYesLiesBesideTheProjectsOwnPin(t *testing.T) {
	t.Parallel()
	const in = "svc/pay"
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
	u.files = map[string]string{
		in + "/" + pinFile: upPin("1.0.0"),
		in + "/" + upLock:  presetHolds(t, u, ""),
	}
	_, _, _, change := presetIn(t, u, in)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{in + "/" + placedAt, in + "/" + upLock, in + "/.gragas/history.jsonl"}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done || !slices.Equal(out.Changes, want) {
		t.Errorf("outcome = %+v, want %v written", out, want)
	}
}
