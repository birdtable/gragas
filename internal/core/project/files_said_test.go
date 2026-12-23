package project_test

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARecordsRefusalSaysNoLogin: no refusal of the state file, the waivers,
// the baselines or the held checks says a login in a word it quotes, or in the id it names a row
// by, and a listed name is hidden before the word is escaped. Risk: a
// credential written into a record is printed.
func TestARecordsRefusalSaysNoLogin(t *testing.T) {
	t.Parallel()
	const bad = lockLogin
	state := func(s model.ProjectState) error {
		s.Format = project.StateFormat
		data, err := project.RenderState(s)
		if err != nil {
			t.Fatal(err)
		}
		_, err = project.ParseState("state.json", data)
		return err
	}
	stamp := model.Stamp{By: "alex", On: "2026-01-02"}
	waivers := func(rows ...model.Waiver) error {
		data, err := project.RenderWaivers(model.Waivers{Format: project.WaiversFormat, Waivers: rows})
		if err != nil {
			t.Fatal(err)
		}
		_, err = project.ParseWaivers("waivers.jsonl", data)
		return err
	}
	waiver := model.Waiver{ID: bad, Rule: "r", Path: "a.go", Reason: "why", Kind: model.WaiverKinds()[0], Owner: "alex",
		Expiry: "2026-02-01", Created: stamp, State: model.WaiverStates()[0]}
	baselines := func(rows ...model.Baseline) error {
		data, err := project.RenderBaselines(model.Baselines{Format: project.BaselinesFormat, Baselines: rows})
		if err != nil {
			t.Fatal(err)
		}
		_, err = project.ParseBaselines("baselines.json", data)
		return err
	}
	held := func(file string) error {
		_, err := project.ParseHeldChecks("checks.json", []byte(`{"checks":[{"command":"c","rule":"a.b.1","wired":{"file":"`+file+`"}}],"format":1}`+"\n"))
		return err
	}
	base := model.Baseline{ID: bad, Rule: "r", Tool: "lint-a", Count: 1, Owner: "alex", ZeroBy: "2026-02-01", Created: stamp, Counted: stamp}
	with := func(w model.Waiver, plant func(*model.Waiver)) model.Waiver {
		plant(&w)
		return w
	}
	due := base
	due.ZeroBy = bad
	for name, err := range map[string]error{
		"a step":              state(model.ProjectState{Tools: []model.StateTool{{Name: bad, Version: "1", Step: bad}}}),
		"a release twice":     state(model.ProjectState{Withdrawn: []model.WithdrawnList{{Source: "s", Read: "2026-01-02", Releases: []string{bad, bad}}}}),
		"a day read":          state(model.ProjectState{Withdrawn: []model.WithdrawnList{{Source: "s", Read: bad}}}),
		"a waiver's path":     waivers(with(waiver, func(w *model.Waiver) { w.Path = bad })),
		"a waiver's kind":     waivers(with(waiver, func(w *model.Waiver) { w.Kind = model.WaiverKind(bad) })),
		"a waiver twice":      waivers(waiver, waiver),
		"a baseline's day":    baselines(due),
		"a held check's file": held("zq@example.com/x"),
		"a baseline twice":    baselines(base, base),
	} {
		if err == nil || strings.Contains(err.Error(), "bob:zq") || strings.Contains(err.Error(), "zq@") {
			t.Errorf("%s: %v", name, err)
		}
	}
	err := state(model.ProjectState{Tools: []model.StateTool{{Name: "a", Version: "1", Step: "x\tzorbquux"}}})
	fe, ok := errors.AsType[*project.FileError](err)
	if !ok {
		t.Fatalf("a name behind an escape: %v", err)
	}
	fe.Mask(func(s string) string { return strings.ReplaceAll(s, "x\tzorbquux", "<name>") })
	if strings.Contains(fe.Msg, "zorbquux") || !strings.Contains(fe.Msg, "<name>") {
		t.Errorf("a name behind an escape: %q", fe.Msg)
	}
}

// TestAProjectFilesSyntaxRefusalHidesALogin: a key a file writes twice is
// hidden where it may hold a login, and masked by the list's mask as it was
// read. Planted failure: the reader's finished sentence kept as the refusal.
func TestAProjectFilesSyntaxRefusalHidesALogin(t *testing.T) {
	t.Parallel()
	twice := func(key string) *project.FileError {
		_, err := project.ParseRulebookIndex("rulebooks.yaml", []byte(`"`+key+`": 1`+"\n"+`"`+key+`": 2`+"\n"))
		fe, ok := errors.AsType[*project.FileError](err)
		if !ok {
			t.Fatalf("%v", err)
		}
		return fe
	}
	if got := twice(lockLogin).Error(); strings.Contains(got, "bob:zq") || strings.Contains(got, "zq@") {
		t.Errorf("a login: %s", got)
	}
	key, err := os.ReadFile("testdata/key-with-escape.txt")
	if err != nil {
		t.Fatal(err)
	}
	fe := twice(strings.TrimSpace(string(key)))
	fe.Mask(func(w string) string {
		if w == "x\tzorbquux" {
			return "<name>"
		}
		return w
	})
	if got := fe.Error(); strings.Contains(got, "zorbquux") || !strings.Contains(got, "the key <name> is written again") {
		t.Errorf("a listed name: %s", got)
	}
}

// TestAProjectFilesSyntaxRefusalMasksWhateverItNames: an anchor, an alias and
// a key that is a number are masked as a key is, and a login written as an
// anchor is not said. Planted failure: a word given to the refusal as a plain
// string.
func TestAProjectFilesSyntaxRefusalMasksWhateverItNames(t *testing.T) {
	t.Parallel()
	mask := strings.NewReplacer("zorbquux", "<name>", "4711", "<name>").Replace
	for name, c := range map[string]struct{ data, says string }{
		"an anchor":             {"a: &zorbquux 1\n", "the anchor &<name> lets"},
		"an alias of no anchor": {"a: *zorbquux\n", "what is wrong is not shown, since a word of it may be private"},
		"a number as a key":     {"4711: 1\n", "a mapping key must be a string, got <name>"},
		"a login as an anchor":  {"a: &bob:zq@example.com/x 1\n", "the anchor &bob lets"},
	} {
		_, err := project.ParseRulebookIndex("rulebooks.yaml", []byte(c.data))
		fe, ok := errors.AsType[*project.FileError](err)
		if !ok {
			t.Fatalf("%s: %v", name, err)
		}
		fe.Mask(mask)
		if got := fe.Error(); !strings.Contains(got, c.says) || strings.Contains(got, "zq") {
			t.Errorf("%s: %s; want %q", name, got, c.says)
		}
	}
}

// TestAProjectFilesSyntaxRefusalIsMaskedByAListOfWholeWords: a list whose line
// holds from a word's start to its end finds the word in the parser's own text,
// and with no word of the list in it that text is said. Risk: such a list finds
// a name only where it stands alone.
func TestAProjectFilesSyntaxRefusalIsMaskedByAListOfWholeWords(t *testing.T) {
	t.Parallel()
	listed := regexp.MustCompile("(?i)^zorbquux$")
	mask := func(s string) string { return listed.ReplaceAllString(s, "<name>") }
	for data, want := range map[string]string{
		"a: *zorbquux\n": "what is wrong is not shown, since a word of it may be private",
		"a: *quuxzorb\n": "unknown anchor 'quuxzorb' referenced",
	} {
		_, err := project.ParseRulebookIndex("rulebooks.yaml", []byte(data))
		fe, ok := errors.AsType[*project.FileError](err)
		if !ok {
			t.Fatalf("%q: %v", data, err)
		}
		fe.Mask(mask)
		if got := fe.Error(); !strings.Contains(got, want) || strings.Contains(got, "zorbquux") {
			t.Errorf("%q: %s; want %q", data, got, want)
		}
	}
}
