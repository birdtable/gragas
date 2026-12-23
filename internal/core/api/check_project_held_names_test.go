package coreapi_test

import (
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
// status and explain say. Planted failure: one of them is handed no list.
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

	statusRows := func() []model.HeldRow {
		t.Helper()
		status, err := coreapi.StatusAt(t.Context(), e.Ports(), path.Join(string(e.root)), ".gragas/pin.json",
			coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Releases: e.ask.Releases, Contracts: e.Ports().Schema, NamesFile: "/names"})
		if err != nil {
			t.Fatalf("status: %v", err)
		}
		return status.ProjectChecks
	}
	hidesTheWords(t, "status", 5, statusRows())

	e.SeedOutside("/names", "re:(\n")
	got, err = e.explain(t, "", untooled)
	if err != nil || got.Says == nil || len(got.Says.ProjectChecks) != 4 {
		t.Fatalf("with a list that cannot be read, explain = %+v, %v", got, err)
	}
	unread := statusRows()
	if len(unread) != 5 {
		t.Fatalf("with a list that cannot be read, status rows = %q", unread)
	}
	for _, r := range append(unread, got.Says.ProjectChecks...) {
		if said := r.Rule + r.Command + r.File + r.Name + r.Why; strings.Contains(said, madeUpName) {
			t.Errorf("with a list that cannot be read, row = %q", said)
		}
	}
}
