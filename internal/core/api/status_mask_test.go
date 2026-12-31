package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// behindEscape is the made-up name after a character that a line shows escaped, so
// that once escaped the name is no word of its own.
const behindEscape = "\u202e" + madeUpName

// unreadTip is a Medium whose source gives no withdrawn list but err.
type unreadTip struct {
	port.Medium
	err error
}

func (m unreadTip) Withdrawn(context.Context, string) (model.TipFile, error) {
	return model.TipFile{}, m.err
}

// statusCase is an explainWorld for status: its state file, the withdrawn list
// at its source's tip or the error the source gives, the names list, "" for none,
// and the open rules of its holds file, nil for no such file.
type statusCase struct {
	extra map[string]string
	state string
	tip   string
	err   error
	names string
	open  []model.OpenRuleRecord
}

// status is what status says of c, its state file this machine's own.
func (c statusCase) status(t *testing.T) (model.ProjectStatus, error) {
	t.Helper()
	files := map[string]string{stateFile: c.state}
	maps.Copy(files, c.extra)
	e := explainWorld(t, files)
	_, _ = e.explain(t, "", untooled) // fetches the release, where the pin is not refused
	e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	e.CommitTip(explainSource, release.WithdrawnPath, c.tip)
	e.SeedRepo(e.root, porttest.Repo{Index: map[string]string{}}) // git does not track the state file
	p := e.Ports()
	if c.err != nil {
		p.Medium = unreadTip{p.Medium, c.err}
	}
	ask := coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Releases: e.ask.Releases, Contracts: p.Schema, WithdrawnDays: 7,
		OpenHistory: func() (port.History, error) { return p.History, nil }}
	ask.Files.State = stateFile
	if c.open != nil {
		ask.Files.Holds = holdsFile
		e.holds(t, c.open)
	}
	if c.names != "" {
		e.SeedOutside("/names", c.names)
		ask.NamesFile = "/names"
	}
	return coreapi.StatusAt(t.Context(), p, string(e.root), ".gragas/pin.json", ask)
}

// stateHeld is a state file with a tool, whose list for the pin's source was
// read long ago and names the archive successor.
func stateHeld(tool, successor string) string {
	return jsonLine("format: 2\nwithdrawn:\n  - source: " + explainSource + "\n    read: \"2026-11-01\"\n    archived: {successor: \"" + successor +
		"\", date: \"2026-11-10\"}\ntools:\n  - {name: \"" + tool + "\", version: \"1.0.0\", tested: false, step: tools-file}\n")
}

const (
	nextBook    = "https://example.com/next.git"
	listRefused = "withdrawn: not checked on this machine: the withdrawn list was refused: " + release.WithdrawnPath
	listUnread  = "withdrawn: not checked on this machine: the withdrawn list could not be read"
)

// TestStatusHidesAListedName: status in a project says a tool of the state
// file, the pin's words, its warnings and why the withdrawn list was refused
// without the listed name they hold, also where the name follows a character
// the reason shows escaped, or lies where the reason is cut.
//
// Risk: a private name is printed, and stands in the document under --json.
// Planted: StatusAt answers with the fields as they were read, or the refusal
// is masked only once its words are quoted.
func TestStatusHidesAListedName(t *testing.T) {
	t.Parallel()
	cut := strings.Repeat("a", 74) + " " + madeUpName // the cut leaves the name's first letters
	for name, c := range map[string]struct {
		statusCase
		hidden, want string
	}{
		"a tool of the state file": {statusCase{state: stateHeld(madeUpName, nextBook), tip: archivedTip(nextBook), names: madeUpHash()}, madeUpName, `"name":"` + format.MaskedName + `"`},
		"the archive it keeps":     {statusCase{state: stateHeld("t", behindEscape), tip: tipList(), names: madeUpHash()}, madeUpName, listRefused + ` no longer says the rulebook is archived with the successor \"` + format.MaskedName + `\"`},
		"an archive that is cut":   {statusCase{state: stateHeld("t", cut), tip: tipList(), names: madeUpHash()}, madeUpName[:4], listRefused + " no longer says"},
		"a key twice":              {statusCase{state: stateHeld("t", nextBook), tip: archivedTip(nextBook, strings.Repeat(`,"`+behindEscape+`":1`, 2)), names: madeUpHash()}, madeUpName, "the key " + format.MaskedName + " is written again"},
		"a key of the list":        {statusCase{state: stateHeld("t", nextBook), tip: archivedTip(nextBook, `,"`+behindEscape+`":1`), names: madeUpHash()}, madeUpName, `\"` + format.MaskedName + `\" is no key of the withdrawn list here`},
		"a list of a newer format": {statusCase{state: stateHeld(madeUpName, nextBook), tip: `{"format":2}`, names: madeUpHash()}, madeUpName, listUnread + ": " + release.WithdrawnPath + " is format 2 of the withdrawn list, and this engine reads format 1: not ready"},
		"the pin's rulebook":       {statusCase{state: stateHeld("t", nextBook), tip: archivedTip(nextBook), names: "example\n"}, `"rulebook":"example"`, `"rulebook":"` + format.MaskedName + `"`},
		"the pin's kind":           {statusCase{state: stateHeld("t", nextBook), tip: archivedTip(nextBook), names: "service\n"}, `"kinds":["service"]`, `"kinds":["` + format.MaskedName + `"]`},
		"a warning":                {statusCase{state: stateHeld("t", nextBook), tip: archivedTip(nextBook), names: "0.9.0\n"}, "release 0.9.0", `"message":"release ` + format.MaskedName + " is withdrawn"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := c.status(t)
			if err != nil {
				t.Fatal(err)
			}
			said := answerSaid(t, got)
			if strings.Contains(said, c.hidden) {
				t.Errorf("the listed name is said: %s", said)
			}
			if !strings.Contains(said, c.want) {
				t.Errorf("said %s, want %q", said, c.want)
			}
		})
	}
}

// TestStatusGivesNoReasonItCannotReadBack: under a names list, a withdrawn list
// that was not read is said without its reason where the reason's words came
// ready made, since a name in one of them may be joined to an escape and is then
// not found; with no list the reason is said.
//
// Risk: a private name is printed behind an escaped character. Planted: the
// mask laid on the finished reason; every *release.NotReady said by its Msg.
func TestStatusGivesNoReasonItCannotReadBack(t *testing.T) {
	t.Parallel()
	state := stateHeld("t", nextBook)
	for name, c := range map[string]statusCase{
		"a word in quotes":      {state: state, err: fmt.Errorf("the source says %q", behindEscape)},
		"a word with no quotes": {state: state, err: errors.New("the source says " + strings.Trim(fmt.Sprintf("%q", behindEscape), `"`))},
		"a run with no git":     {state: state, err: &release.NotReady{What: "git", Theirs: "2", Ours: "1", Msg: fmt.Sprintf("release of %q", behindEscape)}},
		"a format of no number": {state: state, err: &release.NotReady{What: "withdrawn list", Theirs: behindEscape, Ours: "1", Msg: fmt.Sprintf("format %q", behindEscape)}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			none, err := c.status(t)
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(none.NotChecked, listUnread) || !strings.Contains(strings.Join(none.NotChecked, "\n"), madeUpName) {
				t.Errorf("with no list, not checked = %q, want the reason", none.NotChecked)
			}
			c.names = madeUpHash()
			got, err := c.status(t)
			if err != nil {
				t.Fatal(err)
			}
			if said := answerSaid(t, got); strings.Contains(said, madeUpName) || !slices.Contains(got.NotChecked, listUnread) {
				t.Errorf("said %s, want the row %q and no listed name", said, listUnread)
			}
		})
	}
}

// TestStatusRefusesWithoutAListedName: what status refuses, it says without the
// listed name, and with a names list that cannot be read it ends not ready, and
// neither the answer nor the error holds a word of the project.
//
// Risk: a private name is printed by the run that ends on it, or what the list
// might hide is shown. Planted: StatusAt hands its error on as it is; the
// list's error left out.
func TestStatusRefusesWithoutAListedName(t *testing.T) {
	t.Parallel()
	state := stateHeld(madeUpName, "x")
	for name, c := range map[string]struct {
		statusCase
		want string
	}{
		"a pin's part":                  {statusCase{extra: pinNaming(t, explainSource, "go", madeUpName), state: state, tip: tipList(), names: madeUpHash()}, format.MaskedName},
		"a list that cannot be read":    {statusCase{state: state, tip: tipList(), names: "re:(\n"}, ""},
		"a part, the list not readable": {statusCase{extra: pinNaming(t, explainSource, "go", madeUpName), state: state, tip: tipList(), names: "re:(\n"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := c.status(t)
			if !errors.Is(err, coreapi.ErrNotReady) || strings.Contains(err.Error(), madeUpName) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want not ready with %q and no listed name", err, c.want)
			}
			if !reflect.DeepEqual(got, model.ProjectStatus{}) {
				t.Errorf("status = %+v, want nothing", got)
			}
		})
	}
}

// TestStatusIsAsReadWithNoNamesList: with no names list, and with one that
// names nothing the project holds, status answers with the words as read.
//
// Risk: the mask changes an answer it has nothing to hide in. Planted: a mask
// of every reason.
func TestStatusIsAsReadWithNoNamesList(t *testing.T) {
	t.Parallel()
	read := func(names string) model.ProjectStatus {
		t.Helper()
		got, err := statusCase{state: stateHeld(madeUpName, behindEscape), tip: tipList(), names: names}.status(t)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	none := read("")
	if want := fmt.Sprintf("with the successor %q of 2026-11-10", behindEscape); !strings.Contains(strings.Join(none.NotChecked, "\n"), want) {
		t.Errorf("with no list, not checked = %q, want %q", none.NotChecked, want)
	}
	if other := read("quuxzorb\n"); !reflect.DeepEqual(other, none) {
		t.Errorf("with a list that names nothing here, %+v, want %+v", other, none)
	}
}

const holdsFile = ".gragas/holds.json"

// holds writes e's holds file with the open rules open, as a check that judged
// the project as it is now leaves it.
func (e *explained) holds(t *testing.T, open []model.OpenRuleRecord) {
	t.Helper()
	e.SeedSchemas("v3/document-holds.schema.json")
	data, err := contract.EncodeHolds(model.HoldsRecord{Format: 1, Rulebook: "example", Version: "0.9.0", Held: 1, Open: open,
		LockDigest: digest.Prefixed([]byte(e.files[".gragas/lock.json"])),
		MadeOver:   []model.JudgedBy{{Path: ".gragas/pin.json", Digest: digest.Prefixed([]byte(e.files[".gragas/pin.json"]))}, {Path: project.ExemptionsFile}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Ports().Writer.Replace(e.root, holdsFile, data); err != nil {
		t.Fatal(err)
	}
}

// TestStatusHidesAListedNameInTheOpenRules: the open rules status reads from the
// holds file are said without the listed name in a rule's id or in its why, with
// the rest of the row and the counts as they are; with no list, and with one that
// names nothing there, they are said as read, a character that does not show
// escaped.
//
// Risk: anyone can write the holds file of a project, so a private name in it is
// printed, and stands in the document under --json. Planted: the holds left out
// of maskedStatus; the rule's id, or its why, left out of maskedHolds.
func TestStatusHidesAListedNameInTheOpenRules(t *testing.T) {
	t.Parallel()
	const named, plain = "go." + madeUpName + ".1", "no tool holds it"
	open := []model.OpenRuleRecord{{Rule: "go.errors.2", Why: "asked of " + behindEscape}, {Rule: named, Why: plain}}
	asRead := []model.StatusOpen{{Rule: "go.errors.2", Why: `asked of \u202e` + madeUpName, Strength: model.Should}, {Rule: named, Why: plain}}
	for name, c := range map[string]struct {
		names string
		want  []model.StatusOpen
	}{
		"the name is listed":     {madeUpHash(), []model.StatusOpen{{Rule: "go.errors.2", Why: format.MaskedName, Strength: model.Should}, {Rule: format.MaskedName, Why: plain}}},
		"no list":                {"", asRead},
		"another name is listed": {"quuxzorb\n", asRead},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := statusCase{state: stateHeld("t", nextBook), tip: archivedTip(nextBook), names: c.names, open: open}.status(t)
			if err != nil {
				t.Fatal(err)
			}
			if got.Holds == nil || got.Holds.Counts == nil {
				t.Fatalf("holds = %+v, want the counts of the file", got.Holds)
			}
			if n := got.Holds.Counts; n.Held != 1 || !slices.Equal(n.Open, c.want) {
				t.Errorf("held %d, open %+v, want 1 and %+v", n.Held, n.Open, c.want)
			}
		})
	}
}
