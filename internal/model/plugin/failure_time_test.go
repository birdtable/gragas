package plugin

import (
	"strings"
	"testing"
)

// TestOnlyACallOverItsTimeSaysToRunItAgain: a call over the time limit says
// both that the machine may be busy and that the plugin is at fault if it ends
// the same way each time; another limit says neither. Risk: the advice is lost,
// or a limit no quieter machine lifts tells a person to run it again.
func TestOnlyACallOverItsTimeSaysToRunItAgain(t *testing.T) {
	t.Parallel()
	timed := (&LimitError{What: LimitTime}).Error()
	rounds := (&LimitError{What: LimitRounds}).Error()
	for _, half := range []string{"the machine may be busy, so run it again", "the plugin is at fault"} {
		if !strings.Contains(timed, half) {
			t.Errorf("a call over its time = %q; want it to say %q", timed, half)
		}
		if strings.Contains(rounds, half) {
			t.Errorf("a read over its rounds = %q; want it without %q", rounds, half)
		}
	}
}
