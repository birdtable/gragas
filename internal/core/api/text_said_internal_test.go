package coreapi

import (
	"errors"
	"fmt"
	"path"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// loginIn is what each string of a result holds: words, a login with no scheme
// before it whose host is a listed name, and a word behind it.
const loginIn = "read a/someone:zq12pw@zorbquux/r now"

// filledWith is a T whose every field a file, a tool or a person can have
// written, at any depth, is text: a plain string or a rule's id. A list holds
// one entry, and a field of a closed set of words stays empty.
func filledWith[T any](text string) T {
	var out T
	fillIn(reflect.ValueOf(&out).Elem(), text)
	return out
}

func fillIn(at reflect.Value, text string) {
	switch {
	case at.Type() == reflect.TypeFor[string]() || at.Type() == reflect.TypeFor[model.RuleID]():
		at.SetString(text)
	case at.Kind() == reflect.Slice:
		at.Set(reflect.MakeSlice(at.Type(), 1, 1))
		fillIn(at.Index(0), text)
	case at.Kind() == reflect.Struct:
		for _, field := range at.Fields() {
			fillIn(field, text)
		}
	}
}

// TestNoFindingNoRowAndNoNoteSaysALogin: what check says of a project, of a
// rulebook and of a rulebook's files holds no login in any string of it, with a
// names list and with none. In a sentence the words beside the login stay, a
// path that holds one is hidden whole, and saying it twice says the same. A line
// to type that holds one is left out whole, and one that holds none is kept.
//
// Risk: a password in a path, a key or an error's text stays in a report, and a
// new field of one is left out.
func TestNoFindingNoRowAndNoNoteSaysALogin(t *testing.T) {
	t.Parallel()
	list, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	for name, names := range map[string]*format.Names{"with no list": nil, "with a list": list} {
		project := filledWith[model.ProjectCheck](loginIn)
		project.Wiring, project.Unmatched, project.Nested = nil, nil, nil
		if names != nil {
			project.Names = names
		}
		const typed = "gragas plugin list"
		project.NotChecked = append(project.NotChecked, model.NotChecked{Msg: "clean", Next: typed})
		project.Own[0].Value = `{"` + loginIn + `":["` + loginIn + `",1]}`
		book := filledWith[model.RulebookCheck](loginIn)
		book.Base = ""
		var report BookReport
		report.Findings, report.Notices = book.Validation.Findings, book.Validation.Notices
		// the words of a load's findings are hidden as the book loads
		masked(names, &report)
		book.Validation.Findings = report.Findings
		maskBook(names, &book)
		again := book
		maskBook(names, &again)
		saidProject := MaskedProject(project)
		if twice := MaskedProject(saidProject); !reflect.DeepEqual(twice, saidProject) || !reflect.DeepEqual(again, book) {
			t.Errorf("%s: said twice it is\n%+v\n%+v\nand once\n%+v\n%+v", name, twice, again, saidProject, book)
		}
		saidProject.Names = nil
		for what, said := range map[string]any{"a project": saidProject, "a rulebook": book, "a load": report} {
			text := fmt.Sprintf("%+v", said)
			if strings.Contains(text, "zq12pw") || strings.Contains(text, "someone") {
				t.Errorf("%s: %s says the login:\n%s", name, what, text)
			}
		}
		const kept = "read " + loginNotShown + " now"
		if f := saidProject.Findings[0]; f.Msg != kept || f.Fix != kept || f.Entity != kept || f.File != loginNotShown || saidProject.NotChecked[0].Msg != kept {
			t.Errorf("%s: a finding is said %+v and a row %+v", name, f, saidProject.NotChecked[0])
		}
		if rows := saidProject.NotChecked; rows[0].Next != "" || rows[1].Next != typed {
			t.Errorf("%s: the lines to type are said %q and %q, want none and %q", name, rows[0].Next, rows[1].Next, typed)
		}
		if got, want := saidProject.Own[0].Value, `{"`+kept+`":["`+kept+`",1]}`; got != want {
			t.Errorf("%s: a value is said %s, want %s", name, got, want)
		}
		if project.Findings[0].Msg != loginIn || project.Own[0].Msg != loginIn || project.NotChecked[0].Next != loginIn {
			t.Errorf("%s: the run's own result changed: %+v", name, project)
		}
	}
}

// TestALoginIsHiddenBeforeALineIsCut: the first line two files differ at, cut to
// a short quote, says no login that stands where the cut is.
func TestALoginIsHiddenBeforeALineIsCut(t *testing.T) {
	t.Parallel()
	for _, pad := range []int{0, 20, 40, 50, 60, 70, 80, 100, 120} {
		have := "a " + strings.Repeat("x", pad) + " = someone:zq12pw" + strings.Repeat("z", 40) + "@host.example/r\n"
		if got := firstDifferenceAt([]byte(have), []byte("b\n"), "the preset has", asIs); strings.Contains(got, "zq12") {
			t.Errorf("%d signs before it: %s", pad, got)
		}
	}
}

// TestAWordOfAFileIsSaidWithoutItsLogin: each way check says a word of a file
// hides the login in it, one with a control sign in its password too, and before
// the names of the list, since a listed name may hold the sign behind a password.
//
// Risk: a login in a word that is escaped into a line.
func TestAWordOfAFileIsSaidWithoutItsLogin(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("pw@zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	for how, say := range map[string]func(*format.Names, string) string{
		"a cited id":       func(n *format.Names, s string) string { return citedAsk{names: n}.shown(s) },
		"an agent file":    func(n *format.Names, s string) string { return agentSay{names: n}.shown(s) },
		"a rendering":      func(n *format.Names, s string) string { return renderingAsk{names: n}.shown(s) },
		"a held check":     heldShown,
		"a row":            func(n *format.Names, s string) string { return maskedShown(n)(s) },
		"any other string": textSaid,
	} {
		for what, text := range map[string]string{"a control sign": "someone:zq12\x01pw@host.example", "a listed name": "someone:zq12pw@zorbquux"} {
			if got := say(names, text); strings.Contains(got, "zq12") {
				t.Errorf("%s, %s: %s", how, what, got)
			}
		}
	}
}

// noFolder is a tree that opens no folder, saying a login.
type noFolder struct{ port.Tree }

func (noFolder) OpenIn(model.Root, string) (model.Root, error) { return "", errors.New(loginIn) }

// TestAReasonAndANoteSayNoLogin: why a cell's age was not compared, the reason a
// cell holds and why a list was not read are said without the login in them.
//
// Risk: another's words in an answer that no finding holds.
func TestAReasonAndANoteSayNoLogin(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.errors.1", Bindings: []model.Binding{{Tool: "lint-a"}}}
	cell := model.Cell{Binding: proof.BindingText(rule.Bindings[0].Ref(rule.ID)), Tool: "lint-a", ToolVersion: "1.0.0", Result: model.TruthPass}
	rep := BookReport{Book: model.Book{Rules: []model.Rule{rule}}}
	aged, err := shownCells(t.Context(), port.Ports{Tree: noFolder{}}, "r", rep, []model.Cell{cell})
	if err != nil || len(aged) != 1 {
		t.Fatalf("cells %+v, err %v", aged, err)
	}
	cell.Reason = loginIn
	for what, said := range map[string]string{
		"an age":        string(aged[0].Reason),
		"a cell's row":  ProofRows([]model.Cell{cell}, nil, sayNoLogin)[0].Reason,
		"a list's note": listNote("a.json", "not read: ", loginIn)(asIs),
	} {
		if strings.Contains(said, "zq12pw") || !strings.Contains(said, loginNotShown) {
			t.Errorf("%s: %q, want the login hidden", what, said)
		}
	}
}

// TestWhatAProofSaysHoldsNoLogin: each text of a proof's answer that a tool, a
// plugin or a pair can have written is said without the login in it, and the
// proof the answer was made from stays as it was.
//
// Risk: a password in a proof's answer, on the screen and in the document.
func TestWhatAProofSaysHoldsNoLogin(t *testing.T) {
	t.Parallel()
	const kept = "read " + loginNotShown + " now"
	was := Proved{Why: loginIn, PairFindings: []string{loginIn}, Unconfigured: []string{loginIn}, Missing: map[string]string{"lint-a": loginIn},
		Findings: []model.GateFinding{{Msg: loginIn}}}
	got := was.said()
	for what, said := range map[string]string{"why": got.Why, "a pair": got.PairFindings[0], "a tool with no config": got.Unconfigured[0],
		"a tool left out": got.Missing["lint-a"], "a finding": got.Findings[0].Msg} {
		if said != kept {
			t.Errorf("%s: %q, want %q", what, said, kept)
		}
	}
	if was.PairFindings[0] != loginIn || was.Unconfigured[0] != loginIn || was.Missing["lint-a"] != loginIn || was.Findings[0].Msg != loginIn {
		t.Errorf("the proof itself changed: %+v", was)
	}
}

// TestAnEntryIsSaidWithoutTheLoginOfItsKey: a binding's entry, as prove names
// it, holds no login of its key, and a key that names a package by its version,
// or holds no login, is said as it is.
//
// Risk: a password of a rule file on a screen, or an entry nobody can find.
func TestAnEntryIsSaidWithoutTheLoginOfItsKey(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{
		"from someone:zq12pw@host.example": "from " + loginNotShown,
		"wrap-errors":                      "wrap-errors",
		"lint-a@1.2.3":                     "lint-a@1.2.3",
		"@scope/lint-a@1.2.3":              "@scope/lint-a@1.2.3",
		"no import of lint-a@1.2.3":        "no import of lint-a@1.2.3",
	} {
		b := model.Binding{Tool: "lint-a", Target: model.TargetSource, Key: key}
		book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Bindings: []model.Binding{b}}}}
		got := proofNames(book)[proof.BindingText(b.Ref("go.errors.1"))]
		if want = "lint-a source: " + want; got.Entry != want || entryOf(b) != want {
			t.Errorf("the entry of %q is %q and %q, want %q", key, got.Entry, entryOf(b), want)
		}
	}
}

// TestALineToTypeOfAFindingHoldsNoLogin: a harness, a page's path, a profile or
// a folder that holds a login stands in no line to type, and the finding says in
// words what mends it. One that holds none is given.
//
// Risk: a person types a line with a hidden word in it.
func TestALineToTypeOfAFindingHoldsNoLogin(t *testing.T) {
	t.Parallel()
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	agents, pages := agentSay{line: line}, renderingAsk{line: line}
	const login = "someone:zq12pw@host.example"
	for _, at := range []string{"docs/a", path.Join("docs", login)} {
		holds := strings.Contains(at, login)
		out := agents.finding(model.ProjectCheck{}, model.GateRenderingEdited, at, at+" was edited", at, true)
		for what, said := range map[string]string{"an agent file": out.Findings[0].Fix, "moved": pages.moved(at), "profile": pages.again(at, "d"), "folder": pages.shown(pages.again("p", at))} {
			if strings.Contains(said, at) == holds {
				t.Errorf("%s at %s: %s", what, at, said)
			}
			if holds && (strings.Contains(said, "type gragas") || strings.Contains(said, "gragas docs")) {
				t.Errorf("%s: a line to type with a hidden word: %s", what, said)
			}
		}
		if f := out.Findings[0]; strings.Contains(f.Msg+f.File+f.Entity, "zq12pw") {
			t.Errorf("the finding says the login: %+v", f)
		}
	}
}

// refusesAll is a schema check that finds a login in every document.
type refusesAll struct{}

func (refusesAll) Check(string, []byte, func(string) string) ([]model.Problem, error) {
	return []model.Problem{{Msg: loginIn}}, nil
}

// TestNoSARIFSaysALoginInAPlace: validate's, check's and a project's findings
// about a file under a folder whose name holds a login are written as SARIF
// with the place hidden, and so is a finding of contract validate that quotes
// one out of the document.
//
// Risk: a password of a folder's name in a SARIF file.
func TestNoSARIFSaysALoginInAPlace(t *testing.T) {
	t.Parallel()
	const at = "docs/someone:zq12pw@host.example/a.yaml"
	about := model.Finding{Entity: "a", Msg: "b", File: at, Line: 3}
	gate := []model.GateFinding{{Kind: model.GateRenderingEdited, Finding: about}}
	v := model.Validation{Findings: []model.Finding{about}, Notices: []model.Notice{{Entity: "a", Msg: "b", File: at}}}
	maskValidation(nil, &v)
	book := model.RulebookCheck{Validation: model.Validation{Findings: v.Findings}, Gate: gate}
	maskBook(nil, &book)
	w := porttest.NewWorld(t)
	w.Seed("/d", map[string]string{"a.json": `{"contract":"3.0"}`})
	w.SeedAssets(map[string]string{"contract/schema/v3/document-plan.schema.json": "{}"})
	contractSays := func() ([]byte, error) {
		p := w.Ports()
		p.Schema = refusesAll{}
		got, err := ContractValidate(p, "/d/a.json", "plan")
		if err != nil {
			return nil, err
		}
		return ValidationSARIF(model.Validation{Findings: got.Findings}, "v1.0.0")
	}
	for name, encode := range map[string]func() ([]byte, error){
		"validate":          func() ([]byte, error) { return ValidationSARIF(v, "v1.0.0") },
		"check":             func() ([]byte, error) { return CheckSARIF(book, "v1.0.0") },
		"a project":         func() ([]byte, error) { return ProjectSARIF(model.ProjectCheck{Findings: gate}, "v1.0.0") },
		"contract validate": contractSays,
	} {
		data, err := encode()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if said := string(data); strings.Contains(said, "zq12pw") || strings.Contains(said, "someone") || !strings.Contains(said, "hold") {
			t.Errorf("%s: the login is said, or none is said to be hidden:\n%s", name, said)
		}
	}
}

// TestARowOfTheGridIsItsCellWithNoLogin: a cell's row holds the cell's own words
// byte for byte, and with a login in one of them the others stay. A binding is
// named by its text as the grid holds it, and a login in one is not shown.
//
// Risk: a row nobody finds again, or a part of a password.
func TestARowOfTheGridIsItsCellWithNoLogin(t *testing.T) {
	t.Parallel()
	const login = "someone:zq12pw@host.example"
	names := map[string]ProofName{"go.errors.1#ab": {Rule: "go.errors.1", Entry: "lint-a source: x"}, login + "#ab": {Rule: "go.errors.2", Entry: "lint-a source: y"}}
	for name, c := range map[string]struct {
		cell model.Cell
		want ProofCellRow
	}{
		"plain words": {model.Cell{Binding: "go.errors.1#ab", Tool: "lint-a@1.2.3", ToolVersion: "npm:lint-a@1.2.3", Result: model.TruthPass, Rung: 1},
			ProofCellRow{Binding: "go.errors.1#ab", Rule: "go.errors.1", Entry: "lint-a source: x", Tool: "lint-a@1.2.3", ToolVersion: "npm:lint-a@1.2.3", Result: "pass", Rung: 1}},
		"a binding the book has not": {model.Cell{Binding: "go.errors.9#0123456789abcdef", Tool: "lint-a", ToolVersion: "2.5.0"},
			ProofCellRow{Binding: "go.errors.9#0123456789abcdef", Rule: "go.errors.9", Entry: "#0123456789ab", Tool: "lint-a", ToolVersion: "2.5.0"}},
		"a login in a binding the book has": {model.Cell{Binding: login + "#ab", Tool: "lint-a", ToolVersion: "2.5.0"},
			ProofCellRow{Binding: loginNotShown, Rule: "go.errors.2", Entry: "lint-a source: y", Tool: "lint-a", ToolVersion: "2.5.0"}},
		"a login in a binding the book has not": {model.Cell{Binding: "go.errors.9#" + login, Tool: login, ToolVersion: "2.5.0"},
			ProofCellRow{Binding: loginNotShown, Rule: loginNotShown, Entry: "#", Tool: loginNotShown, ToolVersion: "2.5.0"}},
	} {
		if got := ProofRows([]model.Cell{c.cell}, names, sayNoLogin)[0]; got != c.want {
			t.Errorf("%s:\n%+v\nwant\n%+v", name, got, c.want)
		}
	}
}
