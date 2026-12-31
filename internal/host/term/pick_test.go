package term

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/birdtable/go-console/ui"

	"github.com/birdtable/gragas/internal/model"
)

// A menu that could not be read and one a person left are told apart, and only
// the first is said, with the warning.
// Risk: the two look alike to the core, which then prints the help over a
// person who backed out, or nothing over a menu that failed.
func TestAMenuThatFailedIsToldFromOneBackedOutOf(t *testing.T) {
	t.Parallel()
	rows := []model.Choice{{Label: "a", Value: "a"}, {Label: "b", Value: "b"}}
	for name, c := range map[string]struct {
		in    io.Reader
		how   model.PickOutcome
		warns bool
	}{
		"failed":     {in: iotest.ErrReader(errors.New("planted: the input broke")), how: model.PickFailed, warns: true},
		"backed out": {in: strings.NewReader("\x03"), how: model.PickBackedOut},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out, errOut strings.Builder
			s, err := kitSession(ui.Terminal{Interactive: true}, ui.In(c.in), ui.Out(&out), ui.Err(&errOut))
			if err != nil {
				t.Fatalf("kit session: %v", err)
			}
			value, how := pick(s, "What now?", rows, "gragas <command>")
			if value != "" || how != c.how {
				t.Errorf("pick = %q, %v, want nothing and %v", value, how, c.how)
			}
			if warned := strings.Contains(errOut.String(), "could not show the menu"); warned != c.warns {
				t.Errorf("warned = %v, want %v:\n%s", warned, c.warns, errOut.String())
			}
		})
	}
}
