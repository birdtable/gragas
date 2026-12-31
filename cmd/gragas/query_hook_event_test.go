package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// hookLine is a before-edit hook's line as a plugin declares it.
const hookLine = "query rules-for-files --hook --file-at tool_input.file_path" +
	" --answer-at hookSpecificOutput.additionalContext --answer-with hookSpecificOutput.hookEventName=PreToolUse"

// TestTheHookLineRunHereIsTheOneInitPrints: hookLine is the line of
// testdata/hook-line.txt, which core/api holds init to.
func TestTheHookLineRunHereIsTheOneInitPrints(t *testing.T) {
	t.Parallel()
	golden, err := os.ReadFile("../../internal/testdata/hook-line.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(golden)); got != "gragas "+hookLine {
		t.Errorf("init prints %q, and the rows here run %q", got, hookLine)
	}
}

// planted is a text of the event that no output may hold.
const planted = "planted-content-4411"

// eventRun pipes event into the hook's line at the project's root, and answers
// the exit code, standard output and standard error.
func eventRun(t *testing.T) (dir string, run func(event string, args ...string) (int, string, string)) {
	t.Helper()
	dir, cfg, _ := queryProjectOver(t)
	return dir, func(event string, args ...string) (int, string, string) {
		t.Helper()
		if len(args) == 0 {
			args = strings.Fields(hookLine)
		}
		store := hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
		return ranApart(t.Context(), t, cfg, dir, runStores{plain: store, in: strings.NewReader(event)}, args...)
	}
}

// writeEvent is the event of a write of the file at path.
func writeEvent(path string) string {
	return `{"tool_name":"Write","tool_input":{"file_path":` + strconv.Quote(path) + `,"content":"` + planted + `\n"}}`
}

// TestAHookAnswersTheEventsFileInItsOwnDocument: the path of the event, told
// absolute or from the working folder, gives one JSON document with the rules
// at the named key and the constant beside them; over the size guard the text
// ends with the command that gives the next rows, typed with --file. Risk: the
// agent is told nothing, or words it cannot run.
func TestAHookAnswersTheEventsFileInItsOwnDocument(t *testing.T) {
	t.Parallel()
	dir, run := eventRun(t)
	answered := func(event string) string {
		t.Helper()
		code, out, diag := run(event)
		var doc struct {
			Out struct {
				Text  string `json:"additionalContext"`
				Event string `json:"hookEventName"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(out), &doc); code != 0 || err != nil || doc.Out.Event != "PreToolUse" {
			t.Fatalf("exit %d, %v\n%s\n%s", code, err, out, diag)
		}
		if strings.Contains(out+diag, planted) {
			t.Errorf("the content of the event is printed\n%s\n%s", out, diag)
		}
		return doc.Out.Text
	}
	for _, path := range []string{dir + "/a/main.go", "a/main.go"} {
		// each rule's row holds the reason that brings it, the rows of one
		// reason together and in the reasons' order, as the commit line's are
		text := answered(writeEvent(path))
		at := 0
		for _, want := range []string{
			"| scope_id |", "| because",
			"| go.a.2 | Say how. | (no scope) |",
			"| go.a.3 | Say when. | command |",
			"| go.a.1 | Say why. | command-or-library |",
		} {
			next := strings.Index(text[at:], want)
			if next < 0 {
				t.Errorf("%s: no %q in its place in %q", path, want, text)
				break
			}
			at += next
		}
	}
	// a file not written yet has the rules of its path, said once
	text := answered(writeEvent(dir + "/a/new.go"))
	if strings.Count(text, "not there yet, answered by the path alone: a/new.go\n") != 1 || !strings.Contains(text, "go.a.1") {
		t.Errorf("a new file: %q", text)
	}
	// no row, nothing, of a file on disk and of one not there: the note alone
	// is no answer
	none := append([]string{"query", "SELECT rule_id FROM rules WHERE rule_id = 'none'"}, strings.Fields(hookLine)[2:]...)
	for _, path := range []string{"a/main.go", "a/new.go"} {
		if code, out, diag := run(writeEvent(path), none...); code != 0 || out != "" || diag != "" {
			t.Errorf("no row of %s: exit %d, stdout %q, stderr %q", path, code, out, diag)
		}
	}
	// a constant is kept whole, a comma and a second = included
	_, out, diag := run(writeEvent("a/main.go"), append(strings.Fields(hookLine), "--answer-with", "x.y=one,two=three")...)
	if !strings.Contains(out, `"y": "one,two=three"`) {
		t.Errorf("a constant with a comma: %q %q", out, diag)
	}
	writeFiles(t, dir, map[string]string{".gragas/settings.json": `{"size_guard_tokens":1}` + "\n"})
	text = answered(writeEvent(dir + "/a/main.go"))
	for _, want := range []string{"rows 1 to 1 of ", "--file a/main.go", "--offset 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("over the guard: no %q in %q", want, text)
		}
	}
}

// TestAHookSaysNothingOfAnEventItHasNoAnswerFor: a file outside the project or
// with no rule is silent; an event that cannot be read says one line on
// standard error, which names the key and no value. Every end is 0 and
// standard output is empty. Risk: an edit is refused, a refusal is put into
// the agent's context at every edit, or a secret being written is printed.
func TestAHookSaysNothingOfAnEventItHasNoAnswerFor(t *testing.T) {
	t.Parallel()
	dir, run := eventRun(t)
	in := func(input string) string { return `{"tool_input":` + input + `,"x":"` + planted + `"}` }
	for name, c := range map[string]struct {
		event string
		lines int
	}{
		"outside the project":       {writeEvent(dir + "-other/" + planted + ".go"), 0},
		"not JSON":                  {planted, 1},
		"two documents":             {in(`{"file_path":"a/main.go"}`) + in(`{}`), 1},
		"no key":                    {in(`{"path":"` + planted + `"}`), 1},
		"not a string":              {in(`{"file_path":["` + planted + `"]}`), 1},
		"null":                      {in(`{"file_path":null}`), 1},
		"not an object on the way":  {in(`"` + planted + `"`), 1},
		"a member twice":            {in(`{"file_path":"a/main.go","file_path":"` + planted + `"}`), 1},
		"a member twice on the way": {`{"tool_input":{},"tool_input":{"file_path":"a/main.go"}}`, 1},
		"a path too long":           {writeEvent(strings.Repeat("a", 33<<10)), 1},
		"a path that leaves":        {writeEvent("../" + planted), 1},
		"a name that cannot show":   {writeEvent("a/" + planted + "\U0000FE0F.go"), 1},
		"an event too large":        {strings.Repeat(strings.Repeat(" ", 1<<20)+"\n", 33) + writeEvent("a/main.go"), 1},
		"one line too large":        {writeEvent("a/main.go") + strings.Repeat(" ", 17<<20), 1},
	} {
		code, out, diag := run(c.event)
		if code != 0 || out != "" || strings.Count(diag, "\n") != c.lines || strings.Contains(diag, planted) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 0, nothing and %d lines", name, code, out, diag, c.lines)
		}
	}
}

// TestAQueryInAHookEndsZeroWhateverIsWrong: a wrong call, a pin that is broken,
// a rulebook that cannot be read and a staged name that is refused end 0, with
// nothing of an answer and the failure on standard error. Risk: an upgrade
// renames a flag and every edit is refused, or one file stops every commit.
func TestAQueryInAHookEndsZeroWhateverIsWrong(t *testing.T) {
	t.Parallel()
	const commit = "query rules-for-files --files-from - --hook"
	check := func(name string, code int, out, diag string) {
		t.Helper()
		if code != 0 || unbannered(out) != "" || strings.Count(diag, "\n") != 1 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, diag)
		}
	}
	dir, run := eventRun(t)
	for name, line := range map[string]string{
		"an unknown flag":              hookLine + " --renamed",
		"a key that is a pointer":      "query rules-for-files --hook --file-at /a",
		"a key that is a flag":         "query rules-for-files --file-at --hook --hook",
		"a path twice":                 hookLine + " --file a/main.go",
		"json and a document":          hookLine + " --json",
		"two words at one place":       hookLine + " --answer-with hookSpecificOutput=x",
		"one word too many":            "query rules-for-files more --hook",
		"--hook=1 and an unknown flag": "query rules-for-files --hook=1 --renamed",
		"--hook=T and an unknown flag": "query rules-for-files --hook=T --renamed",
		"--json and an unknown flag":   "query rules-for-files --hook --json --renamed",
		"a size guard that is no size": hookLine + " --size-guard 0",
	} {
		code, out, diag := run(writeEvent("a/main.go"), strings.Fields(line)...)
		check(name, code, out, diag)
	}
	if code, _, _ := run("", strings.Fields("query rules-for-files --hook=false --renamed")...); code != 2 {
		t.Errorf("--hook=false is no hook: exit %d, want 2", code)
	}
	// a statement that is refused never says the event's path
	for _, sql := range []string{"SELECT nope FROM rules", "DELETE FROM rules", "SELECT 1; SELECT 2"} {
		code, out, diag := run(writeEvent("a/main.go"), append([]string{"query", sql}, strings.Fields(hookLine)[2:]...)...)
		check(sql, code, out, diag)
		if strings.Contains(diag, "main.go") {
			t.Errorf("%s: the event's path is said: %q", sql, diag)
		}
	}
	code, out, diag := run("a/main.go\na/x\U0000FE0F.go\n", strings.Fields(commit)...)
	check("a staged name that cannot be shown", code, out, diag)
	for name, broken := range map[string]map[string]string{
		"a broken pin": {".gragas/pin.json": "{"},
		"a rulebook that cannot be read": {".gragas/pin.json": `{"format":1,"rulebooks":[{"name":"my-rules","source":"book"}],"tags":[]}`,
			"book/core/base/rules/general.jsonl": "{\n"},
	} {
		writeFiles(t, dir, broken)
		for _, c := range []struct{ line, stdin string }{{commit, "a/main.go\n"}, {hookLine, writeEvent("a/main.go")}} {
			code, out, diag := run(c.stdin, strings.Fields(c.line)...)
			check(name+", "+c.line, code, out, diag)
		}
	}
}

// TestAHookGivesTheNumberOfRulesItCouldNotDecide: an answer of no row, where
// rules could not be decided, leaves standard output empty and says their
// number in one line. Risk: an agent is told nothing holds its file.
func TestAHookGivesTheNumberOfRulesItCouldNotDecide(t *testing.T) {
	t.Parallel()
	dir, run := eventRun(t)
	writeFiles(t, dir, map[string]string{
		"book/dimensions.jsonl": `{"dimension_id":"concern","description":"d","when_missing":"nothing"}
{"dimension_id":"kind","description":"d","when_missing":"warn"}
{"dimension_id":"layer","description":"d","when_missing":"nothing"}
{"dimension_id":"part","description":"d","when_missing":"nothing"}
`,
		".gragas/pin.json": onePin(`"name":"my-rules","source":"book"`, `"part:go"`),
	})
	for _, p := range []string{"a", "b", "c"} {
		writeFiles(t, dir, map[string]string{p + "/.gragas/manifest.json": `{"format":1,"parts":["go"]}` + "\n"})
	}
	args := append([]string{"query", "SELECT rule_id FROM package_rules WHERE rule_id = 'none'"}, strings.Fields(hookLine)[2:]...)
	code, out, diag := run(writeEvent("a/main.go"), args...)
	if code != 0 || out != "" || diag != "gragas: 2 rules could not be decided\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, diag)
	}
}

// TestAHooksLineMasksAListedName: the line on standard error masks a name of
// the list, as any output does. The name is made up.
func TestAHooksLineMasksAListedName(t *testing.T) {
	t.Parallel()
	dir, cfg, _ := queryProjectOver(t)
	names := filepath.Join(testenv.TempDir(t), "names")
	writeIn(t, filepath.Dir(names), "names", "zorblat\n")
	cfg.NamesFile = names
	store := hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
	code, out, diag := ranApart(t.Context(), t, cfg, dir, runStores{plain: store}, "query", "SELECT zorblat FROM rules", "--hook")
	if code != 0 || unbannered(out) != "" || strings.Count(diag, "\n") != 1 || strings.Contains(diag, "zorblat") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, diag)
	}
}

// TestAHooksDocumentMasksAListedName: the document --answer-at prints goes out
// without --json, and a name of the list in a rule's row and in the event's
// path is masked in it all the same. The name is made up. Risk: the name is put into
// an agent's context at an edit. Planted: the answer's text made before the
// mask.
func TestAHooksDocumentMasksAListedName(t *testing.T) {
	t.Parallel()
	dir, cfg, _ := queryProjectOver(t)
	names := filepath.Join(testenv.TempDir(t), "names")
	writeIn(t, filepath.Dir(names), "names", "zorblat\n")
	cfg.NamesFile = names
	// no file of the book may hold the name, so the statement joins it into each
	// rule's row
	args := append([]string{"query", "SELECT rule_id, 'zor' || 'blat' AS word FROM rules"}, strings.Fields(hookLine)[2:]...)
	store := hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
	in := strings.NewReader(writeEvent("a/zorblat.go"))
	code, out, diag := ranApart(t.Context(), t, cfg, dir, runStores{plain: store, in: in}, args...)
	// the rule and the note of the path are both there, each with its mask
	if code != 0 || !strings.Contains(out, `"additionalContext"`) || !strings.Contains(out, "go.a.1") || !strings.Contains(out, "by the path alone: a/") ||
		strings.Contains(out+diag, "zorblat") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, diag)
	}
}

// brokenStore is a store that cannot be opened, or, with fault, one that
// panics.
type brokenStore struct{ fault bool }

func (s brokenStore) Load(context.Context, []contract.Table, []port.TableCheck, []port.Definition, []model.StoreFile) (port.Rulebook, error) {
	if s.fault {
		panic(planted)
	}
	return nil, errors.New("the store cannot be opened")
}

// TestAQueryInAHookEndsZeroOverABrokenStoreAndAFault: each is one line on
// standard error, none of a panic's own text, and 0. Risk: a commit or an edit
// is stopped by a fault of gragas.
func TestAQueryInAHookEndsZeroOverABrokenStoreAndAFault(t *testing.T) {
	t.Parallel()
	dir, cfg, _ := queryProjectOver(t)
	for name, store := range map[string]port.Store{"a store that cannot be opened": brokenStore{}, "a fault": brokenStore{fault: true}} {
		for _, c := range []struct{ line, stdin string }{
			{"query rules-for-files --files-from - --hook", "a/main.go\n"},
			{hookLine, writeEvent("a/main.go")},
			{"query rules-for-files --files-from - --hook --json", "a/main.go\n"},
		} {
			code, out, diag := ranApart(t.Context(), t, cfg, dir, runStores{plain: store, in: strings.NewReader(c.stdin)}, strings.Fields(c.line)...)
			if code != 0 || unbannered(out) != "" || strings.Count(diag, "\n") != 1 || strings.Contains(diag, planted) {
				t.Errorf("%s, %s: exit %d, stdout %q, stderr %q", name, c.line, code, out, diag)
			}
		}
	}
}
