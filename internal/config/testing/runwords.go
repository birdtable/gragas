package configtest

import (
	"os/exec"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
)

// wordsTimeout bounds one command a test runs by its words.
const wordsTimeout = time.Minute

// wordsOutput caps each stream of one command a test runs by its words.
const wordsOutput = 1 << 20

// RunWords runs the command argv is, its first word found on the PATH and the
// others its arguments, as a shell runs a line it read those words from, and
// fails t unless it ends 0. It is for a line the product printed for a person to
// type, read back by shell.Split; the caller holds the first word to the
// programs its test may run. It goes through go-proc's proc.Run, so the run is
// a tree of its own, killed whole at its end, and no test builds an exec.Cmd
// with words it was given.
func RunWords(t testing.TB, argv []string) {
	t.Helper()
	if len(argv) == 0 {
		t.Fatal("no words to run")
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		t.Fatalf("%q: %v", argv, err)
	}
	r, err := proc.Run(t.Context(), proc.Cmd{Path: path, Args: argv[1:], Timeout: wordsTimeout, MaxOutput: wordsOutput, Drain: gitDrain})
	if err != nil || r.Code != 0 {
		t.Fatalf("%q: exit %d, %v: %s%s", argv, r.Code, err, r.Stdout, r.Stderr)
	}
}
