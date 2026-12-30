package project_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// lateMedium is a medium whose source never sends a release in time.
type lateMedium struct{ port.Medium }

func (lateMedium) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, fmt.Errorf("git fetch: %w", model.ErrFetchLate)
}

// TestAProjectFetchNotInTimeNamesTheNextStep: a project's release the source's
// host had not sent by the deadline is answered with what to do next, the
// project's pin is as it was, and the same call goes through once the source
// answers.
// Risk: a late host is a failed run with nothing to do about it, or one that
// leaves the project changed.
func TestAProjectFetchNotInTimeNamesTheNextStep(t *testing.T) {
	t.Parallel()
	w := fetchWorld(t)
	p := w.Ports()
	f := holding(from(p, ""), lockedAt(releaseSum(t)))
	answering := f.Medium
	f.Medium = lateMedium{answering}
	_, err := project.Fetch(t.Context(), p.Tree, p.FileNames, f, repoDir, pinName)
	if !errors.Is(err, model.ErrFetchLate) || !strings.Contains(err.Error(), "run the same command again") {
		t.Errorf("%v; want model.ErrFetchLate with the next step", err)
	}
	if pin, _ := w.File(model.Root(repoDir), pinName); pin != lockedPin {
		t.Errorf("after a late fetch the pin is %q", pin)
	}
	f.Medium = answering
	if _, err := project.Fetch(t.Context(), p.Tree, p.FileNames, f, repoDir, pinName); err != nil {
		t.Errorf("the same fetch once the source answers: %v", err)
	}
}
