package project_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const lockLogin = "https://bob:zq@example.com/x"

// TestALocksRefusalSaysNoLogin: no word a refusal of the lock quotes says a
// login, and a listed name is hidden before the word is escaped. Risk: a
// lock written by hand holds a credential, and its refusal prints it.
func TestALocksRefusalSaysNoLogin(t *testing.T) {
	t.Parallel()
	good, err := project.WriteLockRecord(aLock())
	if err != nil {
		t.Fatal(err)
	}
	for kind, was := range map[string]string{
		"version":        "1.4.0",
		"commit":         strings.Repeat("ab", 20),
		"path":           "rules/a.yaml",
		"digest":         lockSum("a"),
		"plugin name":    "docs",
		"plugin version": "0.3.1",
	} {
		in := strings.Replace(string(good), `"`+was+`"`, `"`+lockLogin+`"`, 1)
		if kind == "plugin name" {
			// a name is quoted only beside another fault of its plugin
			in = strings.Replace(in, `"0.3.1"`, `"latest"`, 1)
		}
		if got := lockRefused(t, []byte(in)).Msg; strings.Contains(got, "bob:zq") {
			t.Errorf("%s: %q", kind, got)
		}
	}
	fe := lockRefused(t, []byte(strings.Replace(string(good), `"1.4.0"`, `"x\tzorbquux"`, 1)))
	fe.Mask(func(s string) string { return strings.ReplaceAll(s, "x\tzorbquux", "<name>") })
	if strings.Contains(fe.Msg, "zorbquux") || !strings.Contains(fe.Msg, "<name>") {
		t.Errorf("a name behind an escape: %q", fe.Msg)
	}
}

// TestAnotherRulebooksLockSaysNoLogin: AtLock quotes the lock's release, which
// is any text that is not empty.
func TestAnotherRulebooksLockSaysNoLogin(t *testing.T) {
	t.Parallel()
	l := project.Loaded{PinPath: ".gragas/pin.json", Pin: model.Pin{Rulebook: "house", Version: "1.4.0"}}
	_, err := project.AtLock(context.Background(), nil, port.Readers{}, l, &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: lockLogin, Version: "1.4.0"}}}, nil)
	var pe *project.PinError
	if !errors.As(err, &pe) || strings.Contains(pe.Error(), "bob:zq") {
		t.Errorf("got %v", err)
	}
}
