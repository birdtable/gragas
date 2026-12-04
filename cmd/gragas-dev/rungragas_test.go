package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// echoFake is the cmd/gragas of a module run-gragas builds in place of gragas's own: it says the words it was given,
// the call limit its build stamped and the base ref its environment names, and ends 6, as gragas check ends not
// ready, so the test sees an exit code that is neither done nor failed passed through.
const echoFake = `package main

import (
	"fmt"
	"os"
	"strings"
)

// callLimit is stamped as gragas's own is, by run-gragas's -call-limit.
var callLimit = ""

func main() {
	fmt.Printf("the fake: %s, limit %q, base %s\n", strings.Join(os.Args[1:], " "), callLimit, os.Getenv("GRAGAS_BASE_REF"))
	os.Exit(6)
}
`

// echoGragasModule is a module whose cmd/gragas is echoFake, its go line the tree's own pin, as fakeGragasModule's is.
func echoGragasModule(t *testing.T) string {
	t.Helper()
	pin, err := goToolchainPin("../..")
	if err != nil || !strings.HasPrefix(pin, "go") {
		t.Fatalf("the tree's own pin is %q, error %v; want a go release", pin, err)
	}
	src := t.TempDir()
	configtest.MkdirPrivate(t, src, "cmd/gragas")
	for name, body := range map[string]string{
		"go.mod":             "module example.com/fake\n\ngo " + strings.TrimPrefix(pin, "go") + "\n",
		"cmd/gragas/main.go": echoFake,
	} {
		if err := os.WriteFile(filepath.Join(src, filepath.FromSlash(name)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return src
}

// TestRunGragasStampsTheCallLimitAndPassesTheRunThrough: a call limit given to run-gragas is stamped on the gragas it
// builds as main's callLimit, and with none nothing is stamped; the build runs with the words given and the caller's
// environment, and its exit code and output are the command's. Risk: the rulebook member's gragas check on a loaded
// CI runner holds each plugin call to the product's 5 s though the landing asked for its own bound, so a correct
// rulebook is red, as a landing's was; or the member's own exit is lost. The row with no limit is the
// in-test control: the fake says an empty limit.
func TestRunGragasStampsTheCallLimitAndPassesTheRunThrough(t *testing.T) {
	t.Parallel()
	src := echoGragasModule(t)
	environ := overVars(slices.Clone(configtest.Inherited()), []string{"GRAGAS_BASE_REF=origin/main"})
	for _, row := range []struct {
		limit time.Duration
		want  string
	}{
		{0, "the fake: check --json, limit \"\", base origin/main\n"},
		{2 * time.Minute, "the fake: check --json, limit \"2m0s\", base origin/main\n"},
	} {
		var out, errb bytes.Buffer
		code := gragasRun{src: src, limit: row.limit, args: []string{"check", "--json"}}.do(t.Context(), environ, &out, &errb)
		if code != 6 || out.String() != row.want {
			t.Errorf("run-gragas with a call limit of %s = %d, said %q (stderr %q); want 6 and %q", row.limit, code, out.String(), errb.String(), row.want)
		}
	}
}

// TestRunGragasRefusesWhatItCannotRun: no "--", nothing after it, a word before it, and a call limit that is no
// duration or is below zero are each a usage error; a module that does not build is red, and runs nothing.
func TestRunGragasRefusesWhatItCannotRun(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"no separator":         {"run-gragas", "gragas", "check"},
		"nothing after it":     {"run-gragas", "--"},
		"gragas given no word": {"run-gragas", "--", "gragas"},
		"no program named":     {"run-gragas", "--", "check"},
		"another program":      {"run-gragas", "--", "go", "check"},
		"a word before it":     {"run-gragas", "check", "--", "gragas", "check"},
		"no duration":          {"run-gragas", "-call-limit", "soon", "--", "gragas", "check"},
		"a negative limit":     {"run-gragas", "-call-limit", "-1s", "--", "gragas", "check"},
		"an unknown flag":      {"run-gragas", "-nope", "--", "gragas", "check"},
	} {
		var out, errb bytes.Buffer
		if code := run(t.Context(), args, &out, &errb); code != exitUsage || out.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, want usage and nothing run; stderr %q", name, code, out.String(), errb.String())
		}
	}
	var out, errb bytes.Buffer
	code := gragasRun{src: t.TempDir(), args: []string{"check"}}.do(t.Context(), slices.Clone(configtest.Inherited()), &out, &errb)
	if code != exitFailed || out.Len() != 0 || !strings.Contains(errb.String(), "gragas was not built") {
		t.Errorf("run-gragas over a folder with no module = %d, stdout %q, stderr %q; want failed, nothing run, and the build named", code, out.String(), errb.String())
	}
}
