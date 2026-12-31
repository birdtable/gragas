package exit_test

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/exit"
)

// under is a maker of paths under the test's own temporary folder, absolute
// and clean on every system, a volume's included.
func under(t *testing.T) func(p ...string) string {
	t.Helper()
	root := filepath.Clean(testenv.TempDir(t))
	return func(p ...string) string { return filepath.Join(append([]string{root}, p...)...) }
}

// absClean is the predicate the held child hands ParseHeld.
func absClean(p string) bool { return filepath.IsAbs(p) && filepath.Clean(p) == p }

// tempName stands for the held child's own predicate, proc.TempEnv's names:
// here the names the tests write, so that no test names a system's variable.
func tempName(n string) bool { return n == "HELD_T" || n == "_T2" }

// TestTheHeldArgvReadsBackAsItWasWritten: what Argv writes ParseHeld reads
// back whole, the tool's own arguments verbatim even when they look like the
// argv's words. Risk: a tool run with words the plan never gave it.
func TestTheHeldArgvReadsBackAsItWasWritten(t *testing.T) {
	t.Parallel()
	abs := under(t)
	h := exit.Held{Code: abs("w", "code"), Temp: abs("w"), TempNames: []string{"HELD_T", "_T2"}, ReadWrite: []string{abs("s"), abs("h")}, ReadOnly: []string{abs("bin")},
		Path: abs("bin", "tool"), Args: []string{"--", "rw", abs("x"), "ro", "", "code"}}
	argv := h.Argv()
	if argv[0] != exit.HeldWord {
		t.Fatalf("argv[0] = %q, want %q", argv[0], exit.HeldWord)
	}
	got, err := exit.ParseHeld(argv[1:], absClean, tempName)
	if err != nil {
		t.Fatalf("ParseHeld(%q) = %v", argv[1:], err)
	}
	if got.Code != h.Code || got.Temp != h.Temp || !slices.Equal(got.TempNames, h.TempNames) || got.Path != h.Path || !slices.Equal(got.ReadWrite, h.ReadWrite) ||
		!slices.Equal(got.ReadOnly, h.ReadOnly) || !slices.Equal(got.Args, h.Args) {
		t.Errorf("ParseHeld = %+v, want %+v", got, h)
	}
}

// TestAHeldArgvOfAnyOtherShapeIsRefused: the held child takes the one shape
// the parent writes and nothing else, so it narrows what runs and never
// widens it. Risk: a child started by hand, or with a word dropped, that
// sets no folder or runs a tool found by name.
func TestAHeldArgvOfAnyOtherShapeIsRefused(t *testing.T) {
	t.Parallel()
	abs := under(t)
	code, temp, rw, ro, tool := abs("w", "code"), abs("w"), abs("s"), abs("bin"), abs("bin", "tool")
	const v = "HELD_T"
	for name, args := range map[string][]string{
		"nothing":                        nil,
		"no code file":                   {"temp", temp, "tempvar", v, "rw", rw, "--", tool},
		"a relative code file":           {"code", "code", "temp", temp, "tempvar", v, "rw", rw, "--", tool},
		"an unclean temp folder":         {"code", code, "temp", temp + "/.", "tempvar", v, "rw", rw, "--", tool},
		"no temp folder":                 {"code", code, "tempvar", v, "rw", rw, "--", tool},
		"no temporary variable":          {"code", code, "temp", temp, "rw", rw, "--", tool},
		"a variable with no name":        {"code", code, "temp", temp, "tempvar", "", "rw", rw, "--", tool},
		"a lower-case variable":          {"code", code, "temp", temp, "tempvar", "held_t", "rw", rw, "--", tool},
		"a variable with its value":      {"code", code, "temp", temp, "tempvar", v + "=" + rw, "rw", rw, "--", tool},
		"a variable with a digit first":  {"code", code, "temp", temp, "tempvar", "1T", "rw", rw, "--", tool},
		"a variable after a folder":      {"code", code, "temp", temp, "rw", rw, "tempvar", v, "--", tool},
		"a name go-proc does not give":   {"code", code, "temp", temp, "tempvar", "HELD_OTHER", "rw", rw, "--", tool},
		"one such name after a good one": {"code", code, "temp", temp, "tempvar", v, "tempvar", "HELD_OTHER", "rw", rw, "--", tool},
		"no folder at all":               {"code", code, "temp", temp, "tempvar", v, "--", tool},
		"a folder with no path":          {"code", code, "temp", temp, "tempvar", v, "rw"},
		"a relative folder":              {"code", code, "temp", temp, "tempvar", v, "rw", "s", "--", tool},
		"read-only before rw":            {"code", code, "temp", temp, "tempvar", v, "ro", ro, "rw", rw, "--", tool},
		"no end of the folders":          {"code", code, "temp", temp, "tempvar", v, "rw", rw, tool},
		"no tool":                        {"code", code, "temp", temp, "tempvar", v, "rw", rw, "--"},
		"a tool found by name":           {"code", code, "temp", temp, "tempvar", v, "rw", rw, "--", "tool"},
		"a word the parent never":        {"code", code, "temp", temp, "tempvar", v, "net", "on", "rw", rw, "--", tool},
		"the parts out of order":         {"temp", temp, "code", code, "tempvar", v, "rw", rw, "--", tool},
	} {
		if h, err := exit.ParseHeld(args, absClean, tempName); !errors.Is(err, exit.ErrHeldUsage) {
			t.Errorf("%s: ParseHeld(%q) = %+v, %v; want ErrHeldUsage", name, args, h, err)
		}
	}
}

// TestTheHeldAnswersAreThreeDistinctBytes: the code file's answers differ,
// and none is a byte an empty or zeroed file holds. Risk: a file the child
// never wrote read as armed.
func TestTheHeldAnswersAreThreeDistinctBytes(t *testing.T) {
	t.Parallel()
	b := []byte{exit.HeldArmed, exit.HeldNoBlock, exit.HeldNotStarted}
	if slices.Contains(b, 0) || b[0] == b[1] || b[0] == b[2] || b[1] == b[2] {
		t.Errorf("the answers %q are not three distinct non-zero bytes", b)
	}
}
