package coreapi_test

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheRemedyOfAMissingTaskfileSaysWhatToWrite: the finding knows that no
// Taskfile is there, so its remedy says what to write and where its names are.
// Risk: a first run is told to mend what is not there. Planted failure: the
// remedy every finding of the tiers gets.
func TestTheRemedyOfAMissingTaskfileSaysWhatToWrite(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), map[string]string{"go.mod": "module example.org/p\n"}, "go")
	a := asked()
	a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	want := "write Taskfile.yml with a task under tasks: for each tier named here, then run the check again, " +
		"which names what each still lacks; or write an exception for the rule with its end day in " + project.ExemptionsFile
	if f := ofKind(got, model.GateTierContract); len(f) != 1 || f[0].Fix != want {
		t.Errorf("findings of the tiers = %+v, want one with the fix %q", f, want)
	}
}

// TestACILineWithNoFileToNameIsASentenceOfItsOwn: where gragas knows no CI
// here there is no file to add to, and the fix says so.
// Risk: a fix that reads "add to no file". Planted failure: the reason put
// where the file's name goes.
func TestACILineWithNoFileToNameIsASentenceOfItsOwn(t *testing.T) {
	t.Parallel()
	files := wired()
	delete(files, wiredCI)
	want := "gragas can name no file for this line, since no CI gragas knows is set up here; " +
		"run it as a step of your CI, after the install: " + wiredCILine
	for _, f := range ofKind(wiringOf(t, files), model.GateWiringMissing) {
		if f.Entity == "the CI line" {
			if f.Fix != want {
				t.Errorf("the fix = %q, want %q", f.Fix, want)
			}
			return
		}
	}
	t.Error("no finding of the CI line")
}
