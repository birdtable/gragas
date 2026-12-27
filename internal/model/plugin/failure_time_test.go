package plugin

import (
	"strings"
	"testing"
	"time"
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

func TestACompileOverItsTimeIsNotSaidAsACall(t *testing.T) {
	t.Parallel()
	got := (&LimitError{What: LimitTime, Compiling: 30 * time.Second}).Error()
	want := "compiling its module went over its limit of time, 30s. The machine may be busy, so run gragas check again. " +
		"If it ends the same way each time, the plugin is at fault, or this machine is too slow for it"
	if got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
