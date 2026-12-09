package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// echoFake is the cmd/gragas of a module run-gragas builds in place of gragas's own: it says the words it was given,
// the call limit its build stamped and the base ref its environment names, writes a planted slowest call of 7 s to the
// report its build stamped, and ends 6, as gragas check ends not ready, so the test sees an exit code that is neither
// done nor failed passed through.
const echoFake = `package main

import (
	"fmt"
	"os"
	"strings"
)

// callLimit and callReport are stamped as gragas's own are, by run-gragas.
var callLimit, callReport = "", ""

func main() {
	if callReport != "" {
		if err := os.WriteFile(callReport, []byte("slowpoke\tplan\t7000000000\n"), 0o600); err != nil {
			panic(err)
		}
	}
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
		if !strings.Contains(errb.String(), "slowest plugin call: slowpoke plan took 7s\n::warning title=slow plugin call::") {
			t.Errorf("run-gragas with a call limit of %s said %q on stderr; want the fake's planted 7 s call named and warned of", row.limit, errb.String())
		}
	}
}

// TestSlowestCallWarnsPastTheProductsLimit: run-gragas names the slowest plugin call a CI run's gragas reported, and
// adds a GitHub ::warning, never a red, only when its time is past the product's limit, read from planted reports.
// Risk: CI holds a call to its own longer bound, so a plugin a person's run would end at 5 s lands green and unseen
// (a review's finding); or the warning fires on a call within the limit and is learned to be ignored. The 5 s and 4.9 s
// rows are the in-test controls: no warning. A report whose plugin or operation is no word a manifest or the contract
// spells is not gragas's, so a newline, a CR or a % in it never reaches the log as a workflow command or a changed
// warning; the hyphenated name is the control that a real one still warns.
func TestSlowestCallWarnsPastTheProductsLimit(t *testing.T) {
	t.Parallel()
	planted := func(ns int64) []byte {
		return []byte("slowpoke\tplan\t" + strconv.FormatInt(ns, 10) + "\n")
	}
	const lead = "gragas-dev run-gragas: "
	for _, row := range []struct {
		name string
		raw  []byte
		err  error
		want []string
	}{
		{"within", planted(int64(4900 * time.Millisecond)), nil, []string{lead + "slowest plugin call: slowpoke plan took 4.9s"}},
		{"at the limit", planted(int64(5 * time.Second)), nil, []string{lead + "slowest plugin call: slowpoke plan took 5s"}},
		{"past it", planted(int64(5*time.Second + time.Millisecond)), nil, []string{
			lead + "slowest plugin call: slowpoke plan took 5.001s",
			"::warning title=slow plugin call::slowpoke's plan call took 5.001s, past the 5s a person's run gives one call",
		}},
		{"no call", nil, nil, []string{lead + "no slowest plugin call was reported: none was made, or gragas could not write it"}},
		{"unread", nil, os.ErrPermission, []string{lead + "the slowest plugin call was not read: " + os.ErrPermission.Error()}},
		{"not gragas's", []byte("9000000000\n"), nil, []string{lead + "the slowest plugin call's report is not one gragas writes"}},
		{"a command in the name", []byte("slow\n::error::x\tplan\t9000000000\n"), nil, []string{lead + "the slowest plugin call's report is not one gragas writes"}},
		{"a % in the name", []byte("slow%0Apoke\tplan\t9000000000\n"), nil, []string{lead + "the slowest plugin call's report is not one gragas writes"}},
		{"a CR in the op", []byte("slowpoke\tpl\ran\t9000000000\n"), nil, []string{lead + "the slowest plugin call's report is not one gragas writes"}},
		{"an upper-case name", []byte("Slowpoke\tplan\t9000000000\n"), nil, []string{lead + "the slowest plugin call's report is not one gragas writes"}},
		{"a hyphenated name", []byte("slow-poke\tplan\t9000000000\n"), nil, []string{
			lead + "slowest plugin call: slow-poke plan took 9s",
			"::warning title=slow plugin call::slow-poke's plan call took 9s, past the 5s a person's run gives one call",
		}},
	} {
		if got := slowestLines(row.raw, row.err); !slices.Equal(got, row.want) {
			t.Errorf("%s: said %q; want %q", row.name, got, row.want)
		}
	}
	// read as its source says it, since gragas-dev links no adapter of the plugin host (layers.yaml)
	host, err := os.ReadFile("../../internal/host/plugin/runtime.go")
	if err != nil {
		t.Fatal(err)
	}
	if productCallLimit != 5*time.Second || !strings.Contains(string(host), "\n\tTimeLimit = 5 * time.Second\n") {
		t.Errorf("run-gragas warns past %s, and the plugin host's runtime.go states no TimeLimit of 5 * time.Second; want the one limit", productCallLimit)
	}
}

// TestStampsQuoteTheReportPath: the call report's path is stamped as one -X word however it is spelled, a space
// within it too, and nothing is stamped for none. Risk: a runner's temp folder with a space splits the stamp, and the
// build fails or stamps half a path.
func TestStampsQuoteTheReportPath(t *testing.T) {
	t.Parallel()
	for st, want := range map[stamps]string{
		{}:                                 "",
		{limit: time.Minute}:               "-X main.callLimit=1m0s",
		{report: "/a b/r.json"}:            `-X "main.callReport=/a b/r.json"`,
		{limit: time.Second, report: "/r"}: `-X main.callLimit=1s -X "main.callReport=/r"`,
	} {
		if got := st.ldflags(); got != want {
			t.Errorf("%+v stamps %q; want %q", st, got, want)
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
