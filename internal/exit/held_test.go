package exit_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// abs is p under this system's temporary folder, absolute and clean on
// every system, a volume's included.
func abs(p ...string) string {
	return filepath.Join(append([]string{filepath.Clean(os.TempDir())}, p...)...)
}

// absClean is the predicate the held child hands ParseHeld.
func absClean(p string) bool { return filepath.IsAbs(p) && filepath.Clean(p) == p }

// TestTheHeldArgvReadsBackAsItWasWritten: what Argv writes ParseHeld reads
// back whole, the tool's own arguments verbatim even when they look like the
// argv's words. Risk: a tool run with words the plan never gave it.
func TestTheHeldArgvReadsBackAsItWasWritten(t *testing.T) {
	t.Parallel()
	h := exit.Held{Code: abs("w", "code"), Temp: abs("w"), ReadWrite: []string{abs("s"), abs("h")}, ReadOnly: []string{abs("bin")},
		Path: abs("bin", "tool"), Args: []string{"--", "rw", abs("x"), "ro", "", "code"}}
	argv := h.Argv()
	if argv[0] != exit.HeldWord {
		t.Fatalf("argv[0] = %q, want %q", argv[0], exit.HeldWord)
	}
	got, err := exit.ParseHeld(argv[1:], absClean)
	if err != nil {
		t.Fatalf("ParseHeld(%q) = %v", argv[1:], err)
	}
	if got.Code != h.Code || got.Temp != h.Temp || got.Path != h.Path || !slices.Equal(got.ReadWrite, h.ReadWrite) ||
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
	code, temp, rw, ro, tool := abs("w", "code"), abs("w"), abs("s"), abs("bin"), abs("bin", "tool")
	for name, args := range map[string][]string{
		"nothing":                 nil,
		"no code file":            {"temp", temp, "rw", rw, "--", tool},
		"a relative code file":    {"code", "code", "temp", temp, "rw", rw, "--", tool},
		"an unclean temp folder":  {"code", code, "temp", temp + string(filepath.Separator) + ".", "rw", rw, "--", tool},
		"no temp folder":          {"code", code, "rw", rw, "--", tool},
		"no folder at all":        {"code", code, "temp", temp, "--", tool},
		"a folder with no path":   {"code", code, "temp", temp, "rw"},
		"a relative folder":       {"code", code, "temp", temp, "rw", "s", "--", tool},
		"read-only before rw":     {"code", code, "temp", temp, "ro", ro, "rw", rw, "--", tool},
		"no end of the folders":   {"code", code, "temp", temp, "rw", rw, tool},
		"no tool":                 {"code", code, "temp", temp, "rw", rw, "--"},
		"a tool found by name":    {"code", code, "temp", temp, "rw", rw, "--", "tool"},
		"a word the parent never": {"code", code, "temp", temp, "net", "on", "rw", rw, "--", tool},
		"the parts out of order":  {"temp", temp, "code", code, "rw", rw, "--", tool},
	} {
		if h, err := exit.ParseHeld(args, absClean); !errors.Is(err, exit.ErrHeldUsage) {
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
