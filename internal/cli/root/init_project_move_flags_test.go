package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestAMoveOfThePartsRefusesAFlagItDoesNotTake: over a set up project, --tags
// with a flag a move has no use for ends as a usage error that names the flag,
// and nothing is written.
// Risk: a flag dropped without a word, and a person who thinks it was taken.
func TestAMoveOfThePartsRefusesAFlagItDoesNotTake(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"--places":        {"--places", "places.json"},
		"--name":          {"--name", "x"},
		"--owner":         {"--owner", "me"},
		"--rulebook-kind": {"--rulebook-kind", "company"},
		"--installed":     {"--installed", "@example/demo"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, append([]string{"--tags", "part:base,part:std", "--apply"}, args...)...)
			pin := onePin(`"name":"demo","source":"`+lineFrom+
				`","version":"1.0.0"`, `"part:base","kind:go"`)
			j.sc.out.Seed(".", map[string]string{pinPath: pin, ".gragas/lock.json": "{}\n"})
			code := j.run()
			if said := j.told() + sayOf(j); code != exit.Usage || j.sc.closing() != model.Usage || !strings.Contains(said, "does not take "+name+":") {
				t.Errorf("exit %d, want a usage error naming %s\n%s", code, name, said)
			}
			if j.file(pinPath) != pin || j.file(".gragas/lock.json") != "{}\n" || j.has(".gragas/history.jsonl") {
				t.Error("a refused move wrote into the project")
			}
		})
	}
}

// TestAMoveOfThePartsRefusesAnotherTagThanThePins: over a set up project, a
// --tags that says another tag than the pin's is refused with the lines that
// change that tag, whether the parts move or stay, and nothing is written.
// Risk: a kind changed by init, dropped without a word, or a line to paste
// that runs what a pin's tag says.
func TestAMoveOfThePartsRefusesAnotherTagThanThePins(t *testing.T) {
	t.Parallel()
	const kinds = "another tag is changed by gragas tags add kind:library and gragas tags remove kind:go"
	for name, c := range map[string]struct{ kind, typed, want string }{
		"the parts move":               {"kind:go", "part:base,part:std,kind:library", kinds},
		"the same parts, another kind": {"kind:go", "part:base,kind:library", kinds},
		"the same parts, a library":    {"kind:go", "part:base,library:kit", "another tag is changed by gragas tags add library:kit"},
		"a kind alone":                 {"kind:go", "kind:library", kinds},
		"a pin's tag that is no word":  {"kind:x; touch b", "kind:library", "gragas tags remove 'kind:x; touch b'"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, "--tags", c.typed, "--apply")
			pin := onePin(`"name":"demo","source":"`+lineFrom+
				`","version":"1.0.0"`, `"part:base","`+c.kind+`"`)
			j.sc.out.Seed(".", map[string]string{pinPath: pin, ".gragas/lock.json": "{}\n"})
			code := j.run()
			if said := j.told() + sayOf(j); code != exit.Refused || !strings.Contains(said, c.want) {
				t.Errorf("exit %d, want a refusal saying %q\n%s", code, c.want, said)
			}
			if j.file(pinPath) != pin || j.file(".gragas/lock.json") != "{}\n" || j.has(".gragas/history.jsonl") {
				t.Error("a refused move wrote into the project")
			}
		})
	}
}
