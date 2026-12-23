package coreapi_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// refusingMedium is a medium whose adapter refuses every release with err.
type refusingMedium struct {
	port.Medium
	err error
}

func (m refusingMedium) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, m.err
}

// refusedSource is an adapter's refusal that a port's own error stands beneath.
type refusedSource struct{ model.Refusal }

func (e refusedSource) Error() string { return e.Observed() }
func (e refusedSource) Unwrap() error { return fs.ErrPermission }

// hintedSource is one with a hint and no steps.
type hintedSource struct{ seen, hint string }

func (e hintedSource) Error() string    { return e.seen }
func (e hintedSource) Unwrap() error    { return fs.ErrPermission }
func (e hintedSource) Word() model.Word { return model.Refused }
func (e hintedSource) Observed() string { return e.seen }
func (e hintedSource) Hint() string     { return e.hint }

// TestARefusalBeneathAFetchErrorIsSaidMasked: a refusal an adapter gives in
// its own words, quoting the source, is said with neither a listed name nor a
// login, on its own word, by a project's fetch and a rulebook's, and the
// port's error is still found beneath. Risk: the command takes the adapter's
// refusal from under the masked error and prints it.
func TestARefusalBeneathAFetchErrorIsSaidMasked(t *testing.T) {
	t.Parallel()
	for where, c := range map[string]struct {
		quoted, want, gone string
		hinted             bool
	}{
		"a listed name":         {quoted: "/src/" + madeUpName + "/book", want: "<name>", gone: madeUpName},
		"a login":               {quoted: "https://bob:zq@example.com/book.git", want: "may hold a login", gone: "bob:zq"},
		"a name in a hint only": {quoted: "/src/" + madeUpName + "/book", want: "<name>", gone: madeUpName, hinted: true},
	} {
		seen, err := model.NewRefusal(model.Refused, c.quoted+" is a folder on this machine", nil, "mend "+c.quoted)
		if err != nil {
			t.Fatal(err)
		}
		refusing := func(p port.Ports) port.Ports {
			var said error = refusedSource{seen}
			if c.hinted {
				said = hintedSource{"the source is a folder on this machine", "mend " + c.quoted}
			}
			p.Medium = refusingMedium{p.Medium, said}
			return p
		}
		project := pinnedWorld(t, "format: 1\nwithdrawn: []\n")
		project.SeedOutside("/names", madeUpName+"\n")
		_, projects := coreapi.FetchAt(t.Context(), refusing(project.Ports()), fetchRepo, pinFile, coreapi.FetchAsk{NamesFile: "/names"})
		tag, _ := parentRelease(standIn(t))
		book, root := completedWith(t, tag)
		book.SeedOutside("/names", madeUpName+"\n")
		_, rulebooks := coreapi.FetchParent(t.Context(), refusing(book.Ports()), root, parentReleases(book), coreapi.FetchAsk{NamesFile: "/names"})
		for form, got := range map[string]error{"a project": projects, "a rulebook": rulebooks} {
			ref, ok := coreapi.AsRefusal(got)
			if !ok || !errors.Is(got, fs.ErrPermission) {
				t.Errorf("%s, %s: %v, want the refusal, with the port's error beneath", where, form, got)
				continue
			}
			shown := ref.Observed() + "\n" + strings.Join(ref.Steps(), "\n")
			if ref.Word() != model.Refused || !strings.Contains(shown, c.want) || strings.Contains(shown+got.Error(), c.gone) {
				t.Errorf("%s, %s: %s says %q and %q", where, form, ref.Word(), shown, got)
			}
		}
	}
}

// steppedSource is an adapter's error that carries the lines to type and is no
// refusal: it has no Observed.
type steppedSource struct{ steps []string }

func (e steppedSource) Error() string   { return "the source cannot be trusted" }
func (e steppedSource) Unwrap() error   { return fs.ErrPermission }
func (e steppedSource) Steps() []string { return e.steps }

// TestTheStepsBeneathAFetchErrorAreSaidMasked: the lines to type that an
// error carries beneath are said with neither a listed name nor a login, by a
// project's fetch and a rulebook's, and the error is still found. Risk: the
// command prints the adapter's steps as they are.
func TestTheStepsBeneathAFetchErrorAreSaidMasked(t *testing.T) {
	t.Parallel()
	source := steppedSource{[]string{"mend /src/" + madeUpName + "/book", "then clone https://bob:zq@example.com/book.git"}}
	refusing := func(p port.Ports) port.Ports {
		p.Medium = refusingMedium{p.Medium, source}
		return p
	}
	project := pinnedWorld(t, "format: 1\nwithdrawn: []\n")
	project.SeedOutside("/names", madeUpName+"\n")
	_, projects := coreapi.FetchAt(t.Context(), refusing(project.Ports()), fetchRepo, pinFile, coreapi.FetchAsk{NamesFile: "/names"})
	tag, _ := parentRelease(standIn(t))
	book, root := completedWith(t, tag)
	book.SeedOutside("/names", madeUpName+"\n")
	_, rulebooks := coreapi.FetchParent(t.Context(), refusing(book.Ports()), root, parentReleases(book), coreapi.FetchAsk{NamesFile: "/names"})
	for form, got := range map[string]error{"a project": projects, "a rulebook": rulebooks} {
		steps := strings.Join(model.StepsOf(got), "\n")
		if !errors.Is(got, fs.ErrPermission) || !strings.Contains(steps, "<name>") || !strings.Contains(steps, "may hold a login") {
			t.Errorf("%s: %v, steps %q", form, got, steps)
		}
		if strings.Contains(steps, madeUpName) || strings.Contains(steps, "bob:zq") {
			t.Errorf("%s: the steps say %q", form, steps)
		}
	}
}
