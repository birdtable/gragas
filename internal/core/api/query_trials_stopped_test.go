package coreapi

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// TestAGitThatCannotAnswerLeavesTheReleasesNotCounted: with no git, or one
// that will not answer for the repository, the releases are not counted and
// why is said; any other failure ends the run.
// Risk: a query on a machine with no git reads a count of none.
func TestAGitThatCannotAnswerLeavesTheReleasesNotCounted(t *testing.T) {
	t.Parallel()
	got, err := trialsStopped(fmt.Errorf("git is not there: %w", port.ErrUnavailable))
	if err != nil || got.Releases != nil || !strings.HasPrefix(got.NotCounted, "the releases that shipped a rule on trial: not counted, since git is not there") {
		t.Errorf("with no git: %+v, %v", got, err)
	}
	broke := errors.New("the disk broke")
	if got, err := trialsStopped(broke); !errors.Is(err, broke) || got.NotCounted != "" {
		t.Errorf("another failure: %+v, %v", got, err)
	}
}
