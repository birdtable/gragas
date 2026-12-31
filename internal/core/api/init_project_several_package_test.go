package coreapi_test

import (
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// packagedSecond is a project to be set up over two rulebooks, the second's
// release installed as a package.
func packagedSecond(t *testing.T, installed string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	var second map[string]string
	w, _, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		if i == 1 {
			second = tree
		}
		return tree
	})
	root := w.Seed("/work/proj", gitDir()) // a package's place is judged by an absolute root
	files := map[string]string{}
	for at, text := range second {
		files[path.Join(packageIn, at)] = text
	}
	w.Seed(string(root), files)
	f.Installed = &coreapi.InitPackage{Root: root, Name: installed}
	return w, root, f
}

// TestInitTakesTheNamedPackageForOneRulebookOfSeveral: --installed NAME=PACKAGE
// takes that rulebook's release from the package: its lock entry names the
// place, the other names none, and the plan says it once. Risk: the package
// answers for a rulebook it is not the release of.
func TestInitTakesTheNamedPackageForOneRulebookOfSeveral(t *testing.T) {
	t.Parallel()
	w, root, f := packagedSecond(t, "second="+packageNamed)
	change := newProjectInit(t, w, root, f, true)
	shown, ok := change.Preview(t.Context())
	if !ok {
		t.Fatalf("no plan was made, %s: %s", shown.Word, said(shown.Refusal))
	}
	plan := sectionOf(shown.Plan, "what changes")
	for _, want := range []string{"second 1.0.0, taken from the installed package at " + packageIn, "fixture-parent 0.9.0, fetched from " + bookFrom} {
		if !strings.Contains(plan, want) {
			t.Errorf("the plan says\n%s\nand not %q", plan, want)
		}
	}
	if got := strings.Count(plan, "installed package"); got != 1 {
		t.Errorf("the plan names the package %d times:\n%s", got, plan)
	}
	if out := change.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the yes ended %+v, %v", out.Refusal, out.Cause)
	}
	text, _ := w.File(root, project.LockPath)
	lock, err := project.ReadLockRecord(project.LockPath, []byte(text))
	if err != nil || len(lock.Rulebooks) != 2 {
		t.Fatalf("the lock holds %s, %v", text, err)
	}
	if first, second := lock.Rulebooks[0].Package, lock.Rulebooks[1].Package; first != "" || second != packageIn {
		t.Errorf("the lock names the packages %q and %q; want none and %q", first, second, packageIn)
	}
}

// TestInitDoesNotGuessWhichRulebookAPackageIsOf: over several the flag names
// the rulebook, one of those the command names, and no plan and no pin come of
// another form. With one rulebook the form names no other one.
func TestInitDoesNotGuessWhichRulebookAPackageIsOf(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		installed string
		one       bool
		want      string
	}{
		"no rulebook named":     {installed: packageNamed, want: "--installed names no rulebook, and the command names fixture-parent, second: write it as --installed NAME=PACKAGE"},
		"another rulebook":      {installed: "third=" + packageNamed, want: "--installed names the rulebook third, and the command names fixture-parent, second"},
		"an empty rulebook":     {installed: "=" + packageNamed, want: "--installed is the name of an installed package"},
		"an empty package":      {installed: "second=", want: "--installed is the name of an installed package"},
		"a path as the package": {installed: "second=../x", want: "--installed is the name of an installed package"},
		"one rulebook, another": {installed: "second=" + packageNamed, one: true, want: "--installed names the rulebook second, and the command names fixture-parent"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := packagedSecond(t, c.installed)
			if c.one {
				f.More = nil
			}
			_, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "gragas init", Who: "gragas init"}, "run-1", "v0.0.0-test")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("init: %v, want %q", err, c.want)
			}
		})
	}
}
