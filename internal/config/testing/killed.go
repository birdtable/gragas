package configtest

import (
	"bytes"
	"os"
	"testing"
)

// saidKilling and saidAlive are the lines a child of Rerun says before its own
// kill and after one that did not end it.
const (
	saidKilling = "killed now"
	saidAlive   = "not killed"
)

// KillSelf ends the helper process it is called in by the system's kill, which
// nothing catches, so no deferred call runs. Killed reads from the child's
// output whether that is how it ended. It is called on the test's goroutine.
func KillSelf(t testing.TB) {
	t.Helper()
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	say(t, saidKilling)
	if err = self.Kill(); err == nil {
		<-t.Context().Done() // the kill ends the process here
	}
	say(t, saidAlive)
	t.Fatalf("the kill did not end the process: %v", err)
}

// Killed is whether the child that wrote out was ended by KillSelf. The exit
// code does not tell: on Windows a killed process and a failed one can both
// end with 1.
func Killed(out []byte) bool {
	return bytes.Contains(out, []byte(saidKilling)) && !bytes.Contains(out, []byte(saidAlive))
}

// say writes line to the child's standard output at once, as t.Log, kept
// until the test ends, would not.
func say(t testing.TB, line string) {
	t.Helper()
	if _, err := os.Stdout.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}
