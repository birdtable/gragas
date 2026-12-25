package coreapi_test

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// overTheCut is a line whose last word, madeUpName, goes over the cut of a
// quoted line.
const overTheCut = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa " + madeUpName + "\n"

// answerUnder is rep, of the release at version, as list lets it be said.
func answerUnder(t *testing.T, rep coreapi.PresetReport, version, list string) (coreapi.PresetReport, string) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", list)
	out, version, err := coreapi.MaskPreset(w.Ports().Owned, "/names", rep, version)
	if err != nil {
		t.Fatal(err)
	}
	return out, version
}

// firstsUnder is what is said of each file of rep under list, by its path.
func firstsUnder(t *testing.T, rep coreapi.PresetReport, version, list string) map[string]string {
	t.Helper()
	out, _ := answerUnder(t, rep, version, list)
	firsts := map[string]string{}
	for _, f := range out.Files {
		firsts[f.Path] = f.First
	}
	return firsts
}

// TestWhereAPresetDiffersHidesAListedName: the line a file holds and the one the
// book makes are masked before they are cut and escaped, whichever of the two is
// missing, and a list that holds neither changes nothing.
//
// Risk: the half of a private name that is before a cut, or a name an escape has
// joined to another letter, on a check's screen and in its document. Planted: the
// line cut and then masked, escaped and then masked, and one of the two not
// masked.
func TestWhereAPresetDiffersHidesAListedName(t *testing.T) {
	t.Parallel()
	of := func(have, made string) coreapi.PresetReport {
		w, root, p := presetPluginWorld(t, true)
		p.Facts.Build.Mark = false
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: made, Role: plugin.RoleBuilt}}}, nil
		}
		if err := w.Ports().Writer.Replace(root, pluginPresetFile, []byte(have)); err != nil {
			t.Fatal(err)
		}
		rep, err := coreapi.PresetCheck(t.Context(), w.Ports(), root)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	const escaped = "b \u202e" + madeUpName + "\n"
	cut := strings.Repeat("a", 52) + " <name>"
	for name, c := range map[string]struct{ have, made, want string }{
		"a line changed":      {overTheCut, escaped, `line 1 holds "` + cut + `\n", the book makes "b <name>\n"`},
		"a line changed, too": {escaped, overTheCut, `line 1 holds "b <name>\n", the book makes "` + cut + `\n"`},
		"a line too many":     {"one\n" + escaped, "one\n", `line 2 is not one the book makes: it holds "b <name>\n"`},
		"a line missing":      {"one\n", "one\n" + overTheCut, `line 2 is missing: the book makes "` + cut + `\n"`},
	} {
		rep := of(c.have, c.made)
		if got := firstsUnder(t, rep, "", hashOf(madeUpName))[pluginPresetFile]; got != c.want {
			t.Errorf("%s: %s\nwant %s", name, got, c.want)
		}
		if got, _ := answerUnder(t, rep, "", otherHash()); !reflect.DeepEqual(got.Files, rep.Files) {
			t.Errorf("%s: a list with none of its words says %+v, want %+v", name, got.Files, rep.Files)
		}
	}
	quoted := of("owner: '"+madeUpName+"'\n", "owner="+madeUpName+"\n")
	if got := firstsUnder(t, quoted, "", "^"+madeUpName+"$\n")[pluginPresetFile]; got != `line 1 holds "owner: '<name>'\n", the book makes "owner=<name>\n"` {
		t.Errorf("a name in quote marks and one by a = are said as %s", got)
	}
}

// TestPresetsAnswerHidesAListedNameInEachField: a path is said part by part, a
// tool, one the book lists as hand-written, a file that is the project's and a
// note of an upstream list each hide a listed name, and the report the change is
// made from stays as it is.
//
// Risk: one field of the document left as it was made, or the change that writes
// the files given a masked path. Planted: each field not masked, and the masked
// copy written over the report.
func TestPresetsAnswerHidesAListedNameInEachField(t *testing.T) {
	t.Parallel()
	const hidden = "presets/<name>/standin.conf"
	lint := hashOf("lint a")
	w, root := markedWorld(t, true, "")
	rep, err := coreapi.PresetCheck(t.Context(), w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	rep.HandWritten = []string{"lint-a", "other"}
	before := slices.Clone(rep.Files)
	got, _ := answerUnder(t, rep, "", lint)
	want := []coreapi.PresetFileState{{Path: hidden, Tool: "<name>", State: coreapi.PresetDiffers, First: "it is not there"}}
	if !slices.Equal(got.Files, want) || got.Compared != 1 || !slices.Equal(got.HandWritten, []string{"<name>", "other"}) {
		t.Errorf("the answer is %+v, want %+v and one hand-written tool hidden", got, want)
	}
	if !slices.Equal(rep.Files, before) || rep.HandWritten[0] != "lint-a" {
		t.Errorf("the report of the change is now %+v", rep)
	}

	w, root = markedWorld(t, false, "mine\n")
	rep, err = coreapi.PresetCheck(t.Context(), w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := answerUnder(t, rep, "", lint); !slices.Equal(got.Owned, []string{hidden}) || rep.Owned[0] != pluginPresetFile {
		t.Errorf("the project's files are %q, and %q in the report; want %q hidden in the first alone", got.Owned, rep.Owned, hidden)
	}

	w, root, reads := upstreamWorld(t, map[string]string{listFile: `{"version":2,"tool":"lint-a","tool_version":"1.0.0","sets":[],"observed":["alpha"]}`}, full()...)
	var lists coreapi.PresetReport
	if err := coreapi.ReadUpstreamLists(t.Context(), w.Ports(), root, reads, "", &lists); err != nil {
		t.Fatal(err)
	}
	if got, _ := answerUnder(t, lists, "", lint); len(got.Files) != 1 || got.Files[0].Path != "book/upstream/<name>" || !strings.HasPrefix(got.Files[0].First, "line 1 holds ") || strings.Contains(got.Files[0].First, "lint-a") {
		t.Errorf("the list's file is %+v, want its path and its first line with the tool hidden", got.Files)
	}
	w.SeedTool("lint-a", model.Found{Path: "/tools/lint-a", Version: "0.1.0"})
	lists = coreapi.PresetReport{}
	if err := coreapi.ReadUpstreamLists(t.Context(), w.Ports(), root, reads, "", &lists); err != nil {
		t.Fatal(err)
	}
	if got, _ := answerUnder(t, lists, "", lint); len(got.Notes) != 1 || got.Notes[0] != "book/upstream/<name>: not read, so kept as it is: <name> is not ready on this machine: a tool or a sandbox level the step needs is missing here: <name> is not here at a version inside >=1.0.0" || strings.Contains(got.Notes[0], "lint-a") || !strings.Contains(lists.Notes[0], "lint-a") {
		t.Errorf("the notes are %q, and %q in the report", got.Notes, lists.Notes)
	}
}

// TestPresetsAnswerInAProjectHidesAListedName: a placed file that differs from
// its release's, and one the release places no more, are said as a rulebook's
// are, with the release's version said as a word of its own.
// Risk and planted failure: as there, and a sentence masked as one, which leaves
// nothing of it.
func TestPresetsAnswerInAProjectHidesAListedName(t *testing.T) {
	t.Parallel()
	const dropped = ".gragas/presets/" + madeUpName + "/a.conf"
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": "b " + madeUpName + "\n"}}
	held := `"path":"` + placedAt + `"}`
	lock := strings.Replace(presetHolds(t, u, placedText), held, held+`,{"digest":"`+digest.Prefixed([]byte("old\n"))+`","path":"`+dropped+`"}`, 1)
	u.files = map[string]string{upLock: lock, placedAt: overTheCut}
	u.spoil = mergesOwn()
	to := u.release(t, "1.0.0")
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		joins(w, rootOf(t, w))
		approvesShipped(w, to)
	}
	_, _, check, _ := presetIn(t, u)
	rep, err := check()
	if err != nil {
		t.Fatal(err)
	}
	const gone = " places it no more and it is not there, so gragas preset --apply takes it out of the lock"
	line := `line 1 holds "` + strings.Repeat("a", 52)
	for list, want := range map[string]map[string]string{
		hashOf(madeUpName): {placedAt: line + ` <name>\n", release 1.0.0 has "b <name>\n"`, ".gragas/presets/<name>/a.conf": "release 1.0.0" + gone},
		hashOf("1 0 0"):    {placedAt: line + ` zorbquu"…, release <name> has "b ` + madeUpName + `\n"`, dropped: "release <name>" + gone},
	} {
		if got := firstsUnder(t, rep, "1.0.0", list); !maps.Equal(got, want) {
			t.Errorf("the files are said as\n%q, want\n%q", got, want)
		}
	}
	if _, version := answerUnder(t, rep, "1.0.0", hashOf("1 0 0")); version != "<name>" {
		t.Errorf("the version is said as %q", version)
	}
}

// TestPresetsAnswerIsNotGivenUnderAListThatCannotBeRead: a list with a line that
// is no pattern, and one whose read fails, give no answer and are not ready.
// Risk: an answer as it was made where nothing could be hidden. Planted: the
// report given back beside the error, and the error of the read as it is.
func TestPresetsAnswerIsNotGivenUnderAListThatCannotBeRead(t *testing.T) {
	t.Parallel()
	w, root := markedWorld(t, true, "")
	rep, err := coreapi.PresetCheck(t.Context(), w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	w.SeedOutside("/names", "(\n")
	owned := w.Ports().Owned
	for name, of := range map[string]port.Owned{"a line that is no pattern": owned, "a read that fails": failingOwned{owned}} {
		got, version, err := coreapi.MaskPreset(of, "/names", rep, "1.0.0")
		if !reflect.DeepEqual(got, coreapi.PresetReport{}) || version != "" || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(coreapi.Reason(err), "the names file") {
			t.Errorf("%s: %+v, %q, %v; want no answer, and not ready for the list", name, got, version, err)
		}
	}
}
