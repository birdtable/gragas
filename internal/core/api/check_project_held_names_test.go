package coreapi_test

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// madeUpName is on no list but the one each test here seeds, by its hash.
const madeUpName = "zorbquux"

func madeUpHash() string { return digest.Hex([]byte(madeUpName)) + "\n" }

// heldWords is a checks file whose command, file and name each hold the name
// right after a character a screen does not show, one whose command holds a
// backslash, and one whose rule is the name and no rule of the book.
func heldWords(rule string) string {
	entry := func(command, file, name string) string {
		return `{"rule":"` + rule + `","command":"` + command + `","wired":{"file":"` + file + `","name":"` + name + `"}}`
	}
	const hidden = `\u202e` + madeUpName
	return jsonLine(`{"format":1,"checks":[` + strings.Join([]string{
		entry("make "+hidden, ".husky/pre-commit", ""),
		entry("make errors", hidden+"/.husky/pre-commit", ""),
		entry("make errors", "lefthook.yml", hidden),
		entry(`make a\\b`, ".husky/pre-commit", ""),
		`{"rule":"` + hidden + `","command":"make x","wired":{"file":".husky/pre-commit"}}`,
	}, ",") + `]}`)
}

// hidesTheWords holds rows to a listed name hidden, the character before it
// escaped, and a backslash written once.
func hidesTheWords(t *testing.T, where string, want int, rows []model.HeldRow) {
	t.Helper()
	said := ""
	for _, r := range rows {
		said += r.Rule + "\n" + r.Command + "\n" + r.File + "\n" + r.Name + "\n" + r.Why + "\n"
	}
	if len(rows) != want || strings.Contains(said, madeUpName) || strings.Contains(said, "\u202e") {
		t.Errorf("%s: rows = %q", where, said)
		return
	}
	if rows[3].Command != `make a\b` {
		t.Errorf("%s: command = %q, want its one backslash", where, rows[3].Command)
	}
}

// TestAReasonIsNotToldOfARowWhoseFileHoldsAListedName: the reason names no
// file, so the row's file alone is what hides it. Planted failure: the reason
// is asked without the entry's file.
func TestAReasonIsNotToldOfARowWhoseFileHoldsAListedName(t *testing.T) {
	t.Parallel()
	entry := `{"format":1,"checks":[{"rule":"go.errors.9","command":"make x","wired":{"file":"` + madeUpName + `/.husky/pre-commit"}}]}`
	w, l := projectOf(t, goRules(rule("go.errors.2", "active", "vet", "unread")), map[string]string{checksFile: jsonLine(entry)}, "go")
	w.SeedOutside("/names", madeUpHash())
	names := coreapi.ProjectNames{Checks: checksFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the checks file was refused: %v", err)
	}
	a := asked()
	a.Files = names
	got, err := checkIn(t, w, l, a)
	if err != nil || len(got.ProjectChecks) != 1 {
		t.Fatalf("check = %+v, %v; want the one row", got.ProjectChecks, err)
	}
	const notShown = "the reason is not shown, since it would repeat a name of the names list or a login"
	if why := got.ProjectChecks[0].Why; why != notShown {
		t.Errorf("why = %q, want it not shown", why)
	}
}

// TestAnOwnCheckRowShowsNoWordThatMayHoldALogin: a row's command, file and
// name are each told by their place alone where they may hold a login. Risk: a
// row shows in clear the login its reason is hidden for. Planted failure: one
// of the three shown as it was read.
func TestAnOwnCheckRowShowsNoWordThatMayHoldALogin(t *testing.T) {
	t.Parallel()
	const login, notShown = "madeupsecret", "(not shown: it may hold a login)"
	entry := func(command, file, name string) string {
		return `{"rule":"go.errors.2","command":"` + command + `","wired":{"file":"` + file + `","name":"` + name + `"}}`
	}
	doc := jsonLine(`{"format":1,"checks":[` + strings.Join([]string{
		entry("make --token="+login, "lefthook.yml", "errors"),
		entry("make errors", "--token="+login+"/lefthook.yml", "errors"),
		entry("make errors", "lefthook.yml", "--token="+login),
		`{"rule":"--token=` + login + `","command":"make errors","wired":{"file":"lefthook.yml","name":"errors"}}`,
	}, ",") + `]}`)
	w, l := projectOf(t, goRules(rule("go.errors.2", "active", "vet", "unread")), map[string]string{checksFile: doc, "lefthook.yml": "{}\n"}, "go")
	names := coreapi.ProjectNames{Checks: checksFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the checks file was refused: %v", err)
	}
	a := asked()
	a.Files = names
	got, err := checkIn(t, w, l, a)
	if err != nil || len(got.ProjectChecks) != 4 {
		t.Fatalf("check = %+v, %v; want the four rows", got.ProjectChecks, err)
	}
	for i, r := range got.ProjectChecks {
		if said := r.Rule + r.Command + r.File + r.Name + r.Why; strings.Contains(said, login) {
			t.Errorf("row %d = %+v, want no login", i, r)
		}
		if word := []string{r.Command, r.File, r.Name, r.Rule}[i]; word != notShown {
			t.Errorf("row %d word = %q, want %q", i, word, notShown)
		}
	}
	if said := fmt.Sprint(got.Findings, got.NotChecked); strings.Contains(said, login) {
		t.Errorf("findings and not checked = %s, want no login", said)
	}
}

// TestCheckHidesAListedNameOfTheChecksFile: what check says of an entry, in a
// row and in a finding, holds no name of the list. Risk: the checks file puts a
// listed name in the report behind a character that joins it to its escape.
func TestCheckHidesAListedNameOfTheChecksFile(t *testing.T) {
	t.Parallel()
	files := map[string]string{checksFile: heldWords("go.errors.2"), ".husky/pre-commit": "echo\n", "lefthook.yml": "{}\n"}
	w, l := projectOf(t, goRules(rule("go.errors.2", "active", "vet", "unread")), files, "go")
	w.SeedOutside("/names", madeUpHash())
	names := coreapi.ProjectNames{Checks: checksFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the checks file was refused: %v", err)
	}
	a := asked()
	a.Files = names
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	hidesTheWords(t, "check", 5, got.ProjectChecks)
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, madeUpName) || strings.Contains(f.Msg, "\u202e") {
			t.Errorf("finding = %q", f.Msg)
		}
	}
}

// TestStatusAndExplainHideAListedNameOfTheChecksFile: and so with the rows
// status and explain say. With a list that cannot be read both end. Planted failure: one of them is handed no
// list.
func TestStatusAndExplainHideAListedNameOfTheChecksFile(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, map[string]string{checksFile: heldWords(untooled), ".husky/pre-commit": "echo\n", "lefthook.yml": "{}\n"})
	e.SeedOutside("/names", madeUpHash())
	e.ask.Files.Checks, e.ask.NamesFile = checksFile, "/names"

	got, err := e.explain(t, "", untooled)
	if err != nil || got.Says == nil {
		t.Fatalf("explain of the rule = %+v, %v", got, err)
	}
	hidesTheWords(t, "explain", 4, got.Says.ProjectChecks)

	status := func() (model.ProjectStatus, error) {
		return coreapi.StatusAt(t.Context(), e.Ports(), path.Join(string(e.root)), ".gragas/pin.json",
			coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Readers: e.ask.Readers, Releases: e.ask.Releases, Contracts: e.Ports().Schema, NamesFile: "/names"})
	}
	said, err := status()
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	hidesTheWords(t, "status", 5, said.ProjectChecks)

	e.SeedOutside("/names", "re:(\n")
	if got, err = e.explain(t, "", untooled); !errors.Is(err, coreapi.ErrNotReady) || got.Says != nil || strings.Contains(err.Error(), madeUpName) {
		t.Fatalf("with a list that cannot be read, explain = %+v, %v, want not ready", got, err)
	}
	if said, err = status(); !errors.Is(err, coreapi.ErrNotReady) || said.ProjectChecks != nil || strings.Contains(err.Error(), madeUpName) {
		t.Fatalf("with a list that cannot be read, status = %+v, %v, want not ready", said, err)
	}
}
