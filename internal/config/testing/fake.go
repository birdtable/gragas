package configtest

import (
	"encoding/json"

	"github.com/birdtable/go-testkit/fake"
)

// OwnSteps builds the stand-in programs that do the steps only gragas has, the
// ones below, beside go-testkit's own: its fake.Main with a handler for each,
// from testdata/fake. A program that needs none of them is fake.Program's.
func OwnSteps() fake.Builder { return fake.From("internal/config/testing/testdata/fake") }

// Version is a step that answers --version with line and ends 0, writing a
// mark file at mark first when it is not "".
func Version(line, mark string) fake.Step {
	return custom("version", map[string]string{"Line": line, "Mark": mark})
}

// VarsTo is a step that writes the values of the named environment variables to
// the file at path, joined by "|", "unset" for one the program was not given:
// what a run was given, read where its own output is not seen, as a version
// probe's.
func VarsTo(path string, names ...string) fake.Step {
	return custom("vars-to", map[string]any{"Path": path, "Names": names})
}

// ScriptArgs is a step that writes script=<first argument> and then the other
// arguments, one to a line: what a program that is handed its script first says.
func ScriptArgs() fake.Step { return fake.Custom("script", "") }

// EmptyCwd is a step that ends the program with code 7 when the folder it runs
// in holds anything.
func EmptyCwd() fake.Step { return fake.Custom("empty-cwd", "") }

// Stdin is a step that copies the program's standard input to its stdout, to
// its end: a program that shows what it was handed to read.
func Stdin() fake.Step { return fake.Custom("stdin", "") }

// WriteUnder is a step that makes the folder the environment variable env
// names and writes text to the file name in it; the program exits 9 when
// the variable is empty or the write fails.
func WriteUnder(env, name, text string) fake.Step {
	return custom("under", map[string]any{"Env": env, "Write": name, "Text": text})
}

// StuckUnder is a step that makes the folder name in the folder the variable env
// names, puts a file in it and makes it read-only (0555), so a removal of the
// folder above it fails with "permission denied": what a program leaves that a
// run cannot clear. The program exits 9 when it cannot.
func StuckUnder(env, name string) fake.Step {
	return custom("under", map[string]any{"Env": env, "Write": name, "Text": "x", "Stuck": true})
}

// LockUnder is a step that makes the folder name in the folder the variable
// env names, waits ms milliseconds and removes it again; the program exits 3
// when the folder is already there, so two runs at once are told apart.
func LockUnder(env, name string, ms int) fake.Step {
	return custom("under", map[string]any{"Env": env, "Lock": name, "MS": ms})
}

// OnlyFirst is a step that ends the program with code 0 unless its first
// argument is word, so the steps after it are for that word alone.
func OnlyFirst(word string) fake.Step { return fake.Custom("only-first", word) }

// AppendFirst is a step that adds the program's first argument, as a line, to
// the file at path.
func AppendFirst(path string) fake.Step { return writeArgs(path, "first", true) }

// WriteArgs is a step that writes the program's arguments, one to a line, to
// the file at path.
func WriteArgs(path string) fake.Step { return writeArgs(path, "args", false) }

// WriteEnv is a step that writes the program's environment, a NAME=value to a
// line, to the file at path.
func WriteEnv(path string) fake.Step { return writeArgs(path, "env", false) }

// RunPath is a step that starts the program argv[0] names, found on PATH, with
// the arguments after it, drops its output and goes on.
func RunPath(argv ...string) fake.Step { return custom("run-path", argv) }

func writeArgs(path, what string, add bool) fake.Step {
	return custom("write-args", map[string]any{"Path": path, "What": what, "Append": add})
}

// custom is the step of testdata/fake named name, with arg as its JSON.
func custom(name string, arg any) fake.Step {
	raw, err := json.Marshal(arg)
	if err != nil {
		// Strings, numbers and booleans always marshal. A stand-in refuses a
		// step it has no handler for, so a failure would be read in that name.
		return fake.Custom(name+": "+err.Error(), "")
	}
	return fake.Custom(name, string(raw))
}
