package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestAMoveOfThePartsRefusesAFlagItDoesNotTake: over a set up project, --parts
// with a flag a move has no use for ends as a usage error that names the flag,
// and nothing is written.
// Risk: a flag dropped without a word, and a person who thinks it was taken.
func TestAMoveOfThePartsRefusesAFlagItDoesNotTake(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"--places":        {"--places", "places.json"},
		"--kinds":         {"--kinds", "go"},
		"--name":          {"--name", "x"},
		"--owner":         {"--owner", "me"},
		"--rulebook-kind": {"--rulebook-kind", "company"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, hash := releasedInit(t, nil)
			j, _ := releasedInit(t, nil, append([]string{"--parts", "base,std", "--apply"}, args...)...)
			pin := `{"content_hash":"` + hash + `","format":1,"rulebook":"demo","source":"` + lineFrom +
				`","tags":["part:base","kind:go"],"version":"1.0.0"}` + "\n"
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
