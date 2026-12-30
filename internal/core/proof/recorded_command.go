package proof

import (
	"slices"
	"strings"
)

// commandItem is the item a project's own test writes, one for each command it started.
const commandItem = "command"

// commandKeys is the item's keys. A setting is yes or no and never its value.
func commandKeys() map[string]recordKey {
	var names []string
	for _, c := range commandCases() {
		names = append(names, c.name)
	}
	args := listKey()
	args.most = maxEach
	keys := map[string]recordKey{
		"case": wordKey(names...), "program": textKey(), "args": args,
		"stdin_tty": flagKey(), "stdout_tty": flagKey(), "stderr_tty": flagKey(),
		"width": wholeKey(), "columns": wholeKey(), "term": wordKey("dumb", "xterm", "none"),
		"ended": flagKey(), "exit": {kind: wholeKind, only: &keyValue{"ended", true}},
		"stdout": textKey(), "stderr": textKey(),
	}
	for _, s := range commandSettings() {
		keys[s] = flagKey()
	}
	return keys
}

// commandSettings is each setting a command may find in its environment, closed.
func commandSettings() []string {
	return []string{"ci", "no_color", "force_color", "colorterm", "pager"}
}

// streams is which of a command's three streams a case has at a terminal.
type streams int

const (
	noTerminal streams = iota
	allTerminal
	inAndOut
	outAtLeast
	outNotErr
	errNotOut
)

func (s streams) hold(in, out, err bool) bool {
	switch s {
	case noTerminal:
		return !in && !out && !err
	case allTerminal:
		return in && out && err
	case inAndOut:
		return in && out
	case outAtLeast:
		return out
	case outNotErr:
		return out && !err
	case errNotOut:
		return err && !out
	}
	return false
}

// arguments is what a case says of a command's arguments, beside the word it needs.
type arguments int

const (
	anyArgument arguments = iota
	noArgument
	lastWord
	lastFlag
)

// hold is whether the arguments are of their kind. What was typed wrong is the last one: a word, or a flag.
func (a arguments) hold(args []string) bool {
	switch a {
	case anyArgument:
		return true
	case noArgument:
		return len(args) == 0
	case lastWord, lastFlag:
		return len(args) > 0 && strings.HasPrefix(args[len(args)-1], "-") == (a == lastFlag)
	}
	return false
}

// commandCase is one case of the item: what its own keys have to say. A setting it does not name is not set.
type commandCase struct {
	name string
	at   streams
	args arguments
	word string
	sets []string
}

// commandCases is every case, a closed list.
func commandCases() []commandCase {
	return []commandCase{
		{"mistyped-command", noTerminal, lastWord, "", nil},
		{"mistyped-flag", noTerminal, lastFlag, "", nil},
		{"help", noTerminal, anyArgument, "--help", nil},
		{"bare", noTerminal, noArgument, "", nil},
		{"menu", inAndOut, noArgument, "", nil},
		{"terminal", allTerminal, anyArgument, "", nil},
		{"piped", noTerminal, anyArgument, "", nil},
		{"topic", noTerminal, anyArgument, "", nil},
		{"sized", outAtLeast, anyArgument, "", nil},
		{"columns", noTerminal, anyArgument, "", nil},
		{"no-color", outAtLeast, anyArgument, "", []string{"no_color", "force_color"}},
		{"dumb", outAtLeast, anyArgument, "", nil},
		{"no-color-flag", outAtLeast, anyArgument, "--no-color", nil},
		{"forced-piped", noTerminal, anyArgument, "", []string{"force_color"}},
		{"paged-failing", inAndOut, anyArgument, "", []string{"pager"}},
		{"ci", inAndOut, anyArgument, "", []string{"ci"}},
		{"accessible", inAndOut, anyArgument, "--accessible", nil},
		{"stdout-only", outNotErr, anyArgument, "", nil},
		{"stderr-only", errNotOut, anyArgument, "", nil},
		{"json", noTerminal, anyArgument, "--json", nil},
		{"json-failure", noTerminal, anyArgument, "--json", nil},
		{"version", noTerminal, anyArgument, "--version", nil},
		{"version-json", noTerminal, anyArgument, "--json", nil},
	}
}

// caseHeld refuses an item whose own keys do not say what its case says.
func (p spot) caseHeld(it RecordItem) error {
	program := it.Values.Text("program")
	if program == "" || len(program) > maxEach || strings.ContainsFunc(program, notOfAProgram) {
		return p.in("program").refuse("not 1 to 64 letters, digits and . _ -")
	}
	all := commandCases()
	at := slices.IndexFunc(all, func(c commandCase) bool { return c.name == it.Values.Text("case") })
	if at < 0 {
		return p.in("case").refuse("an unknown case")
	}
	c := all[at]
	if !c.at.hold(yes(it, "stdin_tty"), yes(it, "stdout_tty"), yes(it, "stderr_tty")) {
		return p.in("case").refuse("not the case of these three streams")
	}
	if key := c.unsaid(it); key != "" {
		return p.in(key).refuse("the case " + c.name + " says otherwise")
	}
	return nil
}

func notOfAProgram(r rune) bool { return r == '+' || !versionRune(r) }

// unsaid is the first key beside the streams that does not say what the case says, and empty where each does.
func (c commandCase) unsaid(it RecordItem) string {
	terminal := yes(it, "stdin_tty") || yes(it, "stdout_tty") || yes(it, "stderr_tty")
	term := "none"
	switch {
	case c.name == "dumb":
		term = "dumb"
	case terminal:
		term = "xterm"
	}
	args, columns := it.Values.List("args"), whole(it, "columns")
	switch {
	case it.Values.Text("term") != term:
		return "term"
	case terminal != (whole(it, "width") > 0):
		return "width"
	case c.name == "columns" && columns == 0, c.name != "columns" && c.name != "sized" && columns != 0:
		return "columns"
	case !c.args.hold(args), c.word != "" && !slices.Contains(args, c.word):
		return "args"
	}
	for _, s := range commandSettings() {
		if yes(it, s) != slices.Contains(c.sets, s) {
			return s
		}
	}
	return ""
}

// commandOutputs is the bytes of each output an item of a command names, by the output's name. read is every output of
// the run. An item names two outputs of the command that wrote the record, and no two streams share one: what another
// command of the run left is not what the test saw.
func (p spot) commandOutputs(run *RecordedRun, r *Record, read map[string][]byte) (map[string][]byte, error) {
	by, _ := run.Wrote()
	out := map[string][]byte{}
	for _, it := range r.Items {
		if it.Name != commandItem {
			continue
		}
		p.line = it.Line
		for _, key := range []string{"stdout", "stderr"} {
			name := it.Values.Text(key)
			its := slices.ContainsFunc(by.Outputs, func(o RecordedOutput) bool { return o.Name == name })
			_, twice := out[name]
			switch {
			case !its || name == recordFile:
				return nil, p.in(key).refuse("not another output of the command that wrote " + recordFile)
			case twice:
				return nil, p.in(key).refuse("an output another stream names")
			}
			out[name] = read[name]
		}
	}
	return out, nil
}
