package proof_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

// exampleRun reads one of the form's three examples and holds its one output, counted here, to it.
func exampleRun(t *testing.T, name string) (*proof.RecordedRun, error) {
	t.Helper()
	dir := filepath.Join("testdata", "recorded", name)
	file, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(filepath.Join(dir, "list.out"))
	if err != nil {
		t.Fatal(err)
	}
	run, err := proof.ReadRecordedRun(name, file)
	if err != nil {
		t.Fatalf("%s: run.json is not read: %v", name, err)
	}
	_, err = proof.HeldOutputs(name, run, []proof.FoundOutput{
		{Name: "list.out", Size: int64(len(out)), SHA256: digest.Hex(out)},
	})
	return run, err
}

// TestARecordedRunExamples reads the form's three examples of run.json. Risk: the form and the reader part ways. The
// edited output has the length it had, so only the sum can refuse it.
func TestARecordedRunExamples(t *testing.T) {
	t.Parallel()
	good, err := exampleRun(t, "good")
	if err != nil || good.Tree != "" {
		t.Errorf("good: want it read with no tree, got %q, %v", good.Tree, err)
	}
	whole, err := exampleRun(t, "whole")
	if err != nil || whole.Tree != "0123456789abcdef0123456789abcdef01234567" {
		t.Errorf("whole: want it read with its made-up tree, got %q, %v", whole.Tree, err)
	}
	_, err = exampleRun(t, "edited")
	refused(t, "edited", err, "commands[0].outputs[0].sha256: the file has another sum")
}

// refused fails unless err is a refusal that says want.
func refused(t *testing.T, name string, err error, want string) {
	t.Helper()
	var r *proof.RecordRefusal
	if err != nil && strings.Contains(err.Error(), "acme") {
		t.Errorf("%s: the refusal says a word of the file: %v", name, err)
	}
	switch {
	case !errors.As(err, &r):
		t.Errorf("%s: want a refusal, got %v", name, err)
	case r.Error() != want:
		t.Errorf("%s: refused %q, want %q", name, r.Error(), want)
	}
}

// change is a case one place away from an accepted text.
type change struct{ name, old, new, want string }

func (c change) of(t *testing.T, base string) []byte {
	t.Helper()
	if !strings.Contains(base, c.old) {
		t.Fatalf("%s: %q is not in the accepted text", c.name, c.old)
	}
	return []byte(strings.Replace(base, c.old, c.new, 1))
}

const sum = "cc60bfc6bf6f629241d3878f769521d2d9a996583c3278533e12ea72280f1cec"

const acceptedRun = `{"format":2,"tree":"0123456789abcdef0123456789abcdef01234567","os":"linux","commands":[` +
	`{"tool":"shelf","version":"1.0.0","args":["list"],"exit":0,"env":{"NO_COLOR":"1","TERM":"xterm"},` +
	`"outputs":[{"name":"list.out","size":18,"sha256":"` + sum + `"}]}]}`

// TestARecordedRunRefusals changes an accepted run.json at one place each. Risk: a file two readers read two ways, or
// one that says more than the form allows, is taken.
func TestARecordedRunRefusals(t *testing.T) {
	t.Parallel()
	if _, err := proof.ReadRecordedRun("list", []byte(acceptedRun)); err != nil {
		t.Fatalf("the accepted run is not read: %v", err)
	}
	output := `{"name":"list.out","size":18,"sha256":"` + sum + `"}`
	for _, c := range []change{
		{"unknown key", `"os":"linux"`, `"os":"linux","acme":1`, "an unknown key"},
		{"key twice", `"os":"linux"`, `"os":"linux","os":"linux"`, "duplicate key at byte 75"},
		{"key twice below", `"name":"list.out"`, `"name":"list.out","name":"list.out"`, "duplicate key at byte 214"},
		{"key in other letters", `"os":"linux"`, `"OS":"linux"`, "os: missing"},
		{"a second key in other letters", `"exit":0`, `"exit":0,"Exit":0`, "commands[0]: an unknown key"},
		{"after the object", `]}]}`, `]}]}{}`, "bad syntax at byte 304"},
		{"not UTF-8", `"shelf"`, "\"sh\xffelf\"", "bad utf-8 at byte 98"},
		{"control character", `"shelf"`, `"sh\u0007elf"`, "commands[0].tool: a control character"},
		{"NUL written as an escape", `"shelf"`, `"sh\u0000elf"`, "commands[0].tool: a control character"},
		{"half a surrogate pair", `"shelf"`, `"acme\ud800"`, "bad utf-8 at byte 100"},
		{"too deep", `["list"]`, strings.Repeat("[", 2000) + strings.Repeat("]", 2000), "too deep at byte 637"},
		{"number with a point", `"size":18`, `"size":18.0`, "a number that is not plain digits at byte 221"},
		{"negative number", `"exit":0`, `"exit":-0`, "a number that is not plain digits at byte 144"},
		{"format", `"format":2`, `"format":1`, "format: not 2"},
		{"empty tree", `"0123456789abcdef0123456789abcdef01234567"`, `""`, "tree: not 40 or 64 small hex digits"},
		{"os", `"linux"`, `"acme"`, "os: not linux, darwin or windows"},
		{"a key beside the commands", `,"commands":[`, `,"commands":[],"acme":[`, "an unknown key"},
		{"must list missing", `"args":["list"],`, ``, "commands[0].args: missing"},
		{"must list null", `"args":["list"]`, `"args":null`, "commands[0].args: not a list"},
		{"version", `"1.0.0"`, `"1 0"`, "commands[0].version: not 1 to 64 letters, digits and . _ + -"},
		{"env name", `"NO_COLOR":"1"`, `"ACME":"1"`, "commands[0].env: an unknown key"},
		{"env word", `"xterm"`, `"acme"`, "commands[0].env.TERM: not one of dumb, xterm"},
		{"device name", `"list.out"`, `"nul.out"`, "commands[0].outputs[0].name: not an output's name"},
		{"capital name", `"list.out"`, `"List.out"`, "commands[0].outputs[0].name: not an output's name"},
		{"run.json as output", `"list.out"`, `"run.json"`, "commands[0].outputs[0].name: not an output's name"},
		{"two dots", `"list.out"`, `"a.b.out"`, "commands[0].outputs[0].name: not an output's name"},
		{"same name twice", output, output + "," + output, "commands[0].outputs[1].name: a second output of this name"},
		{"output too large", `"size":18`, `"size":16777217`, "commands[0].outputs[0].size: an output over 16 MiB"},
		{"short sum", sum, sum[1:], "commands[0].outputs[0].sha256: not 64 small hex digits"},
	} {
		_, err := proof.ReadRecordedRun("list", c.of(t, acceptedRun))
		refused(t, c.name, err, c.want)
	}
	_, err := proof.ReadRecordedRun("list", append([]byte(acceptedRun), make([]byte, 1<<20)...))
	refused(t, "too large", err, "run.json is over 1 MiB")
	_, err = proof.ReadRecordedRun("Acme", []byte(acceptedRun))
	refused(t, "run's name", err, "not a run's name")
}

// TestARecordedRunOutputs holds found files to a run. Risk: an output that was changed, taken away or laid beside the
// others is judged, or the refusal says the file's name.
func TestARecordedRunOutputs(t *testing.T) {
	t.Parallel()
	run, err := proof.ReadRecordedRun("list", []byte(acceptedRun))
	if err != nil {
		t.Fatal(err)
	}
	there := proof.FoundOutput{Name: "list.out", Size: 18, SHA256: sum}
	longer := there
	longer.Size = 19
	for name, c := range map[string]struct {
		found        []proof.FoundOutput
		want, output string
	}{
		"missing":   {nil, "commands[0].outputs[0]: no file of this output", "list.out"},
		"size":      {[]proof.FoundOutput{longer}, "commands[0].outputs[0].size: the file has another size", "list.out"},
		"not named": {[]proof.FoundOutput{there, {Name: "acme"}}, "a file run.json does not name", "acme"},
		"twice":     {[]proof.FoundOutput{there, there}, "one file found twice", "list.out"},
	} {
		_, err := proof.HeldOutputs("list", run, c.found)
		refused(t, name, err, c.want)
		var r *proof.RecordRefusal
		if errors.As(err, &r) && r.Output != c.output {
			t.Errorf("%s: the refusal's output is %q, want %q", name, r.Output, c.output)
		}
	}
}

const commit = `"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`

// The form's two examples of a record; a job is its check run's number.
const acceptedRecord = `{"form":1,"kind":"gate","id":"r-1","items":1,` + commit + `,"began":"2030-01-02T03:04:05Z",` +
	`"ended":"2030-01-02T03:09:05Z","result":"pass","where":{"host":"hosted","repository":"owner/repo",` +
	`"workflow":"ci.yml","run":1,"attempt":1,"job":"1","clean_clone":true,"network_after_deps":"blocked"}}
{"item":"check","id":"lint","tier":"full","scope":"whole","result":"pass","inputs":3,"system":"linux"}
`

// TestARecordedRecordRefusals reads the accepted record and changes it at one place each.
func TestARecordedRecordRefusals(t *testing.T) {
	t.Parallel()
	r, err := proof.ReadRecord("record.jsonl", []byte(acceptedRecord))
	if err != nil || len(r.Items) != 1 || r.Items[0].Values.Text("id") != "lint" || r.Where.Text("job") != "1" {
		t.Fatalf("the accepted record is not read as written: %+v, %v", r, err)
	}
	line := `{"item":"check","id":"lint","tier":"full","scope":"whole","result":"pass","inputs":3,"system":"linux"}`
	for _, c := range []change{
		{"the form's refused one", `"item":"check"`, `"item":"chek"`, "line 2: item: an unknown item"},
		{"unknown item", `"item":"check"`, `"item":"acme"`, "line 2: item: an unknown item"},
		{"unknown key", `"inputs":3`, `"inputs":3,"acme":1`, "line 2: an unknown key"},
		{"key in other letters", `"id":"lint"`, `"ID":"lint"`, "line 2: id: missing"},
		{"key twice in a line", `"id":"lint"`, `"id":"lint","id":"acme"`, "line 2: duplicate key at byte 28"},
		{"two objects on a line", line, line + "{}", "line 2: bad syntax at byte 102"},
		{"word", `"tier":"full"`, `"tier":"acme"`, "line 2: tier: not one of fast, land, full, release"},
		{"kind", `"kind":"gate"`, `"kind":"acme"`, "line 1: kind: not one of gate, land, release, test"},
		{"a line too many", line, line + "\n" + line, "line 1: items: not the number of lines that follow"},
		{"no item", `"items":1`, `"items":0`, "line 1: items: not the number of lines that follow"},
		{"commit", commit, `"commit":"--acme"`, "line 1: commit: not 40 or 64 small hex digits"},
		{"job by name", `"job":"1"`, `"job":"acme"`, "line 1: where.job: not a number written as text"},
		{"hosted key missing", `"attempt":1,`, ``, "line 1: where.attempt: missing"},
		{"hosted key when local", `"host":"hosted"`, `"host":"local"`, "line 1: where.attempt: stands only with another value of host"},
		{"where missing", `,"where":`, `,"acme":`, "line 1: where: missing"},
	} {
		_, err := proof.ReadRecord("record.jsonl", c.of(t, acceptedRecord))
		refused(t, c.name, err, c.want)
	}
	head := acceptedRecord[:strings.Index(acceptedRecord, "\n")+1]
	_, err = proof.ReadRecord("record.jsonl", []byte(strings.Replace(head, `"items":1`, `"items":0`, 1)))
	refused(t, "a record with no item", err, "line 1: items: no item")
}

// TestARecordedRecordItems holds the rows of items that stand only in a test's record: the kind of record,
// how often, the words.
func TestARecordedRecordItems(t *testing.T) {
	t.Parallel()
	record := func(kind string, lines ...string) []byte {
		head := acceptedRecord[:strings.Index(acceptedRecord, "\n")]
		head = strings.Replace(head, `"kind":"gate"`, `"kind":"`+kind+`"`, 1)
		head = strings.Replace(head, `"items":1`, `"items":`+string(rune('0'+len(lines))), 1)
		return []byte(head + "\n" + strings.Join(lines, "\n") + "\n")
	}
	digest := `"sha256:` + sum + `"`
	before := `{"item":"before","state":` + digest + `}`
	probe := `{"item":"probe","from":"own","method":"POST","route":"/a","status":200}`
	migration := func(path string) string { return `{"item":"migration","path":"` + path + `","file":` + digest + `}` }
	query := `{"item":"query","query":"names","file":` + digest + `,"rows":0,"planted":1}`
	for name, lines := range map[string][]string{
		"probes": {probe, probe}, "two migrations": {migration("a.sql"), migration("b.sql")}, "one of each": {before, query},
	} {
		if _, err := proof.ReadRecord("r", record("test", lines...)); err != nil {
			t.Errorf("%s: not read: %v", name, err)
		}
	}
	for name, c := range map[string]struct {
		kind  string
		lines []string
		want  string
	}{
		"gate record": {"gate", []string{before}, "line 2: item: stands only in a record of kind test"},
		"twice":       {"test", []string{before, before}, "line 3: item: a second item where one may be"},
		"same path":   {"test", []string{migration("a.sql"), migration("a.sql")}, "line 3: item: a second item where one may be"},
		"same query":  {"test", []string{query, query}, "line 3: item: a second item where one may be"},
		"query's name": {"test", []string{strings.Replace(query, "names", "acme", 1)},
			"line 2: query: not one of names, checks, mandatory-columns, primary-keys, references, audit-columns, one-of-several-kinds"},
		"route with a query": {"test", []string{strings.Replace(probe, "/a", "/a?acme", 1)}, "line 2: route: holds a query"},
		"not a digest":       {"test", []string{`{"item":"before","state":"acme"}`}, "line 2: state: not a digest, sha256: and 64 small hex digits"},
	} {
		_, err := proof.ReadRecord("r", record(c.kind, c.lines...))
		refused(t, name, err, c.want)
	}
}

// TestARecordHoldsOneBaseOnePlanOneTrainAndOneTag: one of each stands in a record of a landing, and a second is refused.
//
// Risk: two bases in one record, and a rule judged by the one that suits it.
func TestARecordHoldsOneBaseOnePlanOneTrainAndOneTag(t *testing.T) {
	t.Parallel()
	digest := `"sha256:` + sum + `"`
	items := []string{
		`{"item":"base","ref":"main","planned":"a","tip":"a"}`,
		`{"item":"plan","changes":["a"],"rules":` + digest + `,"result":"a","hash":` + digest + `}`,
		`{"item":"train","members":["a"],"tree":"a"}`,
		`{"item":"tag","name":"v1","tree":"a","cites":"a"}`,
	}
	record := func(lines ...string) []byte {
		head := acceptedRecord[:strings.Index(acceptedRecord, "\n")]
		head = strings.Replace(head, `"items":1`, `"items":`+string(rune('0'+len(lines))), 1)
		return []byte(head + "\n" + strings.Join(lines, "\n") + "\n")
	}
	if _, err := proof.ReadRecord("r", record(items...)); err != nil {
		t.Errorf("one of each: not read: %v", err)
	}
	for _, item := range items {
		_, err := proof.ReadRecord("r", record(item, item))
		refused(t, item, err, "line 3: item: a second item where one may be")
	}
}

func FuzzARecordedRun(f *testing.F) {
	f.Add([]byte(acceptedRun))
	f.Add([]byte(acceptedTerminalRun))
	f.Fuzz(func(t *testing.T, b []byte) {
		run, err := proof.ReadRecordedRun("list", b)
		if (run == nil) == (err == nil) {
			t.Fatalf("a run and a refusal, or neither: %+v, %v", run, err)
		}
	})
}

func FuzzARecordedRecord(f *testing.F) {
	f.Add([]byte(acceptedRecord))
	f.Fuzz(func(t *testing.T, b []byte) {
		r, err := proof.ReadRecord("record.jsonl", b)
		if (r == nil) == (err == nil) {
			t.Fatalf("a record and a refusal, or neither: %+v, %v", r, err)
		}
	})
}
