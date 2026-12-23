package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAWordIsSaidWithoutItsLoginsBeforeItIsCut: the run's func hides a login in
// a word before a message cuts the word, with a names list and with none, and
// the listed names after it. A password a space cut hides its own line of a log
// and no other. A package and its version are said as they stand, and a list
// that cannot be read hides the whole word.
//
// Risk: a cut leaves the first half of a password, or one line of a log hides
// all of it.
func TestAWordIsSaidWithoutItsLoginsBeforeItIsCut(t *testing.T) {
	t.Parallel()
	const hidden, unread = "(not shown: it may hold a login)", "(not shown: the names list cannot be read)"
	for _, c := range []struct{ name, word, plain, listed string }{
		{name: "an address with a login", word: "clone https://someone:zq12pw@elsewhere/r: no elsewhere", plain: "clone " + hidden + " no elsewhere", listed: "clone " + hidden + " no <name>"},
		{name: "a login with no scheme", word: "open someone:zq12pw@elsewhere/r now", plain: "open " + hidden + " now", listed: "open " + hidden + " now"},
		{name: "three lines, the middle one cut", word: "one: elsewhere\nclone https://someone:zq12 pw@elsewhere/r\nthree: end\n", plain: "one: elsewhere\n" + hidden + "\nthree: end\n", listed: "one: <name>\n" + hidden + "\nthree: end\n"},
		{name: "a name over two lines", word: "at: far\naway now", plain: "at: far\naway now", listed: "at: <name> now"},
		{name: "a tool and its version", word: "tool: lint-a@2.1.0 is not there", plain: "tool: lint-a@2.1.0 is not there", listed: "tool: lint-a@2.1.0 is not there"},
		{name: "a scoped package and its version", word: "tool: @scope/lint-a@2.1.0 is not there", plain: "tool: @scope/lint-a@2.1.0 is not there", listed: "tool: @scope/lint-a@2.1.0 is not there"},
		{name: "an alias and its version", word: "read npm:alias@1.2.3 now", plain: "read npm:alias@1.2.3 now", listed: "read npm:alias@1.2.3 now"},
		{name: "lines with no login", word: "a: b\r\n\n  c: d\n", plain: "a: b\r\n\n  c: d\n", listed: "a: b\r\n\n  c: d\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedOutside("/names", "elsewhere\nfar\\s+away\nsomeone:zq\n")
			w.SeedOutside("/unread", "(\n")
			for under, at := range map[string]struct{ list, want string }{"no list": {"", c.plain}, "a list": {"/names", c.listed}, "a list that cannot be read": {"/unread", unread}} {
				say := coreapi.SayBeforeCut(w.Ports().Owned, at.list)
				got := say(c.word)
				if got != at.want {
					t.Errorf("%s: %q is said %q, want %q", under, c.word, got, at.want)
				}
				if again := say(got); again != got {
					t.Errorf("%s: said twice it is %q, want %q", under, again, got)
				}
			}
		})
	}
}

// TestALongLogLosesOneLineToACutLogin: a login a space cut in a log of 64 KiB
// hides its line, and each other line is said.
//
// Risk: the reason a plugin failed is lost with the line.
func TestALongLogLosesOneLineToACutLogin(t *testing.T) {
	t.Parallel()
	const line = "step: read a file and go on\n"
	before, after := strings.Repeat(line, 1200), strings.Repeat(line, 1200)
	log := before + "clone https://someone:zq12 pw@host.example/r\n" + after
	if len(log) < 64<<10 {
		t.Fatalf("the log is %d bytes, under 64 KiB", len(log))
	}
	say := coreapi.SayBeforeCut(porttest.NewWorld(t).Ports().Owned, "")
	if got, want := say(log), before+"(not shown: it may hold a login)\n"+after; got != want {
		t.Errorf("%d bytes are said, want %d, one line hidden", len(got), len(want))
	}
}
