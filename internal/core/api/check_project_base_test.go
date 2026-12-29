package coreapi_test

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// basedCase is a project whose merge base holds one file of gragas's, checked.
type basedCase struct {
	rules   []model.Rule
	layout  *model.ProjectLayout
	checks  *model.HeldChecks
	file    string
	base    string
	unbased bool
	// part is the part the project pins, go when empty.
	part string
	// baselines is the project's baselines file, "" for none.
	baselines string
}

const basedLayout, basedChecks = ".gragas/layout.json", ".gragas/checks.json"

// checked is what the project check of c comes to.
func (c basedCase) checked(t *testing.T) model.ProjectCheck {
	t.Helper()
	files := map[string]string{"a.go": "package p\n", ".husky/pre-push": "sh run.sh\n"}
	w, l := projectOf(t, c.rules, files, cmp.Or(c.part, "go"))
	var names coreapi.ProjectNames
	if c.baselines != "" {
		files[baselinesFile], names.Baselines = c.baselines, baselinesFile
		w, l = projectOf(t, c.rules, files, "go")
		var err error
		if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
			t.Fatal(err)
		}
	}
	l.Records.Layout, l.Records.Checks = c.layout, c.checks
	repo := porttest.Repo{Index: files, Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: "head"}}
	if !c.unbased {
		at := map[string]string{}
		if c.file != "" {
			at[c.file] = c.base
		}
		repo.Bases = map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"}
		repo.Heads = map[string]porttest.Rev{"base": {Commit: "c0", Files: at}}
	}
	w.SeedRepo(l.Root, repo)
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.Files = names
	a.BaseRef, a.Files.Layout, a.Files.Checks = "origin/main", basedLayout, basedChecks
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// said is the findings at the merge base and the not-checked lines of c.
func (c basedCase) said(t *testing.T) (found, notes []string) {
	t.Helper()
	got := c.checked(t)
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, "at the merge base") {
			found = append(found, f.Msg)
		}
	}
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "merge base") {
			notes = append(notes, n.Msg)
		}
	}
	return found, notes
}

func TestAComparisonWithTheMergeBaseIsSaidWhereItIsNotMade(t *testing.T) {
	t.Parallel()
	held := goRules(rule("go.errors.1", "active", "task", "gate"))
	tooled := layoutRule(`[{"in":"pkg/*","holds":["README.md"]}]`)
	retired := goRules(rule("go.errors.1", "retired", "task", "gate"))
	entry := `{"checks":[{"command":"sh run.sh","rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	set := `{"format":1,"sets":[{"holds":["doc"],"in":"pkg/*","rule":"go.errors.1"}]}` + "\n"
	many := `{"format":1,"sets":[` + strings.Repeat(`{"holds":["doc"],"in":"pkg/*","rule":"go.errors.1"},`, 200) +
		`{"holds":["doc"],"in":"pkg/*","rule":"go.errors.1"}]}` + "\n"
	nowhere := &model.ProjectLayout{Format: 1, Sets: []model.FolderSet{{Rule: "go.errors.1", In: "nowhere/*", Holds: []string{"x"}}}}
	for claim, c := range map[string]struct {
		of   basedCase
		note string
	}{
		"no merge base is one line with neither file":      {basedCase{rules: held, unbased: true}, "was not checked: no merge base"},
		"no merge base joins the line of the baselines":    {basedCase{rules: held, unbased: true, baselines: baselinesOf(baselineRow("b-1", 4, "2027-06-01"))}, "whether a baseline grew, or a file set or a check"},
		"a check a set of the project's now holds is said": {basedCase{rules: layoutRule(`[]`), file: basedChecks, base: entry, layout: nowhere}, "its file set is to hold it now"},
		"a layout base that is not read is said":           {basedCase{rules: held, file: basedLayout, base: "{\n"}, "a file set was loosened"},
		"a checks base that is not read is said":           {basedCase{rules: held, file: basedChecks, base: "{\n"}, "a check of the project's was taken out"},
		"a base with too many sets is one line":            {basedCase{rules: held, file: basedLayout, base: many}, "more than 200 sets"},
		"an entry a tool holds is no finding":              {basedCase{rules: tooled, file: basedChecks, base: entry}, ""},
		"a check of a rule not in force is said":           {basedCase{rules: retired, file: basedChecks, base: entry}, "not in force here now"},
		"a check of a rule not in play is said":            {basedCase{rules: held, part: "ts", file: basedChecks, base: entry}, "not in force here now"},
		"a set of a rule not in force is said, not lost":   {basedCase{rules: retired, file: basedLayout, base: set}, "not in force here now"},
	} {
		found, notes := c.of.said(t)
		ok := len(notes) == 0
		if c.note != "" {
			ok = len(notes) == 1 && strings.Contains(notes[0], c.note)
		}
		if len(found) != 0 || !ok {
			t.Errorf("%s: %q %q", claim, found, notes)
		}
	}
}

func TestFileSetsAreSaidWhereTheRepositoryIsNotRead(t *testing.T) {
	t.Parallel()
	for claim, spoil := range map[string]func(*coreapi.RepoAudit){
		"a build with no history": func(a *coreapi.RepoAudit) { a.NoGit = true },
		"an empty list of files":  func(*coreapi.RepoAudit) {},
	} {
		a := trackedAudit(t, map[string]string{}, nil)
		a.Sets = []model.FolderSet{{Rule: "base.r", In: "pkg/*", Holds: []string{"README.md"}}}
		spoil(&a)
		got := coreapi.CheckRepo(t.Context(), a)
		if !slices.ContainsFunc(got.NotChecked, func(n coreapi.ConfigNotChecked) bool { return strings.Contains(fmt.Sprint(n), "layout") }) || repoCheck(got).Word() != model.NotReady {
			t.Errorf("%s: %+v", claim, got.NotChecked)
		}
	}
}

// TestAProjectCheckSaysItsSetsWhereTheRepositoryIsNotRead goes through the
// project check, so the sets must be handed on to the audit.
func TestAProjectCheckSaysItsSetsWhereTheRepositoryIsNotRead(t *testing.T) {
	t.Parallel()
	for claim, c := range map[string]struct {
		open func() (port.History, error)
		says string
	}{
		"a build with no history": {nil, "git is not set up here"},
		"a history not opened":    {func() (port.History, error) { return nil, errors.New("not trusted") }, "the repository could not be opened"},
	} {
		w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"a.go": "package p\n"}, "go")
		l.Records.Layout = &model.ProjectLayout{Format: 1, Sets: []model.FolderSet{{Rule: "go.errors.1", In: "pkg/*", Holds: []string{"x"}}}}
		a := asked()
		a.OpenHistory = c.open
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatal(err)
		}
		row, ok := rowOf(got, "gragas layout")
		if !ok || row.Bindings == 0 || !strings.Contains(row.Msg, c.says) || got.Word() != model.NotReady {
			t.Errorf("%s: ended %q with %+v", claim, got.Word(), got.NotChecked)
		}
	}
}

func TestAWordOfAFileSetThatReadsAsALoginIsNotShown(t *testing.T) {
	t.Parallel()
	const word = "someone:made-up@host"
	files := map[string]string{"a.go": "package p\n", "pkg/a/b.txt": "b"}
	w, l := projectOf(t, layoutRule(`[]`), files, "go")
	l.Records.Layout = &model.ProjectLayout{Format: 1, Sets: []model.FolderSet{
		{Rule: "go.errors.1", In: "pkg/*", Holds: []string{word}},
		{Rule: "go.errors.1", In: word, Holds: []string{"x"}},
		{Rule: "go.errors.1", In: "https://" + word + "/x", Holds: []string{"x"}},
		{Rule: word, In: "pkg/*", Holds: []string{"x"}},
	}}
	got, err := checkIn(t, w, l, tracked(t, w, l, files))
	if err != nil {
		t.Fatal(errors.Unwrap(err))
	}
	if said := fmt.Sprintf("%+v %+v", got.Findings, got.NotChecked); strings.Contains(said, "made-up") {
		t.Errorf("the word is shown: %s", said)
	}
}

func TestAProjectFileWithTooManySetsIsOneRefusal(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a.go": "package p\n"}
	w, l := projectOf(t, layoutRule(`[]`), files, "go")
	l.Records.Layout = &model.ProjectLayout{Format: 1}
	for range 201 {
		l.Records.Layout.Sets = append(l.Records.Layout.Sets, model.FolderSet{Rule: "go.errors.9", In: "pkg/*", Holds: []string{"x"}})
	}
	got, err := checkIn(t, w, l, tracked(t, w, l, files))
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "sets") || strings.Contains(n.Msg, "held nothing") || strings.Contains(n.Msg, "go.errors.9") {
			said = append(said, n.Msg)
		}
	}
	if len(said) != 1 || !strings.Contains(said[0], "more than 200 sets") {
		t.Errorf("want one refusal: %q", said)
	}
}
