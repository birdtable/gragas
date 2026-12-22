package coreapi_test

import (
	"errors"
	"io/fs"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestMaskRefusalHidesAListedNameAndKeepsTheError: a refusal's message and
// hint and any other error are said with the list's names hidden, errors.Is
// and errors.As still see them, and a list that cannot be read is the error.
// Risk: a rule command says a listed name, or turns a refusal into a failure.
func TestMaskRefusalHidesAListedNameAndKeepsTheError(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedOutside("/names", "zorbquux\n")
	owned := w.Ports().Owned
	if err := coreapi.MaskRefusal(owned, "/names", nil); err != nil {
		t.Errorf("no error gave %v", err)
	}
	err := coreapi.MaskRefusal(owned, "/names", &model.RuleRefused{Msg: "row zorbquux.go.1", Hint: "see zorbquux"})
	refused, ok := errors.AsType[*model.RuleRefused](err)
	if !ok || refused.Msg != "row <name>.go.1" || refused.Hint != "see <name>" {
		t.Errorf("refusal %#v", err)
	}
	err = coreapi.MaskRefusal(owned, "/names", &model.RuleRefused{Msg: "no tag for zorbquux", NotReady: true})
	if refused, ok = errors.AsType[*model.RuleRefused](err); !ok || !refused.NotReady || refused.Msg != "no tag for <name>" {
		t.Errorf("not ready %#v", err)
	}
	err = coreapi.MaskRefusal(owned, "/names", &fs.PathError{Op: "read", Path: "zorbquux", Err: fs.ErrNotExist})
	if !errors.Is(err, fs.ErrNotExist) || err.Error() != "read <name>: file does not exist" {
		t.Errorf("error %v", err)
	}
	w.SeedRefused("/bad", porttesting.Refused{Why: "another account can write it", Fix: "chmod 600"})
	err = coreapi.MaskRefusal(owned, "/bad", errors.New("row zorbquux"))
	if err == nil || err.Error() == "row zorbquux" {
		t.Errorf("a list that cannot be read gave %v", err)
	}
}
