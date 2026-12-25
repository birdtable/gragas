package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The pin's tags with which every package of queryProject declares a kind, b's
// manifest names one the pin does not, and no package declares any.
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

// undeclaredDoc is what a query's document says of the tags a project lacks.
type undeclaredDoc struct {
	Word       string
	Rows       [][]any
	Undecided  int `json:"undecided_rules"`
	Undeclared []struct {
		Dimension   string
		WhenMissing string `json:"when_missing"`
		Tags        []string
		DeclaredIn  string `json:"declared_in"`
	}
	Error *struct{ Kind, Msg string }
}

const (
	fileRules = "SELECT path, rule_id FROM file_rules UNION ALL SELECT f.path, p.rule_id FROM package_rules p JOIN files f USING (package_id) ORDER BY 1, 2"
	bookRules = "SELECT rule_id FROM rules ORDER BY rule_id"
)

// TestAQueryIsJudgedByWhetherItReadsTheTags: where the project declares no tag
// the rulebook asks for, a query that reads no package's or file's tags is
// answered, and one that reads them is refused with no row, or answered with
// the number of rules that could not be decided, whatever its paths and its
// WHERE. The document says all of it.
// Risk: a project of no kind is told that no rule holds it, or a question of
// the rulebook alone is refused for a tag it never asked about.
func TestAQueryIsJudgedByWhetherItReadsTheTags(t *testing.T) {
	t.Parallel()
	refusing, warning, declared := undeclaredProject(t, "refuse", noKind), undeclaredProject(t, "warn", noKind), undeclaredProject(t, "refuse", everyKind)
	lacks := []string{"this project declares no kind (kind:cli, kind:library, kind:server): add one to tags in .gragas/pin.json"}
	undecided := append([]string{"3 rules could not be decided"}, lacks...)
	for _, c := range []struct {
		name     string
		run      func(string, ...string) (int, string)
		args     []string
		code     int
		undecide int
		says     []string // nil when nothing is said of a tag
	}{
		{"rules alone", refusing, []string{bookRules}, 0, 0, nil},
		{"rules alone with a path", refusing, []string{bookRules, "--file", "b/lib.go"}, 0, 0, nil},
		{"files and packages without their tags", refusing, []string{"SELECT f.path FROM files f JOIN packages p USING (package_id)"}, 0, 0, nil},
		{"every package has a kind", declared, []string{fileRules}, 0, 0, nil},
		{"refuse, no path", refusing, []string{fileRules}, 5, 0, lacks},
		{"refuse, a WHERE on one package", refusing, []string{"SELECT r.rule_id FROM package_rules r JOIN packages p USING (package_id) WHERE p.path = 'a'"}, 5, 0, lacks},
		{"refuse, the tags read by themselves", refusing, []string{"SELECT tag_id FROM package_tags"}, 5, 0, lacks},
		{"refuse, a path", refusing, []string{fileRules, "--file", "b/lib.go"}, 5, 0, lacks},
		{"warn, rules alone", warning, []string{bookRules}, 0, 0, nil},
		{"warn, no path", warning, []string{fileRules}, 0, 3, undecided},
		{"warn, a path", warning, []string{fileRules, "--file", "b/lib.go"}, 0, 3, undecided},
		{"warn, no line on standard input", warning, []string{fileRules, "--files-from", "-"}, 0, 3, undecided},
	} {
		code, said := c.run(".", append([]string{"query", "--json"}, c.args...)...)
		var doc undeclaredDoc
		if err := json.Unmarshal([]byte(said), &doc); err != nil || code != c.code {
			t.Errorf("%s: exit %d, %v, want %d and one document\n%s", c.name, code, err, c.code, said)
			continue
		}
		word, refused := "done", c.code != 0
		if refused {
			word = "refused"
		}
		if doc.Word != word || len(doc.Rows) > 0 == refused || doc.Undecided != c.undecide || (doc.Error != nil) != refused {
			t.Errorf("%s: the document ends %q with %d rows, %d undecided rules and the error %v, want %q, %d undecided, and rows or an error",
				c.name, doc.Word, len(doc.Rows), doc.Undecided, doc.Error, word, c.undecide)
		}
		if c.says == nil {
			if len(doc.Undeclared) != 0 {
				t.Errorf("%s: undeclared = %+v, want none", c.name, doc.Undeclared)
			}
			continue
		}
		if len(doc.Undeclared) != 1 || doc.Undeclared[0].Dimension != "kind" || doc.Undeclared[0].DeclaredIn != ".gragas/pin.json" ||
			!slices.Equal(doc.Undeclared[0].Tags, []string{"kind:cli", "kind:library", "kind:server"}) {
			t.Errorf("%s: undeclared = %+v, want kind with its three tags, in the pin", c.name, doc.Undeclared)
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
// is not there, or that writes, is refused for that, and not for a tag that
// the project lacks.
// Risk: a person mends the pin, and the query was wrong all along.
func TestAQueryThatCannotRunKeepsItsOwnRefusal(t *testing.T) {
	t.Parallel()
	run := undeclaredProject(t, "refuse", noKind)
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
	for _, when := range []string{"warn", "nothing"} {
		run := undeclaredProject(t, when, noKind)
		_, said := run(".", "check")
		said = strings.Join(strings.Fields(said), " ")
		checked := map[string]bool{}
		for _, row := range regexp.MustCompile(`these rules are undecided: ((?:go\.a\.\d+(?:, )?)+)`).FindAllStringSubmatch(said, -1) {
			for _, id := range strings.SplitSeq(row[1], ", ") {
				checked[id] = true
			}
		}
		if len(checked) == 0 {
			t.Fatalf("%s: check names no rule it could not decide\n%s", when, said)
		}
		code, asked := run(".", "query", fileRules)
		asked = strings.Join(strings.Fields(asked), " ")
		want := strconv.Itoa(len(checked)) + " rules could not be decided: this project declares no kind"
		if code != 0 || !strings.Contains(asked, want) {
			t.Errorf("%s: query: exit %d, want 0 and %q, as check counts\n%s", when, code, want, asked)
		}
	}
}

// TestAQueryRefusesAPinTagTheRulebookLacks: the pin's tag of another dimension
// that the rulebook does not have is refused, as check refuses it.
// Risk: every rule scoped by the dimension leaves the answer with no word.
func TestAQueryRefusesAPinTagTheRulebookLacks(t *testing.T) {
	t.Parallel()
	run := undeclaredProject(t, "warn", `"runtime:noed",`+everyKind)
	code, said := run(".", "query", fileRules)
	said = strings.Join(strings.Fields(said), " ")
	if want := "declares the tag runtime:noed, which the rulebook does not have"; code == 0 || !strings.Contains(said, want) {
		t.Errorf("query: exit %d, want a refusal saying %q\n%s", code, want, said)
	}
}

// TestAQueryIsNotReadyWhereAManifestWidensThePin: in a project where a package's
// manifest names a kind the pin does not have, a query is not ready in check's
// own words, one of the rulebook's tables alone too, and exits 0 in a hook. In
// the rulebook's folder it is answered.
// Risk: an answer over a project that check does not judge, with the kind left
// out and nothing said.
func TestAQueryIsNotReadyWhereAManifestWidensThePin(t *testing.T) {
	t.Parallel()
	run := undeclaredProject(t, "nothing", noLibrary)
	const want = "b/.gragas/manifest.json: names the kind library, which .gragas/pin.json does not: a manifest narrows the pin and never widens it: take it out, or add it to the pin"
	const next = "edit the manifest, then run gragas query"
	for name, c := range map[string]struct {
		folder string
		args   []string
		code   int
		says   bool
	}{
		"check":                      {".", []string{"check"}, 4, true},
		"the rules of the files":     {".", []string{"query", fileRules}, 4, true},
		"a path in another package":  {".", []string{"query", fileRules, "--file", "a/main.go"}, 4, true},
		"the rulebook's rules alone": {".", []string{"query", bookRules}, 4, true},
		"in a hook":                  {".", []string{"query", bookRules, "--hook"}, 0, true},
		"in the rulebook's folder":   {"book", []string{"query", bookRules}, 0, false},
	} {
		code, said := run(c.folder, c.args...)
		// A terminal breaks a line at any space.
		if said = strings.Join(strings.Fields(said), " "); code != c.code || strings.Contains(said, want) != c.says {
			t.Errorf("%s: exit %d, want %d, with the words %q: %t\n%s", name, code, c.code, want, c.says, said)
		}
		if queried := c.says && c.args[0] == "query"; strings.Contains(said, next) != queried {
			t.Errorf("%s: the next line %q: want %t\n%s", name, next, queried, said)
		}
	}
}

// TestAQueryInAHookPrintsTheSame: with --hook, a whole run exits 0 and prints
// byte for byte what it prints without, as text and as a document, where the
// project declares no tag or no rules are there; a query that is wrong, and a
// pin whose source is no folder, are said in one line in the place of that.
// Risk: the agent a hook speaks to is told that all is done, or a hook stops a
// commit.
func TestAQueryInAHookPrintsTheSame(t *testing.T) {
	t.Parallel()
	refusing, warning := undeclaredProject(t, "refuse", noKind), undeclaredProject(t, "warn", noKind)
	dir, bare := queryProject(t)
	for _, p := range []string{".gragas", "book"} {
		if err := os.RemoveAll(filepath.Join(dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	mistyped, nowhere := queryProject(t)
	writeFiles(t, mistyped, map[string]string{".gragas/pin.json": `{"format":1,"rulebook":"my-rules","source":"bok","tags":["part:go"]}` + "\n"})
	for name, c := range map[string]struct {
		run         func(string, ...string) (int, string)
		folder, sql string
		code        int
		faulty      bool
	}{
		"refused for a package":  {refusing, ".", fileRules, 5, false},
		"rules not decided":      {warning, ".", fileRules, 0, false},
		"no rulebook and no pin": {bare, ".", bookRules, 4, false},
		"a source not there":     {nowhere, ".", bookRules, 4, true},
		"no such column":         {refusing, ".", "SELECT nosuch FROM rules", 5, true},
	} {
		for _, form := range [][]string{{"query", c.sql}, {"query", c.sql, "--json"}} {
			code, plain := c.run(c.folder, form...)
			hooked, said := c.run(c.folder, append(slices.Clone(form), "--hook")...)
			if code != c.code || hooked != 0 {
				t.Errorf("%s, %q: exit %d, and %d in a hook, want %d and 0\n%s", name, form, code, hooked, c.code, said)
			}
			if c.faulty {
				if line := unbannered(said); strings.Count(line, "\n") != 1 || !strings.HasPrefix(line, "gragas: ") {
					t.Errorf("%s, %q: a hook is told\n%s\nwant one line", name, form, said)
				}
			} else if said != plain {
				t.Errorf("%s, %q: a hook is told\n%s\nwant\n%s", name, form, said, plain)
			}
		}
	}
}

// unbannered is said without the version line a run starts with.
func unbannered(said string) string {
	if first, rest, ok := strings.Cut(said, "\n"); ok && strings.HasPrefix(first, "gragas  ") {
		return rest
	}
	return said
}
