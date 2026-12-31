package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// These tests read a rulebook from a real folder with the real Tree and the
// schemas main embeds, which no package under internal/core may import: each
// kind of finding the loader promises has a planted file here, and a clean
// control (tests.generated.5's listing).

const realIdentity = `{"contract":3,"kind":"base","name":"example","version":"1.0.0","language":"en","licence_rules":"CC-BY-4.0",` +
	`"contribution":"open","decision_required":false,"checker_second_reviewer":false,"trial_releases":1,"review_days":30,` +
	`"rule_file_dimensions":[],"statement_words":0,"reasoning_words":0}` + "\n"

const realRules = `{"id":"go.errors.1","statement":"Wrap an error with what was being done.","strength":"must","status":"active",` +
	`"review_by":"2027-01-31","origin":"authored"}` + "\n"

// realFile is where realRules is written.
const realFile = "core/go/rules/errors.jsonl"

// planted maps the rule file's text to what the finding it ends with says. A
// row the tables refuse as they are loaded names no file and no line.
func TestEachFindingKindHasAPlantedFileThatEndsWithFileAndLine(t *testing.T) {
	t.Parallel()
	const (
		line = "line 1 of " + realFile
		rule = "rule line 1 of " + realFile + ", rule go.errors.1"
	)
	swap := func(old, to string) string { return strings.Replace(realRules, old, to, 1) }
	cases := []struct {
		name, text string
		want       []string
	}{
		{"an unknown field", swap(`"origin":"authored"`, `"origin":"authored","colour":"red"`), []string{line, `unknown field "colour"`}},
		{"a missing required field", swap(`"statement":"Wrap an error with what was being done.",`, ""), []string{rule, "a row of rules was not loaded"}},
		{"a wrong enum", swap(`"must"`, `"shall"`), []string{rule, "a row of rules was not loaded"}},
		{"a wrong severity of a binding", swap(`"origin":"authored"`, `"origin":"authored","bindings":[{"tool":"t","target":"go","entry":"e","severity":"fatal","rung":0,"run_point":"commit"}]`), []string{rule, "a row of bindings was not loaded"}},
		{"a wrong enum on the second line", realRules + strings.Replace(swap(`"must"`, `"shall"`), "go.errors.1", "go.errors.2", 1),
			[]string{"rule line 2 of " + realFile + ", rule go.errors.2", "a row of rules was not loaded"}},
		{"a key written twice", swap(`"origin":"authored"`, `"origin":"authored","origin":"migrated"`), []string{line, `"origin" twice`}},
		{"a bad date", swap("2027-01-31", "2027-1-31"), []string{realFile + ":1:"}},
		{"a date that is no string", swap(`"2027-01-31"`, "20270131"), []string{line, "review_by"}},
	}
	// The subtests run in parallel, after this function returns: the count is
	// read when they have all ended.
	var ran atomic.Int32
	t.Cleanup(func() {
		if n := int(ran.Load()); n != len(cases) {
			t.Errorf("ran %d of %d planted files", n, len(cases))
		}
	})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := loadFrom(t, c.text)
			if len(r.Findings) == 0 {
				t.Fatalf("no finding; want one saying %q", c.want)
			}
			for _, want := range c.want {
				if said := r.Findings[0].Entity + ": " + r.Findings[0].Msg; !strings.Contains(said, want) {
					t.Errorf("findings = %+v; want the first to say %q", r.Findings, want)
				}
			}
			ran.Add(1)
		})
	}
}

func TestACleanControlLoadsItsRule(t *testing.T) {
	t.Parallel()
	r := loadFrom(t, realRules)
	if len(r.Findings) != 0 || len(r.Book.Rules) != 1 || r.Book.Rules[0].ID != "go.errors.1" {
		t.Fatalf("report = %+v", r)
	}
}

// opened is the root of dir in p's tree. The tree lets go of it when the test
// ends, before the folder is removed: Windows refuses to remove one held open.
func opened(t *testing.T, p port.Ports, dir string) model.Root {
	t.Helper()
	root, err := p.Tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func loadFrom(t *testing.T, rules string) coreapi.BookReport {
	t.Helper()
	dir := testenv.TempDir(t)
	for p, c := range map[string]string{
		"rulebook.json": realIdentity, realFile: rules,
	} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, full, []byte(c))
	}
	p := testWorld(t, nil, config.Config{})
	root := opened(t, p, dir)
	r, err := coreapi.LoadBook(t.Context(), p, root)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAnIDWithABadShapeIsAFindingFromTheRealSchema(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"Go.errors.1", "go.errors.0", "go.errors", "go.errors.01x"} {
		text := strings.Replace(realRules, "go.errors.1", id, 1)
		r := loadFrom(t, text)
		if len(r.Findings) == 0 || r.Findings[0].Entity != realFile+":1" {
			t.Errorf("%s: findings = %+v", id, r.Findings)
		}
	}
}

func TestTheNamesListIsReadFromAFolderOutsideTheRepositoryByTheRealTree(t *testing.T) {
	t.Parallel()
	repo, private := testenv.TempDir(t), testenv.TempDir(t)
	write := func(dir, name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, filepath.Join(dir, name), []byte(text))
	}
	write(repo, "rulebook.json", realIdentity)
	write(repo, realFile, strings.Replace(realRules, `"statement":"`, `"statement":"Ask alex, then `, 1))
	write(private, "names.txt", "\\balex\\b\n")
	p := testWorld(t, nil, config.Config{})
	root := opened(t, p, repo)
	r, err := coreapi.LoadBookNamed(t.Context(), p, root, filepath.Join(private, "names.txt"))
	if err != nil || len(r.Findings) != 1 || len(r.NamesFound()) != 1 || r.Findings[0].Line == 0 || r.NamesOff != "" {
		t.Fatalf("report = %+v, %v", r.Findings, err)
	}
}
