package coreapi_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnErrorOfSeveralThatQuotesNothingKeepsItsOwnWords: with a names list, an
// error of several errors that quotes no refusal still says its operation and
// its path, a listed name in them hidden, and words that may hold a login are
// not shown, as a member of a join too. Risk: an operation and a path lost, or
// a name or a login shown with them.
func TestAnErrorOfSeveralThatQuotesNothingKeepsItsOwnWords(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", madeUpName+"\n")
	two := func(path string) error {
		return fmt.Errorf("read %s: %w: %w", path, errors.New("denied"), errors.New("closed"))
	}
	_, refused := project.ParseHeldChecks(checksFile, []byte("{\n"))
	for name, c := range map[string]struct {
		err  error
		want []string
	}{
		"a name in a path":         {two("/x/" + madeUpName), []string{"read /x/<name>: denied: closed"}},
		"a login":                  {two("--token=madeupsecret"), []string{"(not shown: it may hold a login)"}},
		"a member of a join":       {errors.Join(refused, two("/x/"+madeUpName)), []string{"read /x/<name>: denied: closed"}},
		"a login in such a member": {errors.Join(refused, two("--token=madeupsecret")), []string{"(not shown: it may hold a login)"}},
	} {
		got := coreapi.MaskedRefusal(w.Ports().Owned, "/names", c.err).Error()
		if strings.Contains(got, madeUpName) || strings.Contains(got, "madeupsecret") {
			t.Errorf("%s: %q", name, got)
		}
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q, want %q", name, got, want)
			}
		}
	}
}

// TestAJoinedLoginIsNotSaidWithNoNamesList: a refusal joined with an error of
// its own words, and no list to read. Risk: the second's login is said.
func TestAJoinedLoginIsNotSaidWithNoNamesList(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	_, refused := project.ParseHeldChecks(checksFile, []byte("{\n"))
	cause := errors.New("git@host: denied")
	err := coreapi.MaskedRefusal(w.Ports().Owned, "", errors.Join(refused, cause))
	got := err.Error()
	if strings.Contains(got, "git@host") || !strings.Contains(got, "denied") || !strings.Contains(got, refused.Error()) || !errors.Is(err, cause) {
		t.Errorf("said %q", got)
	}
}

// TestAnErrorHidesTheWordsThatMayHoldALogin: with a names list and with none,
// a word that holds a login is hidden by itself, and the whole error when what
// is left still tells one or a password may be cut at a space. Risk: a login is
// said, or ssh's own words are hidden with the address. Planted failure: the
// whole error hidden over one word.
func TestAnErrorHidesTheWordsThatMayHoldALogin(t *testing.T) {
	t.Parallel()
	const hidden = "(not shown: it may hold a login)"
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", madeUpName+"\n")
	for said, want := range map[string]string{
		"git@host.example: Permission denied (publickey)": hidden + " Permission denied (publickey)",
		"fetch " + hidden + " denied":                     "fetch " + hidden + " denied",
		"no release tool@host.example there":              "no release " + hidden + " there",
		"no release tool@1.2.3 there":                     "no release tool@1.2.3 there",
		"asked 'host/r?zq1x' twice":                       "asked '" + hidden + "' twice",
		"read --token=madeupsecret: denied":               hidden,
		"read --token madeupsecret: denied":               hidden,
		"ran --token zq@1x: denied":                       hidden,
		"fetch https://bob:zq1x@host: denied":             "fetch " + hidden + " denied",
		"fetch https://bob:zq 1x@host: denied":            hidden,
		"fetch https://bob:zq 1 x@host: denied":           hidden,
		"fetch https://bob:zq@1 mid x@host: denied":       hidden,
		`ran -u "b@x.example:zq 1x": denied`:              hidden,
	} {
		cause := errors.New(said)
		for list, namesFile := range map[string]string{"a list": "/names", "no list": ""} {
			err := coreapi.MaskedRefusal(w.Ports().Owned, namesFile, fmt.Errorf("%w", cause))
			if err.Error() != want || !errors.Is(err, cause) {
				t.Errorf("%s: %q said as %q, want %q", list, said, err, want)
			}
		}
	}
}
