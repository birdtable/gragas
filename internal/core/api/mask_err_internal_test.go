package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAnErrorAndARefusalSayNoLoginWithNoNamesList: a login in either is hidden
// with no list, errors.Is and errors.As find what they found, and where
// nothing is hidden the same error comes back.
//
// Risk: a password from a row or a path is said, or an error is made anew for
// nothing.
func TestAnErrorAndARefusalSayNoLoginWithNoNamesList(t *testing.T) {
	t.Parallel()
	const login = "https://someone:zq12pw@host.example/x"
	plain := fmt.Errorf("read a row: %w", fs.ErrNotExist)
	told := fmt.Errorf("read %s: %w", login, fs.ErrNotExist)
	if got := maskErr(nil, plain); any(got) != any(plain) {
		t.Errorf("an error with nothing to hide came back as %#v", got)
	}
	if got := maskErr(nil, told); strings.Contains(got.Error(), "zq12pw") || !errors.Is(got, fs.ErrNotExist) {
		t.Errorf("an error with a login is said as %q", got)
	}
	refused := func(msg, hint string) error { return &model.RuleRefused{Msg: msg, Hint: hint, NotReady: true} }
	clean := refused("the rulebook would not hold", "fix what it names")
	if got := MaskRefusal(nil, "", clean); any(got) != any(clean) {
		t.Errorf("a refusal with nothing to hide came back as %#v", got)
	}
	for _, err := range []error{refused("no row "+login, "give another"), refused("no row", "see "+login)} {
		got, ok := errors.AsType[*model.RuleRefused](MaskRefusal(nil, "", err))
		if !ok || !got.NotReady || strings.Contains(got.Msg+got.Hint, "zq12pw") {
			t.Errorf("a refusal with a login is said as %#v", got)
		}
	}
}
