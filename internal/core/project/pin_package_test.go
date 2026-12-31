package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const aPackagePin = `{"format": 1}` + "\n"

// TestAPackagesPinMakesNoProject. Risk: a pin that lost its rulebooks, or a
// package's, is read as a project's, which takes its folder out of the check.
func TestAPackagesPinMakesNoProject(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	if _, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(aPackagePin)); err == nil {
		t.Fatal("ParsePin read a pin with no rulebooks")
	}
	if _, err := project.ParsePackagePin(w.Ports().FileNames, "x/.gragas/pin.json", ".gragas/pin.json",
		[]byte(`{"format": 1, "level": [{"for": "all", "is": "warn", "in": [".."]}]}`)); err == nil || !strings.Contains(err.Error(), "no . or .. step") {
		t.Fatalf("a package's in left its folder: %v", err)
	}
}

// TestACommandInAPackagesFolderFindsTheProjectAbove. Risk: a package's pin is
// taken for the project's, and a command there is refused or judges by nothing.
func TestACommandInAPackagesFolderFindsTheProjectAbove(t *testing.T) {
	t.Parallel()
	load := func(files map[string]string) (project.Loaded, error) {
		w := porttest.NewWorld(t)
		w.Seed(repoDir, git(files))
		p := w.Ports()
		return project.LoadPin(p.Tree, p.FileNames, repoDir+"/x", pinName)
	}
	const inner = "x/" + pinName
	l, err := load(map[string]string{pinName: lockedPin, inner: aPackagePin})
	if err != nil || l.PinPath != pinName {
		t.Errorf("under a project: %q, %v", l.PinPath, err)
	}
	if _, err := load(map[string]string{inner: aPackagePin}); err == nil || !strings.Contains(err.Error(), inner+" is a package's pin") {
		t.Errorf("with no project above: %v", err)
	}
	// the root's pin that lost its rulebooks is no package's
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{pinName: aPackagePin}))
	p := w.Ports()
	if _, err := project.LoadPin(p.Tree, p.FileNames, repoDir, pinName); err == nil || !strings.Contains(err.Error(), "has no rulebooks member") {
		t.Errorf("the root's pin with no rulebooks: %v", err)
	}
}
