package journeys

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/inuse"
	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
)

// holdWord is the word after -- by which this test binary is run again to hold a file open.
const holdWord = "hold-a-file"

// holdersSaid is code, the run's exit code unchanged, with a line on stderr for each thing holders says of
// the built gragas. TestMain calls it once the run's folder was to be removed, so a removal that was refused
// says who holds the file.
func holdersSaid(code int) int {
	if said := holders(b.bin, inuse.By); said != "" {
		fmt.Fprintln(os.Stderr, said)
	}
	return code
}

// holders is what is said of bin, the built gragas, once the run's folder was to be removed: "" where none
// was built or it is gone, and else a line for each program by names as using it, or that none was named, or
// that it could not be asked, with the error.
func holders(bin string, by func(string) ([]inuse.Program, error)) string {
	if bin == "" {
		return ""
	}
	if _, err := os.Lstat(bin); errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	programs, err := by(bin)
	switch {
	case err != nil:
		return fmt.Sprintf("journeys: %s was not removed, and who uses it could not be asked: %v", bin, err)
	case len(programs) == 0:
		return fmt.Sprintf("journeys: %s was not removed, and no holder was named", bin)
	}
	said := make([]string, 0, len(programs))
	for _, p := range programs {
		said = append(said, fmt.Sprintf("journeys: %s was not removed, and it is used by %q, process %d", bin, p.Name, p.PID))
	}
	return strings.Join(said, "\n")
}

// TestTheHoldersOfAFileLeftBehindAreSaid: a line for each program named, with its name quoted and its
// number, a line that none was named, a line that it could not be asked, and nothing for a file that is gone
// or was never built. Risk: a removal refused on Windows that nothing explains.
func TestTheHoldersOfAFileLeftBehindAreSaid(t *testing.T) {
	t.Parallel()
	bin := filepath.Join(testenv.TempDir(t), "gragas")
	if err := os.WriteFile(bin, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	answer := func(p []inuse.Program, err error) func(string) ([]inuse.Program, error) {
		return func(string) ([]inuse.Program, error) { return p, err }
	}
	named := holders(bin, answer([]inuse.Program{{PID: 7, Name: "a b"}, {PID: 9, Name: "c"}}, nil))
	want := "journeys: " + bin + " was not removed, and it is used by \"a b\", process 7\n" +
		"journeys: " + bin + " was not removed, and it is used by \"c\", process 9"
	if named != want {
		t.Errorf("two programs: %q, want %q", named, want)
	}
	if got := holders(bin, answer(nil, nil)); !strings.HasSuffix(got, "no holder was named") {
		t.Errorf("an empty list: %q", got)
	}
	if got := holders(bin, answer(nil, errors.New("no way"))); !strings.HasSuffix(got, "could not be asked: no way") {
		t.Errorf("an error: %q", got)
	}
	for name, gone := range map[string]string{"never built": "", "removed": bin + "-gone"} {
		if got := holders(gone, answer(nil, nil)); got != "" {
			t.Errorf("%s: %q, want nothing", name, got)
		}
	}
}

// TestAFileHeldByAnotherProcessIsNamed: a file another process holds open is said with that process's number,
// on Windows; where the system cannot be asked, that is said. Risk: the question asked the wrong way, so the
// next real red names nobody.
func TestAFileHeldByAnotherProcessIsNamed(t *testing.T) {
	t.Parallel()
	if n := len(os.Args); n > 2 && os.Args[n-2] == holdWord {
		holdUntilToldToStop(t, os.Args[n-1])
		return
	}
	held := filepath.Join(testenv.TempDir(t), "held")
	if err := os.WriteFile(held, []byte("held"), 0o600); err != nil {
		t.Fatal(err)
	}
	pid := startHolding(t, held)
	said := holders(held, inuse.By)
	_, err := inuse.By(held)
	// the number ends its line, so 12 is not read in 1234
	want := ", process " + pid + "\n"
	if errors.Is(err, errors.ErrUnsupported) {
		want = "could not be asked: "
	}
	if !strings.Contains(said+"\n", want) {
		t.Errorf("holders(%s) = %q, want %q in it", held, said, want)
	}
}

// holdUntilToldToStop is the helper: it holds path open, says so with its process number, and waits for its
// input to end.
func holdUntilToldToStop(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(holdWord, os.Getpid())
	_, copyErr := io.Copy(io.Discard, os.Stdin)
	if err := errors.Join(copyErr, f.Close()); err != nil {
		t.Fatal(err)
	}
}

// holding is the helper's stdout, watched for the line that says it holds its file.
type holding struct {
	said []byte
	pid  chan string
	told bool
}

func (h *holding) Write(p []byte) (int, error) {
	if h.told {
		return len(p), nil
	}
	h.said = append(h.said, p...)
	for line := range strings.Lines(string(h.said)) {
		if pid, ok := strings.CutPrefix(line, holdWord+" "); ok && strings.HasSuffix(pid, "\n") {
			h.told = true
			h.pid <- strings.TrimSpace(pid)
			break
		}
	}
	return len(p), nil
}

// startHolding runs this test binary again to hold path, and answers its process number once it does. The
// helper ends with the test, when its input does.
func startHolding(t *testing.T, path string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, stop := io.Pipe()
	out := &holding{pid: make(chan string, 1)}
	ran := make(chan error, 1)
	// The test's context ends before its cleanups, and the helper is to end by its input.
	ctx := context.WithoutCancel(t.Context())
	go func() {
		res, err := proc.Run(ctx, proc.Cmd{
			Path:  self,
			Args:  []string{"-test.run=^TestAFileHeldByAnotherProcessIsNamed$", "--", holdWord, path},
			Env:   os.Environ(),
			Stdin: in, Stdout: out,
			Timeout: time.Minute, Drain: time.Second, MaxOutput: 1 << 16,
		})
		if err == nil && res.Code != 0 {
			err = fmt.Errorf("it ended with code %d: %s%s", res.Code, res.Stdout, res.Stderr)
		}
		ran <- err
	}()
	select {
	case pid := <-out.pid:
		t.Cleanup(func() {
			if err := errors.Join(stop.Close(), <-ran); err != nil {
				t.Errorf("the helper that held %s: %v", path, err)
			}
		})
		return pid
	case err := <-ran:
		t.Fatalf("the helper ended before it held %s: %v", path, errors.Join(err, stop.Close()))
		return ""
	}
}
