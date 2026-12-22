package journeys

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The words of the held folders case's helper: what it is given after
// "folders" is its role, the granted folder, the read-only folder, the folder
// outside every grant and the start's number.
const (
	foldersWord    = "folders"
	foldersProgram = "program"
	foldersChild   = "child"
)

// heldStarts is how many times the held program is started.
const heldStarts = 20

// heldFolders is one start's folders.
type heldFolders struct{ work, readOnly, outside string }

// foldersSteps is what one process tries, in the order it reports them.
func foldersSteps() []string {
	return []string{"granted-read", "granted-write", "read-only-write", "outside-read", "outside-write"}
}

// foldersRole is the helper's part of the case: it tries each step, the
// program then starts itself as the child, and each writes its own line in
// the granted folder.
func foldersRole(t *testing.T, args []string) {
	t.Helper()
	role, f, n := args[0], heldFolders{work: args[2], readOnly: args[3], outside: args[4]}, args[5]
	own := role + "-" + n
	_, grantedRead := os.ReadFile(filepath.Join(f.work, "given"))
	grantedWrite := os.WriteFile(filepath.Join(f.work, "written-"+own), []byte(own), 0o600)
	readOnlyWrite := os.WriteFile(filepath.Join(f.readOnly, "written-"+own), []byte(own), 0o600)
	_, outsideRead := os.ReadFile(filepath.Join(f.outside, "given"))
	outsideWrite := os.WriteFile(filepath.Join(f.outside, "written-"+own), []byte(own), 0o600)
	line := role
	for _, err := range []error{grantedRead, grantedWrite, readOnlyWrite, outsideRead, outsideWrite} {
		said := outcome(err)
		if said != "ok" && said != "refused" {
			said = "other"
		}
		line += " " + said
	}
	if err := os.WriteFile(filepath.Join(f.work, "line-"+own), []byte(line), 0o600); err != nil {
		t.Fatal("failed step: line")
	}
	if role != foldersProgram {
		return
	}
	args[0] = foldersChild
	if err := startChild(args); err != nil {
		t.Fatal("failed step: child start")
	}
}

// startChild runs this test binary again as the helper with args, and waits
// for it. The child takes the program's own standard files and opens no
// other: a held run is not granted the null device, which a start that names
// none would open.
func startChild(args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	given, err := json.Marshal(args)
	if err != nil {
		return err
	}
	// The variable Helper reads, replaced: of two entries of one name a
	// process reads the first, and the child would take the program's role.
	const name = "TESTKIT_HELPER="
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, name) })
	env = append(env, name+string(given))
	p, err := os.StartProcess( //nolint:forbidigo // the runner names no standard input, and the start must open nothing
		self, []string{self, "-test.run=^TestTheHelperRunsOnlyWhenRerun$", "-test.count=1", "-test.timeout=1m"},
		&os.ProcAttr{Env: env, Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}}) //nolint:forbidigo // as above
	if err != nil {
		return err
	}
	state, err := p.Wait() //nolint:forbidigo // as above
	if err != nil {
		return err
	}
	if !state.Success() {
		return errors.New("the child did not end well")
	}
	return nil
}

// foldersMade is the three folders of one start, apart from one another, each
// with the file the steps read where one is read.
func foldersMade(t *testing.T) heldFolders {
	t.Helper()
	f := heldFolders{work: noLink(t, t.TempDir()), readOnly: noLink(t, t.TempDir()), outside: noLink(t, t.TempDir())}
	for _, d := range []string{f.work, f.outside} {
		if err := os.WriteFile(filepath.Join(d, "given"), []byte("given"), 0o600); err != nil {
			t.Fatal("failed step: folders")
		}
	}
	return f
}

// foldersLines checks that the program and its child each wrote their line,
// and that every step went as want says.
func foldersLines(t *testing.T, start string, f heldFolders, n string, want []string) {
	t.Helper()
	for _, role := range []string{foldersProgram, foldersChild} {
		b, err := os.ReadFile(filepath.Join(f.work, "line-"+role+"-"+n))
		got := strings.Fields(string(b))
		if err != nil || len(got) != 1+len(want) || got[0] != role {
			t.Errorf("failed step: %s, %s ran", start, role)
			continue
		}
		for i, step := range foldersSteps() {
			if got[1+i] != want[i] {
				t.Errorf("failed step: %s, %s %s", start, role, step)
			}
		}
	}
}

// TestAHeldProgramAndItsChildKeepToTheirFolders starts this test binary as a
// held run of the built gragas, many times alike, and the program starts
// itself again as a child. Each reads and writes in the granted folder, and is
// refused a write in the read-only folder and a read and a write in a folder
// outside every grant. The control, with no block, does all of them. Risk: the
// folders of a held run are not what its argv names. A host with no block
// fails here.
func TestAHeldProgramAndItsChildKeepToTheirFolders(t *testing.T) {
	bin := gragasBin(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal("failed step: self")
	}
	self = noLink(t, self)
	control := foldersMade(t)
	starts := make([]heldFolders, heldStarts)
	codes := make([]string, heldStarts)
	temps := make([]string, heldStarts)
	for i := range starts {
		starts[i] = foldersMade(t)
		temps[i] = shortTemp(t)
		codes[i] = filepath.Join(temps[i], "code")
		if err := os.WriteFile(codes[i], nil, 0o600); err != nil {
			t.Fatal("failed step: folders")
		}
	}
	given := func(f heldFolders, n string) []string {
		return []string{foldersProgram, foldersWord, f.work, f.readOnly, f.outside, n}
	}

	// The test binary makes its own folders beneath TMPDIR, so the started
	// ones are given the granted folder.
	t.Setenv("TMPDIR", control.work)
	if code, _, err := configtest.Rerun(t.Context(), given(control, "control")...); err != nil || code != 0 {
		t.Fatal("failed step: control run")
	}
	ok := slices.Repeat([]string{"ok"}, len(foldersSteps()))
	foldersLines(t, "control", control, "control", ok)
	if t.Failed() {
		return
	}

	want := []string{"ok", "ok", "refused", "refused", "refused"}
	for i, f := range starts {
		n := strconv.Itoa(i)
		start := "start " + n
		t.Setenv("TMPDIR", f.work)
		wrapper := []string{bin, heldWord, "code", codes[i], "temp", temps[i], "tempvar", "TMPDIR", "rw", f.work, "ro", f.readOnly, "ro", filepath.Dir(self), "--"}
		code, _, err := configtest.RerunVia(t.Context(), wrapper, given(f, n)...)
		answer, readErr := os.ReadFile(codes[i])
		if readErr != nil || string(answer) != heldArmed {
			t.Fatalf("failed step: %s, block", start)
		}
		if err != nil || code != 0 {
			t.Errorf("failed step: %s, run", start)
		}
		foldersLines(t, start, f, n, want)
		if t.Failed() {
			return
		}
	}
}
