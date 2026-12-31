package journeys

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"
)

// namingLeft is the package's tests with, after them and before the run's folder is removed, a line for each
// process still running that can hold the built gragas there: on Windows the removal is refused while one does,
// and its error names the file alone. It names processes only: an open handle's owner is not read.
type namingLeft struct{ m *testing.M }

// Run runs the tests and names what they left running.
func (n namingLeft) Run() int {
	code := n.m.Run()
	if said := leftRunning(proc.Table, os.Getpid()); said != "" {
		fmt.Fprintln(os.Stderr, said)
	}
	return code
}

// leftRunning is a line for each process of table named gragas, and for each child of self, by name and number,
// "" when there is none.
func leftRunning(table func() (map[int]proc.Proc, error), self int) string {
	procs, err := table()
	if err != nil {
		return "journeys: the processes left running after the tests were not read: " + err.Error()
	}
	var said []string
	for _, pid := range slices.Sorted(maps.Keys(procs)) {
		p := procs[pid]
		if p.PPID == self || strings.HasPrefix(strings.ToLower(p.Name), "gragas") {
			said = append(said, fmt.Sprintf("journeys: still running after the tests: %s, process %d, of parent %d", p.Name, p.PID, p.PPID))
		}
	}
	return strings.Join(said, "\n")
}

// TestAProcessLeftRunningAfterTheTestsIsNamed: a gragas and a child of the test process are named by name and
// number, another process is not, and a table that cannot be read is said. Risk: a folder that is not removed,
// with nothing that tells who holds it.
func TestAProcessLeftRunningAfterTheTestsIsNamed(t *testing.T) {
	t.Parallel()
	table := func() (map[int]proc.Proc, error) {
		return map[int]proc.Proc{
			7:  {PID: 7, PPID: 1, Name: "Gragas.exe"},
			9:  {PID: 9, PPID: 4, Name: "git.exe"},
			11: {PID: 11, PPID: 1, Name: "other.exe"},
		}, nil
	}
	want := "journeys: still running after the tests: Gragas.exe, process 7, of parent 1\n" +
		"journeys: still running after the tests: git.exe, process 9, of parent 4"
	if got := leftRunning(table, 4); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	unread := func() (map[int]proc.Proc, error) { return nil, errors.New("no table") }
	if got := leftRunning(unread, 4); !strings.HasSuffix(got, "not read: no table") {
		t.Errorf("an unread table says %q", got)
	}
}
