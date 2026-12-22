package model_test

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

func TestTheEightWordsAreTheClosedSet(t *testing.T) {
	t.Parallel()
	want := []string{"done", "failed", "findings", "usage", "busy", "not ready", "refused", "declined"}
	var got []string
	for _, w := range model.Words() {
		got = append(got, string(w))
	}
	if !slices.Equal(got, want) {
		t.Errorf("Words() = %q, want %q", got, want)
	}
	if len(got) != 8 {
		t.Errorf("%d words, want 8", len(got))
	}
}

func TestTheSetCannotBeChangedThroughWhatWordsReturns(t *testing.T) {
	t.Parallel()
	model.Words()[0] = "changed"
	if model.Words()[0] != model.Done {
		t.Error("a caller changed the closed set")
	}
}

func TestKnownRefusesAWordOutsideTheSet(t *testing.T) {
	t.Parallel()
	for _, w := range model.Words() {
		if !model.Known(w) {
			t.Errorf("Known(%q) = false", w)
		}
	}
	for _, w := range []model.Word{"", "ok", "Done", "needs you", "stopped at"} {
		if model.Known(w) {
			t.Errorf("Known(%q) = true", w)
		}
	}
}

func TestARefusalWithoutAHintIsNotBuilt(t *testing.T) {
	t.Parallel()
	for _, w := range []model.Word{model.Usage, model.Busy, model.NotReady, model.Refused, model.Declined} {
		if _, err := model.NewRefusal(w, "saw x", nil, ""); !errors.Is(err, model.ErrNoHint) {
			t.Errorf("%q without a hint: err = %v, want ErrNoHint", w, err)
		}
	}
}

func TestARefusalNeedsAWordThatRefuses(t *testing.T) {
	t.Parallel()
	for _, w := range []model.Word{model.Done, model.Failed, model.Findings, "", "nonsense"} {
		if _, err := model.NewRefusal(w, "saw x", nil, "gragas help"); !errors.Is(err, model.ErrNotRefusing) {
			t.Errorf("%q: err = %v, want ErrNotRefusing", w, err)
		}
	}
}

func TestARefusalKeepsWhatItWasGiven(t *testing.T) {
	t.Parallel()
	valid := []string{"a", "b"}
	r, err := model.NewRefusal(model.Declined, "no yes was given", valid, "gragas gen --apply")
	if err != nil {
		t.Fatal(err)
	}
	valid[0] = "changed"
	if r.Word() != model.Declined || r.Observed() != "no yes was given" || r.Hint() != "gragas gen --apply" {
		t.Errorf("refusal = %v %q %q", r.Word(), r.Observed(), r.Hint())
	}
	if !slices.Equal(r.Valid(), []string{"a", "b"}) {
		t.Errorf("Valid() = %q, a later change to the argument leaked in", r.Valid())
	}
}

// TestARefusalOfSeveralStepsKeepsThemApart: each step is an element of its
// own, in its order, whatever it holds; Hint is the steps joined for a
// document; an empty step is no refusal; and neither the argument nor what
// Steps answers changes the refusal. Risk: a step lost, or one made out of a
// newline in a value. Planted: Steps splitting the joined hint.
func TestARefusalOfSeveralStepsKeepsThemApart(t *testing.T) {
	t.Parallel()
	steps := []string{"chmod o-w a", "move b\nc away"}
	r, err := model.NewRefusal(model.Refused, "others can write it", nil, steps...)
	if err != nil {
		t.Fatal(err)
	}
	steps[0] = "changed"
	r.Steps()[1] = "changed"
	if want := []string{"chmod o-w a", "move b\nc away"}; !slices.Equal(r.Steps(), want) {
		t.Errorf("Steps() = %q, want %q", r.Steps(), want)
	}
	if want := "chmod o-w a\nmove b\nc away"; r.Hint() != want {
		t.Errorf("Hint() = %q, want %q", r.Hint(), want)
	}
	for _, hint := range [][]string{nil, {""}, {"chmod o-w a", ""}, {"chmod o-w a", "", "chmod o-w b"}} {
		if _, err := model.NewRefusal(model.Refused, "saw x", nil, hint...); !errors.Is(err, model.ErrNoHint) {
			t.Errorf("steps %q: err = %v, want ErrNoHint", hint, err)
		}
	}
}

func TestAFailureNeedsItsKindAndTheRunID(t *testing.T) {
	t.Parallel()
	if _, err := model.NewFailure("", "r1"); !errors.Is(err, model.ErrNoKind) {
		t.Errorf("no kind: err = %v, want ErrNoKind", err)
	}
	if _, err := model.NewFailure("settings", ""); !errors.Is(err, model.ErrNoRun) {
		t.Errorf("no run: err = %v, want ErrNoRun", err)
	}
	f, err := model.NewFailure("settings", "r1")
	if err != nil {
		t.Fatal(err)
	}
	if f.Word() != model.Failed || f.Kind() != "settings" || f.Run() != "r1" {
		t.Errorf("failure = %v %q %q", f.Word(), f.Kind(), f.Run())
	}
}

// stepped is an error that carries steps.
type stepped []string

func (stepped) Error() string     { return "others can write it" }
func (s stepped) Steps() []string { return s }

// TestAnErrorsStepsAreTheOnesItsWordsLeaveOut: a fix of two steps or more is
// answered, through any wrap; one of one step, which the words hold, is not, nor
// is any other error's, nor no error's. Risk: a one-step fix printed twice, or a
// longer one never. Planted: the bound at one step.
func TestAnErrorsStepsAreTheOnesItsWordsLeaveOut(t *testing.T) {
	t.Parallel()
	two := stepped{"chmod o-w a", "chmod o-w b"}
	for _, c := range []struct {
		name string
		err  error
		want []string
	}{
		{"two steps", two, two},
		{"two steps, wrapped and joined", fmt.Errorf("lock: %w", errors.Join(errors.New("refused"), two)), two},
		{"one step", stepped{"chmod o-w a"}, nil},
		{"no step", stepped{}, nil},
		{"an error of another kind", errors.New("the disk went away"), nil},
		{"no error", nil, nil},
	} {
		if got := model.StepsOf(c.err); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
