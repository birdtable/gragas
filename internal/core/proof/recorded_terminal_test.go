package proof_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

const atTerminal = `"terminal":{"cols":80,"rows":24,"streams":["stdin","stdout","stderr"]}`

// acceptedTerminalRun is the form's example of a run at a terminal.
const acceptedTerminalRun = `{"format":2,"os":"linux","commands":[` +
	`{"tool":"shelf","version":"1.0.0","args":["list"],"exit":0,"env":{"NO_COLOR":"1","TERM":"xterm"},` + atTerminal + `,` +
	`"outputs":[{"name":"screen.out","size":20,"sha256":"c6ab9e3ffbc975791e716c8770d3149841d15cb6677fc7789b937a3ce7d98f15"}]}]}`

// TestARecordedRunAtATerminal reads the form's example of one. Risk: a line's CR LF is rewritten on the way, or a run
// at a terminal is read as piped.
func TestARecordedRunAtATerminal(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("testdata", "recorded", "terminal")
	file, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(file)); got != acceptedTerminalRun {
		t.Errorf("the example is not the text the refusals are made from: %s", got)
	}
	screen, err := os.ReadFile(filepath.Join(dir, "screen.out"))
	if err != nil {
		t.Fatal(err)
	}
	if string(screen) != "notes  3\r\nplans  1\r\n" {
		t.Errorf("screen.out is %q, want each line ended by CR LF", screen)
	}
	run, err := proof.ReadRecordedRun("terminal", file)
	if err != nil {
		t.Fatalf("not read: %v", err)
	}
	if _, err := proof.HeldOutputs("terminal", run, []proof.FoundOutput{
		{Name: "screen.out", Size: int64(len(screen)), SHA256: digest.Hex(screen)},
	}); err != nil {
		t.Errorf("the output is not held: %v", err)
	}
	at := run.Commands[0].Terminal
	if at == nil || at.Cols != 80 || at.Rows != 24 || !slices.Equal(at.Streams, []string{"stdin", "stdout", "stderr"}) {
		t.Errorf("terminal: got %+v, want 80 by 24 with all three streams", at)
	}
	piped, err := proof.ReadRecordedRun("list", []byte(acceptedRun))
	if err != nil || piped.Commands[0].Terminal != nil {
		t.Errorf("a run that says no terminal: want it read as piped, got %+v, %v", piped, err)
	}
}

// TestARecordedTerminalAndEnvironment changes the accepted run at one place each: the ends of each range are read, and
// one past them is refused. Risk: a judge builds on a width, a stream or a variable that nobody recorded.
//
// boundary: maxSide
func TestARecordedTerminalAndEnvironment(t *testing.T) {
	t.Parallel()
	const (
		env     = `"env":{"NO_COLOR":"1","TERM":"xterm"}`
		streams = `["stdin","stdout","stderr"]`
		size    = "not a whole number from 1 to 65535"
		columns = "commands[0].env.COLUMNS: not a whole number from 1 to 65535 with no sign and no leading zero"
		order   = "commands[0].terminal.streams: not stdin, stdout and stderr in this order, none twice"
		noTerm  = "commands[0].env.TERM: missing with stdout or stderr at a terminal"
	)
	for _, c := range []change{
		{"format 1", `"format":2`, `"format":1`, "format: not 2"},
		{"format 3", `"format":2`, `"format":3`, "format: not 2"},

		{"no terminal", atTerminal + ",", ``, ""},
		{"terminal null", atTerminal, `"terminal":null`, "commands[0].terminal: not an object"},
		{"no cols", `"cols":80,`, ``, "commands[0].terminal.cols: missing"},
		{"no rows", `"rows":24,`, ``, "commands[0].terminal.rows: missing"},
		{"no streams", `,"streams":` + streams, ``, "commands[0].terminal.streams: missing"},
		{"a key more", `"rows":24`, `"rows":24,"acme":1`, "commands[0].terminal: an unknown key"},

		{"cols 1", `"cols":80`, `"cols":1`, ""},
		{"cols 65535", `"cols":80`, `"cols":65535`, ""},
		{"cols 0", `"cols":80`, `"cols":0`, "commands[0].terminal.cols: " + size},
		{"cols 65536", `"cols":80`, `"cols":65536`, "commands[0].terminal.cols: " + size},
		{"cols as text", `"cols":80`, `"cols":"80"`, "commands[0].terminal.cols: " + size},
		{"rows 65535", `"rows":24`, `"rows":65535`, ""},
		{"rows 0", `"rows":24`, `"rows":0`, "commands[0].terminal.rows: " + size},
		{"rows 65536", `"rows":24`, `"rows":65536`, "commands[0].terminal.rows: " + size},

		{"one stream", streams, `["stderr"]`, ""},
		{"first and last", streams, `["stdin","stderr"]`, ""},
		{"empty list", streams, `[]`, "commands[0].terminal.streams: no stream"},
		{"streams null", streams, `null`, "commands[0].terminal.streams: not a list"},
		{"a stream twice", streams, `["stdout","stdout"]`, order},
		{"another order", streams, `["stdout","stdin"]`, order},
		{"unknown stream", streams, `["stdin","acme"]`, order},
		{"four streams", streams, `["stdin","stdout","stderr","stderr"]`, "commands[0].terminal.streams: more than 3"},

		{"all five", env, `"env":{"CI":"1","CLICOLOR_FORCE":"1","COLUMNS":"80","NO_COLOR":"1","TERM":"dumb"}`, ""},
		{"COLUMNS 1", env, `"env":{"COLUMNS":"1","TERM":"xterm"}`, ""},
		{"COLUMNS 65535", env, `"env":{"COLUMNS":"65535","TERM":"xterm"}`, ""},
		{"COLUMNS 080", env, `"env":{"COLUMNS":"080","TERM":"xterm"}`, columns},
		{"COLUMNS +80", env, `"env":{"COLUMNS":"+80","TERM":"xterm"}`, columns},
		{"COLUMNS -80", env, `"env":{"COLUMNS":"-80","TERM":"xterm"}`, columns},
		{"COLUMNS 0", env, `"env":{"COLUMNS":"0","TERM":"xterm"}`, columns},
		{"COLUMNS 65536", env, `"env":{"COLUMNS":"65536","TERM":"xterm"}`, columns},
		{"COLUMNS past any number", env, `"env":{"COLUMNS":"99999999999999999999","TERM":"xterm"}`, columns},
		{"COLUMNS empty", env, `"env":{"COLUMNS":"","TERM":"xterm"}`, columns},
		{"COLUMNS a word", env, `"env":{"COLUMNS":"acme","TERM":"xterm"}`, columns},
		{"COLUMNS a number", env, `"env":{"COLUMNS":80,"TERM":"xterm"}`, "commands[0].env.COLUMNS: not a text"},
		{"CI true", env, `"env":{"CI":"true","TERM":"xterm"}`, "commands[0].env.CI: not one of 1"},
		{"CLICOLOR_FORCE 0", env, `"env":{"CLICOLOR_FORCE":"0","TERM":"xterm"}`, "commands[0].env.CLICOLOR_FORCE: not one of 1"},
		{"NO_COLOR a word", env, `"env":{"NO_COLOR":"acme","TERM":"xterm"}`, "commands[0].env.NO_COLOR: not one of 1"},
		{"another force variable", env, `"env":{"FORCE_COLOR":"1","TERM":"xterm"}`, "commands[0].env: an unknown key"},

		{"stdout with no TERM", env + `,"terminal":{"cols":80,"rows":24,"streams":` + streams,
			`"env":{},"terminal":{"cols":80,"rows":24,"streams":["stdout"]`, noTerm},
		{"stderr with no TERM", env + `,"terminal":{"cols":80,"rows":24,"streams":` + streams,
			`"env":{},"terminal":{"cols":80,"rows":24,"streams":["stderr"]`, noTerm},
		{"stdin alone with no TERM", env + `,"terminal":{"cols":80,"rows":24,"streams":` + streams,
			`"env":{},"terminal":{"cols":80,"rows":24,"streams":["stdin"]`, ""},
	} {
		_, err := proof.ReadRecordedRun("terminal", c.of(t, acceptedTerminalRun))
		held(t, c.name, err, c.want)
	}
}
