package term_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
)

// TestAWholeLineIsNotBrokenOnANarrowTerminal: on a terminal narrower than a
// line, a Copied block breaks it at a space, and one that is Whole does not.
//
// Risk: a command pasted as its first half.
func TestAWholeLineIsNotBrokenOnANarrowTerminal(t *testing.T) {
	t.Parallel()
	const line = "  lint: lint run --config a/long/folder/of/rules.yml"
	for whole, want := range map[bool]bool{true: true, false: false} {
		end, err := model.NewClosing(model.Done, "checked")
		if err != nil {
			t.Fatal(err)
		}
		screen, err := model.NewScreen(model.Copied{Lines: []string{line}, Whole: whole}, end)
		if err != nil {
			t.Fatal(err)
		}
		got, err := term.Look{Width: 20, Terminal: 20}.Screen(screen)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, line+"\n") != want {
			t.Errorf("whole %v: drawn %q", whole, got)
		}
	}
}
