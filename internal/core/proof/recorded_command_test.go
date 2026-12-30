package proof_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// commandLine is a good item of the case name, its two outputs named after n, with more laid over its keys. A nil
// takes a key out.
func commandLine(t *testing.T, name string, n int, more map[string]any) string {
	t.Helper()
	keys := map[string]any{
		"item": "command", "program": "shelf", "args": []string{"list"},
		"stdin_tty": false, "stdout_tty": false, "stderr_tty": false, "width": 0, "columns": 0, "term": "none",
		"ci": false, "no_color": false, "force_color": false, "colorterm": false, "pager": false,
		"ended": true, "exit": 0, "stdout": "c" + strconv.Itoa(n) + ".out", "stderr": "c" + strconv.Itoa(n) + ".err",
	}
	keys["case"] = name
	own, ok := caseKeys()[name]
	if !ok {
		t.Fatalf("%s: no case", name)
	}
	maps.Copy(keys, own)
	maps.Copy(keys, more)
	maps.DeleteFunc(keys, func(_ string, v any) bool { return v == nil })
	b, err := json.Marshal(keys)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// caseKeys is every case of the form with the keys it has to say, beside what a command with no terminal says.
func caseKeys() map[string]map[string]any {
	at := func(in, out, err bool, more map[string]any) map[string]any {
		keys := map[string]any{"stdin_tty": in, "stdout_tty": out, "stderr_tty": err, "width": 80, "term": "xterm"}
		maps.Copy(keys, more)
		return keys
	}
	args := func(words ...string) map[string]any { return map[string]any{"args": append([]string{}, words...)} }
	return map[string]map[string]any{
		"mistyped-command": args("lsit"), "mistyped-flag": args("list", "--al"), "help": args("list", "--help"),
		"bare": args(), "piped": nil, "topic": args("help", "list"), "columns": {"columns": 40},
		"forced-piped": {"force_color": true}, "json": args("list", "--json"), "json-failure": args("lsit", "--json"),
		"version": args("--version"), "version-json": args("version", "--json"),
		"menu": at(true, true, false, args()), "terminal": at(true, true, true, nil), "sized": at(false, true, false, nil),
		"no-color": at(false, true, false, map[string]any{"no_color": true, "force_color": true}),
		"dumb":     at(false, true, false, map[string]any{"term": "dumb"}), "no-color-flag": at(false, true, false, args("list", "--no-color")),
		"paged-failing": at(true, true, false, map[string]any{"pager": true}), "ci": at(true, true, false, map[string]any{"ci": true}),
		"accessible":  at(true, true, false, args("add", "--accessible")),
		"stdout-only": at(true, true, false, nil), "stderr-only": at(true, false, true, nil),
	}
}

// TestARecordedCommandIsReadInEachCase reads one item of each case, all in one record, and none in a gate's record.
func TestARecordedCommandIsReadInEachCase(t *testing.T) {
	t.Parallel()
	names := slices.Sorted(maps.Keys(caseKeys()))
	if len(names) != 23 {
		t.Fatalf("%d cases, want the form's 23", len(names))
	}
	var lines []string
	for n, name := range names {
		line := commandLine(t, name, n, nil)
		held(t, name, readItems("test", line), "")
		lines = append(lines, line)
	}
	held(t, "all in one record", readItems("test", lines...), "")
	held(t, "a gate's record", readItems("gate", lines[0]), "line 2: item: stands only in a record of kind test")
	held(t, "one that did not end", readItems("test", commandLine(t, "menu", 0, map[string]any{"ended": false, "exit": nil})), "")
	held(t, "a width and its setting", readItems("test", commandLine(t, "sized", 0, map[string]any{"columns": 40})), "")
}

// TestARecordedCommandSaysWhatItsCaseSays turns one key of a case at a time. Risk: a run at no terminal is judged as
// one at a terminal.
func TestARecordedCommandSaysWhatItsCaseSays(t *testing.T) {
	t.Parallel()
	const streams = "line 2: case: not the case of these three streams"
	says := func(key, name string) string { return "line 2: " + key + ": the case " + name + " says otherwise" }
	for name, own := range caseKeys() {
		turned := map[string]map[string]any{
			"ci": {"ci": own["ci"] == nil}, "no_color": {"no_color": own["no_color"] == nil},
			"force_color": {"force_color": own["force_color"] == nil}, "pager": {"pager": own["pager"] == nil},
			"colorterm": {"colorterm": true},
		}
		if own["width"] == nil {
			turned["width"] = map[string]any{"width": 80}
			turned["term"] = map[string]any{"term": "xterm"}
		} else {
			turned["width"] = map[string]any{"width": 0}
			turned["term"] = map[string]any{"term": "none"}
		}
		switch name {
		case "sized":
		case "columns":
			turned["columns"] = map[string]any{"columns": 0}
		default:
			turned["columns"] = map[string]any{"columns": 40}
		}
		for key, more := range turned {
			held(t, name+" with another "+key, readItems("test", commandLine(t, name, 0, more)), says(key, name))
		}
		more := map[string]any{"stdin_tty": false, "stdout_tty": false, "stderr_tty": false}
		if own["width"] == nil {
			more["stdout_tty"] = true
		}
		held(t, name+" at other streams", readItems("test", commandLine(t, name, 0, more)), streams)
	}
	for name, all := range map[string][][]string{
		"mistyped-command": {{}, {"--al"}, {"lsit", "--al"}}, "mistyped-flag": {{}, {"lsit"}, {"--al", "list"}},
		"bare": {{"list"}}, "menu": {{"list"}}, "help": {{"help"}},
		"no-color-flag": {{"list"}}, "accessible": {{"add"}}, "json": {{"list"}}, "json-failure": {{"list"}},
		"version": {{"version"}}, "version-json": {{"version"}},
	} {
		for _, words := range all {
			line := commandLine(t, name, 0, map[string]any{"args": words})
			held(t, name+" with "+strings.Join(words, " "), readItems("test", line), says("args", name))
		}
	}
	for name, more := range map[string]map[string]any{
		"terminal": {"stderr_tty": false}, "menu": {"stdin_tty": false}, "paged-failing": {"stdin_tty": false},
		"ci": {"stdin_tty": false}, "accessible": {"stdin_tty": false},
		"stdout-only": {"stderr_tty": true}, "stderr-only": {"stdout_tty": true},
	} {
		held(t, name+" with one stream turned", readItems("test", commandLine(t, name, 0, more)), streams)
	}
}

// TestARecordedCommandValues holds each key to its kind and its bound.
func TestARecordedCommandValues(t *testing.T) {
	t.Parallel()
	words := func(n int) []string { return slices.Repeat([]string{"a"}, n) }
	for _, c := range []struct {
		name string
		more map[string]any
		want string
	}{
		{"64 arguments", map[string]any{"args": words(64)}, ""},
		{"65 arguments", map[string]any{"args": words(65)}, "args: more than 64"},
		{"a long argument", map[string]any{"args": []string{strings.Repeat("a", 1025)}}, "args[0]: a text over 1 KiB"},
		{"a control character", map[string]any{"args": []string{"acme\x1b"}}, "args[0]: a control character"},
		{"64 letters", map[string]any{"program": strings.Repeat("a", 64)}, ""},
		{"65 letters", map[string]any{"program": strings.Repeat("a", 65)}, "program: not 1 to 64 letters, digits and . _ -"},
		{"no program", map[string]any{"program": ""}, "program: not 1 to 64 letters, digits and . _ -"},
		{"a program's path", map[string]any{"program": "bin/acme"}, "program: not 1 to 64 letters, digits and . _ -"},
		{"a plus", map[string]any{"program": "acme+"}, "program: not 1 to 64 letters, digits and . _ -"},
		{"a setting's value", map[string]any{"pager": "acme"}, "pager: not true or false"},
		{"a third setting", map[string]any{"acme": true}, "an unknown key"},
		{"another term", map[string]any{"term": "acme"}, "term: not one of dumb, xterm, none"},
		{"ended with no exit", map[string]any{"exit": nil}, "exit: missing"},
		{"no setting named", map[string]any{"ci": nil}, "ci: missing"},
	} {
		want := c.want
		if want != "" {
			want = "line 2: " + want
		}
		held(t, c.name, readItems("test", commandLine(t, "piped", 0, c.more)), want)
	}
	err := readItems("test", strings.Replace(commandLine(t, "piped", 0, nil), `"piped"`, `"acme"`, 1))
	if err == nil || !strings.HasPrefix(err.Error(), "line 2: case: not one of mistyped-command, ") {
		t.Errorf("a case the form does not have: %v", err)
	}
}

// TestARecordedCommandNamesItsOwnOutputs opens a run whose item names its outputs, and one fault at a time. Risk: a
// rule is judged by what another command printed.
func TestARecordedCommandNamesItsOwnOutputs(t *testing.T) {
	t.Parallel()
	first, second := commandLine(t, "piped", 0, nil), commandLine(t, "help", 1, nil)
	for _, c := range []struct {
		name string
		more map[string]any
		want string
	}{
		{"two items with four outputs", nil, ""},
		{"an output that is not there", map[string]any{"stdout": "acme.out"}, "line 3: stdout: not another output of the command that wrote record.jsonl"},
		{"the record itself", map[string]any{"stderr": "record.jsonl"}, "line 3: stderr: not another output of the command that wrote record.jsonl"},
		{"another command's output", map[string]any{"stdout": "other.out"}, "line 3: stdout: not another output of the command that wrote record.jsonl"},
		{"one output for both streams", map[string]any{"stderr": "c1.out"}, "line 3: stderr: an output another stream names"},
		{"another item's output", map[string]any{"stdout": "c0.out"}, "line 3: stdout: an output another stream names"},
	} {
		line := second
		if c.more != nil {
			line = commandLine(t, "help", 1, c.more)
		}
		record := strings.Replace(recordOf(2, first, line), `"kind":"gate"`, `"kind":"test"`, 1)
		files := runFolder(t, "cases", map[string]string{
			"record.jsonl": record, "c0.out": "a\n", "c0.err": "", "c1.out": "b\n", "c1.err": "", "other.out": "x\n",
		})
		at := proof.RunsDir + "/cases/run.json"
		files[at] = apart(t, files[at], "other.out")
		runs, err := opened(t, joined(files), nil)
		if err != nil || len(runs) != 1 {
			t.Fatalf("%s: %d runs and %v, want one", c.name, len(runs), err)
		}
		held(t, c.name, runs[0].Err, c.want)
	}
}

// apart gives the output name of the one command in run to a second command.
func apart(t *testing.T, run, name string) string {
	t.Helper()
	var doc struct {
		Format   int              `json:"format"`
		OS       string           `json:"os"`
		Commands []map[string]any `json:"commands"`
	}
	if err := json.Unmarshal([]byte(run), &doc); err != nil {
		t.Fatal(err)
	}
	all, ok := doc.Commands[0]["outputs"].([]any)
	if !ok {
		t.Fatal("the command has no outputs")
	}
	is := func(o any) bool { m, ok := o.(map[string]any); return ok && m["name"] == name }
	at := slices.IndexFunc(all, is)
	if at < 0 {
		t.Fatalf("no output %s", name)
	}
	other := maps.Clone(doc.Commands[0])
	other["outputs"] = []any{all[at]}
	doc.Commands[0]["outputs"] = slices.Delete(slices.Clone(all), at, at+1)
	doc.Commands = append(doc.Commands, other)
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
