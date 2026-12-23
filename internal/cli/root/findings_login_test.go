package root

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// noWithdrawn is a medium whose withdrawn list is not read, saying a login.
type noWithdrawn struct{ port.Medium }

func (noWithdrawn) Withdrawn(context.Context, string) (model.TipFile, error) {
	return model.TipFile{}, errors.New(loginSaid)
}

// noWrites is a writer that replaces no file, saying a login.
type noWrites struct{ port.Writer }

func (noWrites) Replace(model.Root, string, []byte) error { return errors.New(loginSaid) }

// TestACheckThatGoesOnSaysNoLoginInARow: check and status in a project whose
// withdrawn list is not read, or is read and not recorded, go on to their end and
// say why in a row, without the login the error quotes: on the screen and in the
// document, with a names list and with none.
//
// Risk: an error's text in a row of a run that ends done.
func TestACheckThatGoesOnSaysNoLoginInARow(t *testing.T) {
	t.Parallel()
	for _, list := range []string{"", endingsList} {
		for how, c := range map[string]struct {
			fail func(j *journalProcess)
			says string
		}{
			"not read": {func(j *journalProcess) {
				medium := j.p.World.Medium
				j.p.Medium = func(string) (port.Medium, error) { return noWithdrawn{medium}, nil }
			}, "the withdrawn list could not be read"},
			"not recorded": {func(j *journalProcess) { j.p.World.Writer = noWrites{j.p.World.Writer} }, "the withdrawn list was read but not recorded: "},
		} {
			for _, args := range [][]string{{"check"}, {"check", "--json"}, {"status"}, {"status", "--json"}} {
				name := strings.Join(append(slices.Clone(args), how), " ")
				if list != "" {
					name += " under a list"
				}
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply")
					if code := j.run(); code != exit.Done {
						t.Fatalf("init ends %d\n%s", code, j.told())
					}
					j.sc.out.Seed("/", nil)
					j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json"),
						".gragas/state.json": `{"format":2}` + "\n"})
					c.fail(j)
					if list != "" {
						j.sc.out.SeedOutside(namesAt(), list)
						j.p.Config.NamesFile = namesAt()
					}
					var out strings.Builder
					before := len(j.told() + sayOf(j))
					j.p.Args, j.p.Stdout = args, &out
					code := j.run()
					said := (j.told() + sayOf(j))[before:] + out.String()
					if code != exit.Done || !strings.Contains(said, c.says) || strings.Contains(said, "zq12pw") || strings.Contains(said, "someone") {
						t.Errorf("exit %d, want %q and no login:\n%s", code, c.says, said)
					}
					// under a list a reason that came ready made is left out whole
					if left := how == "not read" && list != ""; !left && !strings.Contains(said, "it may hold a login") {
						t.Errorf("no login is said to be hidden:\n%s", said)
					}
				})
			}
		}
	}
}
