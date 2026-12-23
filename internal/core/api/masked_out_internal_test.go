package coreapi

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReaderBeneathTheMaskOfAProjectsReadFindsNoListedName: explain, tools and
// status in a project end on maskedOut's error, and a command reads a refusal,
// lines to type, a parent's refusal and a newer file from beneath it. Risk:
// that reader prints a listed name the error's own text hides. Planted failure:
// maskedOut that masks the text alone.
func TestAReaderBeneathTheMaskOfAProjectsReadFindsNoListedName(t *testing.T) {
	t.Parallel()
	const name = "zorblax"
	names, err := format.ParseNames([]byte(name + "\n"))
	if err != nil {
		t.Fatalf("the made-up list: %v", err)
	}
	for row, c := range map[string]struct {
		err  error
		read func(error) string
	}{
		"a refusal": {
			err: &parentRefused{msg: "the release of " + name + " is refused", hint: "mend " + name},
			read: func(err error) string {
				ref, ok := AsRefusal(err)
				if !ok {
					return name + ": no refusal is found"
				}
				return ref.Observed() + strings.Join(ref.Steps(), " ")
			},
		},
		"lines to type": {
			err:  &saidSteps{error: errors.New("no release is held"), steps: []string{"gragas fetch " + name, "gragas status"}},
			read: func(err error) string { return strings.Join(model.StepsOf(err), " ") },
		},
		"a parent's refusal": {
			err: &ParentError{Msg: "the parent " + name + " is not held", Why: name + " is not held"},
			read: func(err error) string {
				parent, ok := errors.AsType[*ParentError](err)
				if !ok {
					return name + ": no parent's refusal is found"
				}
				return Reason(err) + parent.Why
			},
		},
		"a newer file": {
			err:  &format.NotReady{File: name + "/rulebook.yaml", Found: 9, Reads: 1},
			read: Reason,
		},
	} {
		t.Run(row, func(t *testing.T) {
			t.Parallel()
			got := maskedOut(fmt.Errorf("%w: %w", ErrNotReady, c.err), names)
			if !errors.Is(got, ErrNotReady) {
				t.Errorf("the error is no longer not ready: %v", got)
			}
			if said := got.Error() + " | " + c.read(got); strings.Contains(said, name) {
				t.Errorf("said %q, which holds the listed name", said)
			}
		})
	}
}
