package proof_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// held fails unless err is nil where want is empty, and else a refusal that says want.
func held(t *testing.T, name string, err error, want string) {
	t.Helper()
	switch {
	case want != "":
		refused(t, name, err, want)
	case err != nil:
		t.Errorf("%s: not read: %v", name, err)
	}
}

// many is n copies of s, a comma between two.
func many(s string, n int) string {
	return strings.TrimSuffix(strings.Repeat(s+",", n), ",")
}

func runOf(commands ...string) string {
	return `{"format":1,"os":"linux","commands":[` + strings.Join(commands, ",") + `]}`
}

func commandOf(args, outputs string) string {
	return `{"tool":"shelf","version":"1","args":[` + args + `],"exit":0,"env":{},"outputs":[` + outputs + `]}`
}

// outputsOf is n outputs of size bytes each, named from the number first on.
func outputsOf(first, n, size int) string {
	out := make([]string, n)
	for i := range out {
		out[i] = `{"name":"o` + strconv.Itoa(first+i) + `","size":` + strconv.Itoa(size) + `,"sha256":"` + sum + `"}`
	}
	return strings.Join(out, ",")
}

// padded is s with spaces after its first brace, size bytes long.
func padded(s string, size int) string {
	return "{" + strings.Repeat(" ", size-len(s)) + s[1:]
}

// TestARecordedRunBounds reads run.json at each bound and one past it. Risk: a bound one too low, or none.
//
// boundary: maxRunBytes
// boundary: maxText
// boundary: maxEach
// boundary: maxTotalBytes
func TestARecordedRunBounds(t *testing.T) {
	t.Parallel()
	bare := runOf(commandOf("", ""))
	version := func(n int) string { return strings.Replace(bare, `"1"`, `"`+strings.Repeat("1", n)+`"`, 1) }
	named := func(name string) string {
		return runOf(commandOf("", strings.Replace(outputsOf(0, 1, 1), `"o0"`, `"`+name+`"`, 1)))
	}
	for name, c := range map[string]struct{ file, want string }{
		"1 MiB":            {padded(bare, 1<<20), ""},
		"over 1 MiB":       {padded(bare, 1<<20+1), "run.json is over 1 MiB"},
		"text of 1 KiB":    {runOf(commandOf(`"`+strings.Repeat("a", 1024)+`"`, "")), ""},
		"text over 1 KiB":  {runOf(commandOf(`"`+strings.Repeat("a", 1025)+`"`, "")), "commands[0].args[0]: a text over 1 KiB"},
		"version of 64":    {version(64), ""},
		"version of 65":    {version(65), "commands[0].version: not 1 to 64 letters, digits and . _ + -"},
		"name of 64":       {named(strings.Repeat("a", 64)), ""},
		"name of 65":       {named(strings.Repeat("a", 65)), "commands[0].outputs[0].name: not an output's name"},
		"64 commands":      {runOf(many(commandOf("", ""), 64)), ""},
		"65 commands":      {runOf(many(commandOf("", ""), 65)), "commands: more than 64"},
		"no command":       {runOf(), "commands: no command"},
		"64 args":          {runOf(commandOf(many(`"a"`, 64), "")), ""},
		"65 args":          {runOf(commandOf(many(`"a"`, 65), "")), "commands[0].args: more than 64"},
		"64 outputs":       {runOf(commandOf("", outputsOf(0, 64, 1))), ""},
		"65 outputs":       {runOf(commandOf("", outputsOf(0, 65, 1))), "commands[0].outputs: more than 64"},
		"64 over two":      {runOf(commandOf("", outputsOf(0, 32, 1)), commandOf("", outputsOf(32, 32, 1))), ""},
		"65 over two":      {runOf(commandOf("", outputsOf(0, 33, 1)), commandOf("", outputsOf(33, 32, 1))), "commands[1].outputs[31]: more than 64 outputs in the run"},
		"output of 16 MiB": {runOf(commandOf("", outputsOf(0, 1, 16<<20))), ""},
		"64 MiB together":  {runOf(commandOf("", outputsOf(0, 4, 16<<20))), ""},
		"over 64 MiB in two": {runOf(commandOf("", outputsOf(0, 4, 16<<20)), commandOf("", outputsOf(4, 1, 1))),
			"commands[1].outputs[0].size: the outputs are over 64 MiB together"},
	} {
		_, err := proof.ReadRecordedRun("list", []byte(c.file))
		held(t, name, err, c.want)
	}
}

// TestARecordedRunKinds gives a key another kind of value. Risk: a value of the wrong kind is taken as none.
func TestARecordedRunKinds(t *testing.T) {
	t.Parallel()
	_, err := proof.ReadRecordedRun("list", []byte(`[]`))
	refused(t, "a list as the file", err, "not an object")
	_, err = proof.ReadRecordedRun("list", []byte(runOf(`1`)))
	refused(t, "a number as a command", err, "commands[0]: not an object")
	for _, c := range []change{
		{"tool as a number", `"shelf"`, `1`, "commands[0].tool: not a text"},
		{"empty tool", `"shelf"`, `""`, "commands[0].tool: empty"},
		{"exit as a text", `"exit":0`, `"exit":"0"`, "commands[0].exit: not a whole number"},
		{"2^53", `"exit":0`, `"exit":9007199254740992`, "number too large at byte 144"},
		{"env key twice", `"TERM":"xterm"`, `"TERM":"xterm","TERM":"dumb"`, "duplicate key at byte 183"},
		{"key twice, one escaped", `"os":"linux"`, `"os":"linux","\u006fs":"linux"`, "duplicate key at byte 75"},
	} {
		_, err := proof.ReadRecordedRun("list", c.of(t, acceptedRun))
		refused(t, c.name, err, c.want)
	}
}

// recordOf is the accepted record's line 1, saying said items, and the lines.
func recordOf(said int, lines ...string) string {
	head := acceptedRecord[:strings.Index(acceptedRecord, "\n")]
	head = strings.Replace(head, `"items":1`, `"items":`+strconv.Itoa(said), 1)
	return head + "\n" + strings.Join(lines, "\n") + "\n"
}

// TestARecordedRecordBounds reads a record at each bound and one past it.
//
// boundary: maxOutputBytes
// boundary: maxItems
// boundary: maxList
func TestARecordedRecordBounds(t *testing.T) {
	t.Parallel()
	item := `{"item":"reaches","what":"a"}`
	lines := func(n int) []string { return strings.Split(strings.Repeat(item+"\n", n-1)+item, "\n") }
	paths := func(n int) string {
		return recordOf(1, `{"item":"review","by":"a","head":"a","word":"a","paths":[`+many(`"a"`, n)+`]}`)
	}
	one := recordOf(1, item)
	// The spaces go into line 2.
	sized := func(size int) string {
		return strings.Replace(one, `{"item"`, "{"+strings.Repeat(" ", size-len(one))+`"item"`, 1)
	}
	for name, c := range map[string]struct{ file, want string }{
		"16 MiB":        {sized(16 << 20), ""},
		"over 16 MiB":   {sized(16<<20 + 1), "over 16 MiB"},
		"10000 items":   {recordOf(10000, lines(10000)...), ""},
		"10001 lines":   {recordOf(10001, lines(10001)...), "more than 10000 items"},
		"10001 said":    {recordOf(10001, item), "line 1: items: more than 10000"},
		"list of 20000": {paths(20000), ""},
		"list of 20001": {paths(20001), "line 2: paths: more than 20000"},
	} {
		_, err := proof.ReadRecord("r", []byte(c.file))
		held(t, name, err, c.want)
	}
}

// TestARecordedRecordKinds gives a line or a key another kind of value.
func TestARecordedRecordKinds(t *testing.T) {
	t.Parallel()
	for _, c := range []change{
		{"form", `"form":1`, `"form":2`, "line 1: form: not 1"},
		{"line as a list", `{"item":"check"`, `[]{"item":"check"`, "line 2: bad syntax at byte 2"},
		{"no item key", `"item":"check",`, ``, "line 2: item: missing"},
		{"yes as a text", `"clean_clone":true`, `"clean_clone":"true"`, "line 1: where.clean_clone: not true or false"},
		{"id as a number", `"id":"lint"`, `"id":1`, "line 2: id: not a text"},
		{"inputs as a text", `"inputs":3`, `"inputs":"3"`, "line 2: inputs: not a whole number"},
		{"where key twice", `"run":1`, `"run":1,"run":2`, "line 1: duplicate key at byte 254"},
	} {
		_, err := proof.ReadRecord("record.jsonl", c.of(t, acceptedRecord))
		refused(t, c.name, err, c.want)
	}
	where := acceptedRecord[strings.Index(acceptedRecord, `"where":`):strings.Index(acceptedRecord, "\n")]
	_, err := proof.ReadRecord("r", []byte(strings.Replace(acceptedRecord, where, `"where":"acme"}`, 1)))
	refused(t, "where as a text", err, "line 1: where: not an object")
	_, err = proof.ReadRecord("r", []byte(recordOf(1, `[]`)))
	refused(t, "a list as a line", err, "line 2: not an object")
}
