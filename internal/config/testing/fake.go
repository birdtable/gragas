package configtest

import (
	"encoding/json"

	"github.com/birdtable/go-testkit/fake"
)

// OwnSteps builds the stand-in programs that do the steps only gragas has, the
// ones below, beside go-testkit's own: its fake.Main with a handler for each,
// from testdata/fake, built once for the test binary's run, whoever asks. A
// program that needs none of them is go-testkit's fake.Program's. It is a
// function, so no package-level variable builds a stand-in before TestMain.
func OwnSteps() fake.Builder { return fake.From("internal/config/testing/testdata/fake") }

// custom is the Custom step of testdata/fake named name, with arg as its JSON.
func custom(name string, arg any) fake.Step {
	raw, err := json.Marshal(arg)
	if err != nil {
		raw = nil // no argument marshals this way; the stand-in refuses an empty one, with code 125
	}
	return fake.Custom(name, string(raw))
}

// Version is a step that answers --version with line and ends 0, writing a
// mark file at mark first when it is not "".
func Version(line, mark string) fake.Step {
	return custom("version", map[string]string{"Line": line, "Mark": mark})
}

// VarsTo is a step that writes the values of the named environment variables,
// joined by "|", to the file at path: what a run was given, read where its own
// output is not seen, as a version probe's.
func VarsTo(path string, names ...string) fake.Step {
	return custom("vars-to", map[string]any{"Path": path, "Names": names})
}

// NamedFile is a step that writes the value of the environment variable name
// and, on the lines after it, the text of the file it names: a file read while
// the run that was given it still runs.
func NamedFile(name string) fake.Step { return custom("named-file", map[string]string{"Name": name}) }

// ScriptArgs is a step that writes script=<first argument> and then the other
// arguments, one to a line: what a program that is handed its script first says.
func ScriptArgs() fake.Step { return fake.Custom("script", "") }

// EmptyCwd is a step that ends the program with code 7 when the folder it runs
// in holds anything.
func EmptyCwd() fake.Step { return fake.Custom("empty-cwd", "") }

// Stdin is a step that copies the program's standard input to its stdout, to
// its end: a program that shows what it was handed to read.
func Stdin() fake.Step { return fake.Custom("stdin", "") }

// under is the arguments of the step of that name in testdata/fake.
type under struct {
	Env, Write, Text, Lock string
	MS                     int
	Stuck                  bool
}

// WriteUnder is a step that makes the folder the environment variable env
// names and writes text to the file name in it; the program exits 9 when
// the variable is empty or the write fails.
func WriteUnder(env, name, text string) fake.Step {
	return custom("under", under{Env: env, Write: name, Text: text})
}

// StuckUnder is a step that makes the folder name in the folder the variable env
// names, puts a file in it and makes it read-only (0555), so a removal of the
// folder above it fails with "permission denied": what a program leaves that a
// run cannot clear. The program exits 9 when it cannot.
func StuckUnder(env, name string) fake.Step {
	return custom("under", under{Env: env, Write: name, Text: "x", Stuck: true})
}

// LockUnder is a step that makes the folder name in the folder the variable
// env names, waits ms milliseconds and removes it again; the program exits 3
// when the folder is already there, so two runs at once are told apart.
func LockUnder(env, name string, ms int) fake.Step {
	return custom("under", under{Env: env, Lock: name, MS: ms})
}

// OnlyFirst is a step that ends the program with code 0 unless its first
// argument is word, so the steps after it are for that argument alone.
func OnlyFirst(word string) fake.Step { return fake.Custom("only-first", word) }

// writeArgs is the step that writes what of the program's run to the file at path.
func writeArgs(path, what string, appended bool) fake.Step {
	return custom("write-args", map[string]any{"Path": path, "What": what, "Append": appended})
}

// WriteArgs is a step that writes the program's arguments to the file at path.
func WriteArgs(path string) fake.Step { return writeArgs(path, "args", false) }

// WriteEnv is a step that writes the program's environment to the file at path.
func WriteEnv(path string) fake.Step { return writeArgs(path, "env", false) }

// AppendFirst is a step that appends the program's first argument to the file at path.
func AppendFirst(path string) fake.Step { return writeArgs(path, "first", true) }

// RunPath is a step that runs the program found on PATH by argv's first word,
// with the other words, its output dropped.
func RunPath(argv ...string) fake.Step { return custom("run-path", argv) }

// ExecInstead is a step that runs the program at argv's first word with the
// other words, on the stand-in's standard streams and without the stand-in's
// own arguments, which fake.Exec would add. A code other than 0 ends the
// stand-in with it.
func ExecInstead(argv ...string) fake.Step { return custom("exec-instead", argv) }
