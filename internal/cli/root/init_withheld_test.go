package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestInitWithALineWithheldWritesNothing: init says what to add by hand and
// then plans, and one read of the names list fails, each read of the run in
// turn. The lines to add are said whole or not at all; where one is withheld
// the run ends not ready before the plan, given --apply too, and says so.
//
// Risk: a person pastes lines with one missing that nobody sees is gone, under
// an ending that says done.
func TestInitWithALineWithheldWritesNothing(t *testing.T) {
	t.Parallel()
	project := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base"}
	rulebook := []string{"--kind", "rulebook", "--name", "demo", "--owner", "team-a"}
	for name, c := range map[string]struct {
		made   func(t *testing.T, args ...string) *journalProcess
		args   []string
		writes string
	}{
		"a project": {func(t *testing.T, args ...string) *journalProcess {
			t.Helper()
			j, _ := releasedInit(t, nil, args...)
			return j
		}, project, pinPath},
		"a project whose tool runs behind the block": {func(t *testing.T, args ...string) *journalProcess {
			t.Helper()
			return blockInit(t, "loads", args...)
		}, nil, pinPath},
		"a rulebook": {func(t *testing.T, args ...string) *journalProcess {
			t.Helper()
			return initProcess(t, nil, args...)
		}, rulebook, "rulebook.json"},
	} {
		for _, apply := range []bool{false, true} {
			run := func(at int) (j *journalProcess, code, reads int) {
				args := slices.Clone(c.args)
				if apply {
					args = append(args, "--apply")
				}
				j = c.made(t, args...)
				j.sc.out.SeedOutside(namesAt(), "elsewhere\n")
				j.p.Config.NamesFile, j.p.World.Owned = namesAt(), onceUnread{j.p.World.Owned, at, &reads}
				code = j.run()
				return j, code, reads
			}
			j, code, reads := run(0)
			whole := linesToAdd(j)
			if len(whole) < 2 || j.has(c.writes) != apply || (code == exit.Done) != apply {
				t.Fatalf("%s, apply %v: exit %d, %d lines:\n%s", name, apply, code, len(whole), j.told()+sayOf(j))
			}
			cut := 0
			for at := 1; at <= reads; at++ {
				j, code, _ := run(at)
				said, text := linesToAdd(j), j.told()+sayOf(j)
				if slices.Equal(said, whole) {
					continue
				}
				if len(said) > len(whole) || !slices.Equal(said, whole[:len(said)]) {
					t.Errorf("%s, apply %v, read %d fails: the lines have a gap:\n%s", name, apply, at, text)
				}
				if code != exit.NotReady || j.has(c.writes) || !strings.Contains(text, "the names file could not be read") {
					t.Errorf("%s, apply %v, read %d fails: exit %d, want %d, nothing written and why:\n%s", name, apply, at, code, exit.NotReady, text)
				}
				if strings.Contains(text, "the report is not shown whole: the names file could not be read") {
					cut++
				}
			}
			if cut == 0 {
				t.Errorf("%s, apply %v: no run says that its report is not shown whole", name, apply)
			}
		}
	}
}

// linesToAdd is every line said as it came, then the lines of the block of the
// ending that says what to add to a project.
func linesToAdd(j *journalProcess) []string {
	out := slices.Clone(j.sc.out.Said)
	for _, screen := range j.sc.out.Shown {
		for _, b := range screen.Blocks() {
			if l, ok := b.(model.List); ok && len(l.Items) > 0 && strings.HasPrefix(l.Items[0], "Add these to the project") {
				out = append(out, l.Items...)
			}
		}
	}
	return out
}

// TestAPickerWithALineWithheldAsksForThePartsByName: the parts of a release are
// numbered to be picked, and one read of the names list fails, each read of the
// run in turn. The numbers are asked for under the whole list of parts alone;
// where it is not shown, the parts are asked for by name, and the run goes on.
//
// Risk: a number picks a part that was never shown.
func TestAPickerWithALineWithheldAsksForThePartsByName(t *testing.T) {
	t.Parallel()
	const numbers, typed = "The numbers of the parts to follow", "The parts of the rulebook to follow"
	_, hash := releasedInit(t, nil)
	run := func(at int, answers ...string) (j *journalProcess, reads int) {
		j, _ = releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--content-hash", hash)
		j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: answers})
		j.sc.out.SeedOutside(namesAt(), "elsewhere\n")
		j.p.Config.NamesFile, j.p.World.Owned = namesAt(), onceUnread{j.p.World.Owned, at, &reads}
		j.run()
		return j, reads
	}
	asked := func(j *journalProcess, question string) bool {
		return slices.ContainsFunc(j.sc.out.Asked, func(q string) bool { return strings.Contains(q, question) })
	}
	of := func(j *journalProcess) (picker []string) {
		for _, line := range j.sc.out.Said {
			if strings.HasPrefix(line, "Layer ") || strings.Contains(line, ". [") {
				picker = append(picker, line)
			}
		}
		return picker
	}
	j, reads := run(0, "2", "", "n")
	whole := of(j)
	if len(whole) != 4 || !asked(j, numbers) {
		t.Fatalf("the picker is %q, asked %q:\n%s", whole, j.sc.out.Asked, j.told())
	}
	byName := 0
	for at := 1; at <= reads; at++ {
		j, _ := run(at, "std", "", "n")
		text := j.told() + sayOf(j)
		switch shown := of(j); {
		case asked(j, numbers) && !slices.Equal(shown, whole):
			t.Errorf("read %d fails: the numbers are asked for under %q", at, shown)
		case asked(j, typed):
			byName++
			if len(shown) > 0 || !strings.Contains(text, "--parts std") || !strings.Contains(strings.Join(j.sc.diag.Said, "\n"), "the parts are not listed: the names file could not be read") {
				t.Errorf("read %d fails: %q is shown; want none, why, and the part typed in the line to apply:\n%s", at, shown, text)
			}
		}
	}
	if byName == 0 {
		t.Error("no run asks for the parts by name")
	}
}

// TestInitWithAnAnswersLineWithheldWritesNothing: a person gives a number that
// is not on the list of parts, and one read of the names list fails, each read
// of the run in turn. Where the line that says so is withheld, no line to add
// comes after it, and the run ends not ready with nothing written, whatever the
// person answers next.
//
// Risk: the lines to add stand under a list that ends too early, as if the
// report were whole.
func TestInitWithAnAnswersLineWithheldWritesNothing(t *testing.T) {
	t.Parallel()
	const line, numbers = "7 is not a number of the list", "The numbers of the parts to follow"
	run := func(at int) (j *journalProcess, code, reads int) {
		j = kindsInit(t, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--kinds", "go")
		j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"", "7", "2", "y"}})
		j.sc.out.SeedOutside(namesAt(), "elsewhere\n")
		j.p.Config.NamesFile, j.p.World.Owned = namesAt(), onceUnread{j.p.World.Owned, at, &reads}
		code = j.run()
		return j, code, reads
	}
	j, code, reads := run(0)
	whole := j.sc.out.Said
	place := slices.Index(whole, line)
	if code != exit.Done || place < 1 || place == len(whole)-1 || !j.has(pinPath) {
		t.Fatalf("exit %d, the line at %d of %q:\n%s", code, place, whole, j.told())
	}
	cut := 0
	for at := 1; at <= reads; at++ {
		j, code, _ := run(at)
		said, text := j.sc.out.Said, j.told()+sayOf(j)
		shown := slices.ContainsFunc(j.sc.out.Asked, func(q string) bool { return strings.Contains(q, numbers) })
		if !shown || slices.Contains(said, line) {
			continue
		}
		cut++
		if !slices.Equal(said, whole[:place]) {
			t.Errorf("read %d fails: init says\n%q\nwant\n%q", at, said, whole[:place])
		}
		if code != exit.NotReady || j.has(pinPath) || !strings.Contains(text, "the report is not shown whole: the names file could not be read") {
			t.Errorf("read %d fails: exit %d, want %d, nothing written and why:\n%s", at, code, exit.NotReady, text)
		}
	}
	if cut == 0 {
		t.Error("no run withholds the line")
	}
}
