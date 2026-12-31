package project_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPinNamesTheProjectsOwnRules: own names one folder inside the project and
// name the word its rules' ids begin with; one without the other is refused, as
// is a folder that is not inside and a name no id can begin with.
//
// Risk: rules are read from outside the project.
func TestAPinNamesTheProjectsOwnRules(t *testing.T) {
	t.Parallel()
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(with(t, "own", "rules", "name", "acme")))
	if err != nil || pin.Own != "rules" || pin.Name != "acme" || pin.Rulebook != "fixture-base" {
		t.Fatalf("ParsePin = %+v, %v; want own rules of acme", pin, err)
	}
	data, err := project.RenderPin(pin)
	if err != nil {
		t.Fatal(err)
	}
	again, err := project.ParsePin(pinNames(t), pinFile, data)
	if err != nil || !reflect.DeepEqual(again, pin) {
		t.Errorf("the pin written reads as %+v, %v; want %+v", again, err, pin)
	}

	const at = pinFile + ":1: "
	for doc, want := range map[string]string{
		with(t, "own", "rules"):                      at + "has own and no name: name the word the ids of your own rules begin with, as acme",
		with(t, "name", "acme"):                      at + "has name and no own: it is the word your own rules' ids begin with; write own, their folder, or take name out",
		with(t, "own", 1, "name", "acme"):            at + "own must be the folder of your own rules, a string, and it is a number",
		with(t, "own", "rules", "name", 1):           at + "name must be the word your own rules' ids begin with, a string, and it is a number",
		with(t, "own", "rules", "name", "Acme-1"):    at + `name "Acme-1" begins no rule's id: write small letters alone, as acme`,
		with(t, "own", "rules", "name", "gragas"):    at + "name gragas is gragas's own: name your project",
		with(t, "own", "", "name", "acme"):           at + "own is empty: write the folder of your own rules",
		with(t, "own", ".", "name", "acme"):          at + "own is the project's own folder: write one folder inside it",
		with(t, "own", "../up", "name", "acme"):      at + "own leaves the project: write a folder inside it, with no .. step",
		with(t, "own", "/etc", "name", "acme"):       at + "own is absolute: write the folder relative to the project",
		with(t, "own", "a//b", "name", "acme"):       at + "own is not a clean path: write it slash-separated, with no empty or . step and no slash at the end",
		with(t, "own", "git@host:x", "name", "acme"): at + "own is an address: write a folder of the project",
	} {
		refused(t, doc, want)
	}
}

// TestAProjectsOwnFolderIsOpenedInsideIt: Load opens the folder own names, for
// a pin of a folder and of a release alike, and refuses one that is not there,
// is a file or leads out of the repository.
//
// Risk: a link in the folder's place reads files of anyone's choosing.
func TestAProjectsOwnFolderIsOpenedInsideIt(t *testing.T) {
	t.Parallel()
	pin := strings.Replace(cleanPin, `"format":1`, `"own":"ours","name":"acme","format":1`, 1)
	released := strings.Replace(pin, `"source":"rulebook"`, `"source":"https://host.example/r","version":"1.0.0"`, 1)
	for name, c := range map[string]struct {
		pin, file string
		outside   bool
		says      string
	}{
		"a folder":             {pin: pin, file: "ours/x"},
		"beside a release":     {pin: released, file: "ours/x"},
		"not there":            {pin: pin, file: "other/x", says: "the folder of your own rules ours is not there"},
		"not there, a release": {pin: released, file: "other/x", says: "the folder of your own rules ours is not there"},
		"a file":               {pin: pin, file: "ours", says: "the folder of your own rules ours is a file, not a folder"},
		"leads out":            {pin: released, file: "ours/x", outside: true, says: "the folder of your own rules ours leaves the repository"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed(repoDir, git(map[string]string{".gragas/pin.json": c.pin, "rulebook/parts.yaml": "x\n", c.file: "x\n"}))
			p := w.Ports()
			tree := p.Tree
			if c.outside {
				tree = unopened{tree, port.ErrOutside}
			}
			l, err := project.Load(tree, p.FileNames, repoDir, pinName)
			if c.says != "" {
				if err == nil || !strings.Contains(err.Error(), c.says) {
					t.Fatalf("Load = %v, want it to say %q", err, c.says)
				}
				return
			}
			want, werr := p.Tree.OpenIn(root, "ours")
			if err != nil || werr != nil || l.Own != want {
				t.Errorf("Load = %q, %v, %v; want the own folder %q", l.Own, err, werr, want)
			}
		})
	}
}
