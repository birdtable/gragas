package coreapi

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestEveryAnswerOfAWriteSaysNoLoginWithNoNamesList: the paths, reasons and
// findings of an export's and an explorer's answer, and the refusal of two
// files of one path, say no login.
//
// Risk: a password from a manifest's path or a reason is said.
func TestEveryAnswerOfAWriteSaysNoLoginWithNoNamesList(t *testing.T) {
	t.Parallel()
	const login = "https://someone:zq12pw@host.example/x"
	paths := func() []string { return []string{login, "docs/index.md"} }
	docs := shownExport(model.DocsExport{Why: "read " + login, Hint: "see " + login, Written: paths(), Removed: paths(), Edited: paths(), Left: paths(),
		Findings: []model.Finding{{File: login, Entity: login, Msg: "read " + login}}}, nil)
	explorer := shownExplorer(model.ExplorerExport{Why: "read " + login, Hint: "see " + login, Written: paths(), Removed: paths(), Edited: paths(), Left: paths()}, nil)
	_, err := maskedFiles([]model.File{{Path: login}, {Path: login}}, nil)
	if err == nil {
		t.Fatal("two files of one path were taken")
	}
	said := slices.Concat([]string{docs.Why, docs.Hint, explorer.Why, explorer.Hint, err.Error(),
		docs.Findings[0].File, docs.Findings[0].Entity, docs.Findings[0].Msg},
		docs.Written, docs.Removed, docs.Edited, docs.Left, explorer.Written, explorer.Removed, explorer.Edited, explorer.Left)
	for i, text := range said {
		if strings.Contains(text, "zq12pw") {
			t.Errorf("text %d says the login: %q", i, text)
		}
	}
}

// TestARowWithNothingToHideKeepsItsBytes: with no list and no login a row is
// shown as it stands, whatever the order of its keys, and a login in a value
// is hidden.
//
// Risk: a row is written anew for nothing, or a password in it is shown.
func TestARowWithNothingToHideKeepsItsBytes(t *testing.T) {
	t.Parallel()
	const plain = `{"z":"<b>","a":["x",{"n":1.50}]}`
	if got, err := maskRow(nil, []byte(plain+"\n")); err != nil || got != plain {
		t.Errorf("the row is shown as %s, %v", got, err)
	}
	got, err := maskRow(nil, []byte(`{"z":["https://someone:zq12pw@host.example/x"],"a":1}`))
	if err != nil || strings.Contains(got, "zq12pw") {
		t.Errorf("a row with a login is shown as %s, %v", got, err)
	}
}

// TestARowSaysNoLoginInTheKeysOfAMappingInside: the keys of a mapping inside a
// value say no login, both of two keys said alike are kept, and the column
// names stay.
//
// Risk: a password written as a key is shown, or a key is lost.
func TestARowSaysNoLoginInTheKeysOfAMappingInside(t *testing.T) {
	t.Parallel()
	got, err := maskRow(nil, []byte(`{"tags":{"https://a:zq12pw@host.example/x":1,"https://b:zq12pw@host.example/x":2}}`))
	if err != nil || strings.Contains(got, "zq12pw") || !strings.HasPrefix(got, `{"tags":{`) || !strings.Contains(got, ":1") || !strings.Contains(got, ":2") {
		t.Errorf("the row is shown as %s, %v", got, err)
	}
}

// TestAQueryRefusalAndUsageSayNoLoginWithNoNamesList: the words of each are
// said without a login, and one with nothing to hide comes back as it is.
//
// Risk: a password the engine quotes from a row is printed.
func TestAQueryRefusalAndUsageSayNoLoginWithNoNamesList(t *testing.T) {
	t.Parallel()
	const login = "https://someone:zq12pw@host.example/x"
	refused, ok := errors.AsType[*model.QueryRefused](maskQueryErr(nil, &model.QueryRefused{Msg: "no table " + login, Err: errors.New("at " + login)}))
	if !ok || strings.Contains(refused.Msg+refused.Err.Error(), "zq12pw") {
		t.Errorf("the refusal is said as %+v", refused)
	}
	usage, ok := errors.AsType[*model.QueryUsage](maskQueryErr(nil, &model.QueryUsage{Msg: "not a number: " + login}))
	if !ok || strings.Contains(usage.Msg, "zq12pw") {
		t.Errorf("the usage is said as %+v", usage)
	}
	for _, plain := range []error{&model.QueryRefused{Msg: "no such table", Err: errors.New("near x")}, &model.QueryUsage{Msg: "not a number"}} {
		if got := maskQueryErr(nil, plain); any(got) != any(plain) {
			t.Errorf("an error with nothing to hide came back as %#v", got)
		}
	}
}

// TestARefusalHidesAListedNameWhereThereIsNoLogin: with a list and no login a
// refusal and a query's usage come back with the name hidden.
//
// Risk: a listed name is printed by a refusal that holds no login.
func TestARefusalHidesAListedNameWhereThereIsNoLogin(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := maskErr(names, errors.New("no rule zorbquux")); strings.Contains(got.Error(), "zorbquux") {
		t.Errorf("the refusal is said as %q", got)
	}
	if got := maskQueryErr(names, &model.QueryUsage{Msg: "no rule zorbquux"}); strings.Contains(got.Error(), "zorbquux") {
		t.Errorf("the usage is said as %q", got)
	}
}

// badNotText reads a bad side as bytes that are no text, whatever its name.
type badNotText struct{ port.Tree }

func (badNotText) ReadWithin(_ model.Root, path string, _ int64, _ port.Names) ([]byte, error) {
	if strings.Contains(path, "/bad.") {
		return []byte("caf\xe9"), nil
	}
	return []byte("good()\n"), nil
}

// TestThePageSaysNoLoginOfAPairItDoesNotShow: the sentence on a pair that is
// not shown says no login of its file's name, with no names list.
//
// Risk: a password in a file's name is published on a page.
func TestThePageSaysNoLoginOfAPairItDoesNotShow(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("held", map[string]string{"pairs/go.a.1/1/good.go": "good()\n", "pairs/go.a.1/1/bad.someone:zq12pw@host.example": "bad()\n"})
	p := w.Ports()
	p.Tree = badNotText{p.Tree}
	pairs, err := docsPairs(p, project.Loaded{Rulebook: root}, "", []model.Rule{{ID: "go.a.1"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := pairs["go.a.1"]; len(got) != 1 || !strings.HasPrefix(got[0].Good.Text, "pair 1 is not shown: ") || !strings.Contains(got[0].Good.Text, "not shown: it may hold") || strings.Contains(got[0].Good.Text, "zq12pw") {
		t.Errorf("the page says %+v", got)
	}
}

// TestARowOnCINamesAWorkflowWithoutItsLogin: the file of a workflow that does
// not hold a command is said without a login in its name.
//
// Risk: a password in a workflow's name is printed.
func TestARowOnCINamesAWorkflowWithoutItsLogin(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{workflowsFolder + "/someone:zq12pw@host.example nightly.yml": {Data: []byte("on: [pull_request]\njobs:\n  ci:\n    if: false\n    runs-on: ubuntu-latest\n    steps:\n      - run: npm test\n")}}
	got := ciRuns(ShippedWords().read, repo, nil, nil)("npm test")
	if got.File == "" || strings.Contains(got.File, "zq12pw") {
		t.Errorf("the row names %q: %+v", got.File, got)
	}
}
