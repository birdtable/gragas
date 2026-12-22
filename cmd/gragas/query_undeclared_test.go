package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The pin's tags with which every package of queryProject declares a kind, all
// but b do, and none does: a manifest narrows the pin's kinds and adds none.
const (
	everyKind = `"kind:cli","kind:library","kind:server",`
	noLibrary = `"kind:cli","kind:server",`
	noKind    = ``
)

// undeclaredProject is queryProject with a rulebook that asks for a kind as
// when says, and a pin that holds kinds. go.a.4 has no scope and an exemption
// by kind, and go.a.5 is scoped by kind and not in force. Each rule has a
// binding check counts. No kind has a matcher: a pin takes its tag without one.
func undeclaredProject(t *testing.T, when, kinds string) func(folder string, args ...string) (int, string) {
	t.Helper()
	dir, run := queryProject(t)
	book := filepath.Join(dir, "book")
	lines := func(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
	rules, sources, bindings := readIn(t, book, "rules.jsonl"), readIn(t, book, "rule_sources.jsonl"), ""
	for _, r := range []struct{ id, status string }{{"go.a.4", "active"}, {"go.a.5", "proposed"}} {
		rules += `{"rule_id":"` + r.id + `","statement":"Say it.","strength":"must","status":"` + r.status + `","origin":"authored"}` + "\n"
		sources += `{"rule_id":"` + r.id + `","source_id":"s1","backs":"statement","n":1}` + "\n"
	}
	for _, id := range []string{"go.a.1", "go.a.2", "go.a.3", "go.a.4", "go.a.5"} {
		bindings += `{"rule_id":"` + id + `","n":1,"tool_id":"golangci-lint","target":"source","entry":"` + id + `","severity":"error","rung":0,"run_point":"commit"}` + "\n"
	}
	writeFiles(t, dir, map[string]string{
		"book/dimensions.jsonl": lines(`{"dimension_id":"concern","description":"d","when_missing":"nothing"}`, `{"dimension_id":"kind","description":"d","when_missing":"`+when+`"}`,
			`{"dimension_id":"layer","description":"d","when_missing":"nothing"}`, `{"dimension_id":"part","description":"d","when_missing":"nothing"}`),
		"book/rules.jsonl": rules, "book/rule_sources.jsonl": sources, "book/bindings.jsonl": bindings,
		"book/tools.jsonl":       lines(`{"tool_id":"golangci-lint","description":"d","hand_written_presets":false}`),
		"book/rule_scopes.jsonl": readIn(t, book, "rule_scopes.jsonl") + lines(`{"rule_id":"go.a.5","scope_id":"command"}`),
		"book/exemptions.jsonl":  lines(`{"rule_id":"go.a.4","scope_id":"command","reason":"A command says it by itself."}`),
		".gragas/pin.json":       `{"format":1,"rulebook":"my-rules","source":"book","tags":[` + kinds + `"part:go"]}` + "\n",
	})
	if kinds == noKind {
		// Check stops at a manifest that names what its pin does not.
		for _, p := range []string{"a", "b", "c"} {
			writeFiles(t, dir, map[string]string{p + "/.gragas/manifest.json": `{"format":1,"parts":["go"]}` + "\n"})
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "a rulebook that asks for a kind"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	return run
}

// undeclaredDoc is what a query's document says of the packages that lack a tag.
type undeclaredDoc struct {
	Word       string
	Rows       [][]any
	Undecided  int `json:"undecided_rules"`
	Undeclared []struct {
		Dimension   string
		WhenMissing string `json:"when_missing"`
		Tags        []string
		Packages    []string
		Others      []string `json:"other_packages"`
		DeclaredIn  string   `json:"declared_in"`
	}
	Error *struct{ Kind, Msg string }
}

const (
	fileRules = "SELECT path, rule_id FROM file_rules UNION ALL SELECT f.path, p.rule_id FROM package_rules p JOIN files f USING (package_id) ORDER BY 1, 2"
	bookRules = "SELECT rule_id FROM rules ORDER BY rule_id"
)

// TestAQueryIsJudgedByThePackagesItAsksAbout: where packages lack a tag the
// rulebook asks for, a query that reads no package's tags is answered; one with
// paths is judged by the packages of those paths, and says how many others lack
// it; one with no path is judged by every package, whatever its WHERE says.
// With refuse it is refused with no row, and with warn it is answered with the
// number of rules that could not be decided. The document says all of it.
// Risk: a package of no kind is told that no rule holds it, or a question of
// the rulebook alone is refused for a package it never asked about.
func TestAQueryIsJudgedByThePackagesItAsksAbout(t *testing.T) {
	t.Parallel()
	refusing, warning := undeclaredProject(t, "refuse", noLibrary), undeclaredProject(t, "warn", noLibrary)
	noneRefusing, declared := undeclaredProject(t, "refuse", noKind), undeclaredProject(t, "refuse", everyKind)
	for _, c := range []struct {
		name     string
		run      func(string, ...string) (int, string)
		args     []string
		code     int
		rows     bool
		packages []string // that lack a kind and are asked about; nil when nothing is said
		others   []string
		undecide int
		says     []string
	}{
		{"rules alone, no package with a kind", noneRefusing, []string{bookRules}, 0, true, nil, nil, 0, nil},
		{"rules alone with a path", noneRefusing, []string{bookRules, "--file", "b/lib.go"}, 0, true, nil, nil, 0, nil},
		{"files and packages without their tags", noneRefusing, []string{"SELECT f.path FROM files f JOIN packages p USING (package_id)"}, 0, true, nil, nil, 0, nil},
		{"every package has a kind", declared, []string{fileRules}, 0, true, nil, nil, 0, nil},
		{"refuse, no path", refusing, []string{fileRules}, 5, false, []string{"b"}, nil, 0,
			[]string{"b declares no kind", "kind:cli, kind:library, kind:server", ".gragas/pin.json", "--file"}},
		{"refuse, a WHERE on another package", refusing, []string{"SELECT r.rule_id FROM package_rules r JOIN packages p USING (package_id) WHERE p.path = 'a'"}, 5, false, []string{"b"}, nil, 0,
			[]string{"b declares no kind", "--file"}},
		{"refuse, the tags read by themselves", refusing, []string{"SELECT tag_id FROM package_tags"}, 5, false, []string{"b"}, nil, 0, nil},
		{"refuse, a path in the package", refusing, []string{fileRules, "--file", "b/lib.go"}, 5, false, []string{"b"}, nil, 0,
			[]string{"b declares no kind", "kind:cli, kind:library, kind:server", ".gragas/pin.json"}},
		{"refuse, the package's own folder", refusing, []string{fileRules, "--file", "b"}, 5, false, []string{"b"}, nil, 0, nil},
		{"refuse, one path of two", refusing, []string{fileRules, "--file", "a/main.go", "--file", "b/lib.go"}, 5, false, []string{"b"}, nil, 0, nil},
		{"refuse, a path in another package", refusing, []string{fileRules, "--file", "a/main.go"}, 0, true, []string{}, []string{"b"}, 0,
			[]string{"complete for the packages asked about; 1 other package declares no kind: b"}},
		{"refuse, no package with a kind", noneRefusing, []string{fileRules, "--file", "a/main.go"}, 5, false, []string{"a"}, []string{".", "b", "c"}, 0, nil},
		{"warn, no path", warning, []string{fileRules}, 0, true, []string{"b"}, nil, 3,
			[]string{"3 rules could not be decided", "b declares no kind", "kind:cli, kind:library, kind:server", ".gragas/pin.json"}},
		{"warn, a path in the package", warning, []string{fileRules, "--file", "b/lib.go"}, 0, true, []string{"b"}, nil, 3, []string{"3 rules could not be decided"}},
		{"warn, a path in another package", warning, []string{fileRules, "--file", "a/main.go"}, 0, true, []string{}, []string{"b"}, 0,
			[]string{"complete for the packages asked about; 1 other package declares no kind: b"}},
	} {
		code, said := c.run(".", append([]string{"query", "--json"}, c.args...)...)
		var doc undeclaredDoc
		if err := json.Unmarshal([]byte(said), &doc); err != nil || code != c.code {
			t.Errorf("%s: exit %d, %v, want %d and one document\n%s", c.name, code, err, c.code, said)
			continue
		}
		word := map[int]string{0: "done", 5: "refused"}[c.code]
		if doc.Word != word || len(doc.Rows) > 0 != c.rows || doc.Undecided != c.undecide || (doc.Error != nil) != (c.code != 0) {
			t.Errorf("%s: the document ends %q with %d rows, %d undecided rules and the error %v, want %q, rows %t, %d and an error only when refused",
				c.name, doc.Word, len(doc.Rows), doc.Undecided, doc.Error, word, c.rows, c.undecide)
		}
		if c.packages == nil {
			if len(doc.Undeclared) != 0 {
				t.Errorf("%s: undeclared = %+v, want none", c.name, doc.Undeclared)
			}
			continue
		}
		if len(doc.Undeclared) != 1 {
			t.Errorf("%s: undeclared = %+v, want one dimension", c.name, doc.Undeclared)
			continue
		}
		u := doc.Undeclared[0]
		if u.Dimension != "kind" || !slices.Equal(u.Tags, []string{"kind:cli", "kind:library", "kind:server"}) || u.DeclaredIn != ".gragas/pin.json" ||
			!slices.Equal(u.Packages, c.packages) || !slices.Equal(u.Others, c.others) {
			t.Errorf("%s: undeclared = %+v, want kind with its three tags, in the pin, of the packages %q, and %q beside", c.name, u, c.packages, c.others)
		}
		if len(c.says) == 0 {
			continue
		}
		// The same to a person, whose terminal breaks a line at any space.
		code, said = c.run(".", append([]string{"query"}, c.args...)...)
		said = strings.Join(strings.Fields(said), " ")
		for _, want := range c.says {
			if code != c.code || !strings.Contains(said, want) {
				t.Errorf("%s: exit %d, want %d and %q\n%s", c.name, code, c.code, want, said)
			}
		}
	}
}

// TestAQueryThatCannotRunKeepsItsOwnRefusal: a query that names a column that
// is not there, or that writes, is refused for that, and not for a package that
// lacks a tag.
// Risk: a person mends the pin, and the query was wrong all along.
func TestAQueryThatCannotRunKeepsItsOwnRefusal(t *testing.T) {
	t.Parallel()
	run := undeclaredProject(t, "refuse", noLibrary)
	for sql, want := range map[string]string{"SELECT nosuch FROM file_rules": "nosuch", "DELETE FROM package_tags": "one SELECT"} {
		if code, said := run(".", "query", sql); code != 5 || !strings.Contains(said, want) || strings.Contains(said, "declares no") {
			t.Errorf("%q: exit %d, want 5 and its own refusal, %q\n%s", sql, code, want, said)
		}
	}
}

// TestAQueryCountsTheUndecidedRulesAsCheckDoes: in a project where no package
// has a kind, the number of rules a query says could not be decided is the
// number check says it did not narrow by kind.
// Risk: the two ways to count part, and one of them says that all is decided.
func TestAQueryCountsTheUndecidedRulesAsCheckDoes(t *testing.T) {
	t.Parallel()
	run := undeclaredProject(t, "warn", noKind)
	_, said := run(".", "check")
	said = strings.Join(strings.Fields(said), " ")
	checked := regexp.MustCompile(`so (\d+) rule\(s\) scoped or exempted by kind`).FindStringSubmatch(said)
	if checked == nil {
		t.Fatalf("check counts no rule it did not narrow by kind\n%s", said)
	}
	code, asked := run(".", "query", fileRules)
	asked = strings.Join(strings.Fields(asked), " ")
	if want := checked[1] + " rules could not be decided"; code != 0 || !strings.Contains(asked, want) {
		t.Errorf("query: exit %d, want 0 and %q, as check counts\n%s", code, want, asked)
	}
}

// TestAQueryInAHookPrintsTheSame: with --hook, a whole run prints byte for
// byte what it prints without, as text and as a document, and exits 0 where a
// package declares no tag or no rules are there; a query that is wrong keeps
// its code.
// Risk: the agent a hook speaks to is told that all is done, or a line that
// never works passes at every edit.
func TestAQueryInAHookPrintsTheSame(t *testing.T) {
	t.Parallel()
	refusing, warning := undeclaredProject(t, "refuse", noLibrary), undeclaredProject(t, "warn", noLibrary)
	dir, bare := queryProject(t)
	for _, p := range []string{".gragas", "book"} {
		if err := os.RemoveAll(filepath.Join(dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		run          func(string, ...string) (int, string)
		folder, sql  string
		code, hooked int
	}{
		"refused for a package":  {refusing, ".", fileRules, 5, 0},
		"rules not decided":      {warning, ".", fileRules, 0, 0},
		"no rulebook and no pin": {bare, ".", bookRules, 4, 0},
		"no such column":         {refusing, ".", "SELECT nosuch FROM rules", 5, 5},
	} {
		for _, form := range [][]string{{"query", c.sql}, {"query", c.sql, "--json"}} {
			code, plain := c.run(c.folder, form...)
			hooked, said := c.run(c.folder, append(slices.Clone(form), "--hook")...)
			if code != c.code || hooked != c.hooked {
				t.Errorf("%s, %q: exit %d, and %d in a hook, want %d and %d\n%s", name, form, code, hooked, c.code, c.hooked, said)
			}
			if said != plain {
				t.Errorf("%s, %q: a hook is told\n%s\nwant\n%s", name, form, said, plain)
			}
		}
	}
}
