package root

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARunsRecordJudgesTheFromAddress: the run log's line, each ending that says
// to run the same command again, and a crash hold a --from address only when
// the pin's rule for it finds no fault, in both spellings of the flag and in
// both forms of init, and an ending says that it is left out. Planted failure:
// the arguments not judged.
func TestARunsRecordJudgesTheFromAddress(t *testing.T) {
	t.Parallel()
	const one, two, good = "kumquat", "parsnip", "ssh://git@host.example/r"
	project := []string{"--kind", "project", "--rulebook", "demo", "--tags", "part:core", "--version", "1.0.0"}
	rulebook := []string{"--kind", "rulebook", "--name", "demo", "--owner", "team-a"}
	lock := func(err error) func(p *Process) {
		return func(p *Process) { p.World.Lock = refusingRunLock{err: fmt.Errorf("no: %w", err)} }
	}
	for name, c := range map[string]struct {
		form    []string
		set     func(p *Process)
		code    int
		again   bool // the run ends before its record, on the line to run again
		stopped bool // the run is stopped before it begins
	}{
		"a project, refused":     {project, func(*Process) {}, exit.Usage, false, false},
		"a rulebook, applied":    {rulebook, func(*Process) {}, exit.Done, false, false},
		"a held lock":            {project, lock(port.ErrHeld), exit.Busy, true, false},
		"a carried state folder": {rulebook, lock(port.ErrCarried), exit.Refused, true, false},
		"another account's lock": {project, lock(port.ErrNotOwner), exit.Refused, true, false},
		"a stop before the lock": {rulebook, lock(context.Canceled), exit.Failed, true, true},
		"a crash": {rulebook, func(p *Process) {
			p.History = func(string) (port.History, error) { panic(boom) }
		}, exit.Failed, false, false},
	} {
		for spelt, from := range map[string]string{
			"no slash in it": "https://someone:" + one + "-" + two + "@host.example/r",
			"a slash in it":  "https://someone:" + one + "/" + two + "@host.example/r",
			"no scheme":      one + "-" + two + "@host.example/r",
			"a git host's":   one + "-" + two + "@host.example:org/r",
			"a good one":     good,
		} {
			for how, flag := range map[string][]string{"two words": {"--from", from}, "one word": {"--from=" + from}} {
				for _, json := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/%s/json %v", name, spelt, how, json), func(t *testing.T) {
						t.Parallel()
						args := slices.Concat(c.form, flag, []string{"--apply"})
						if json {
							args = append(args, "--json")
						}
						j := initProcess(t, nil, args...)
						var log porttest.Fake
						var out strings.Builder
						j.p.Runs, j.p.Stdout = log.RunLog(), &out
						c.set(&j.p)
						ctx, stop := context.WithCancel(t.Context())
						defer stop()
						if c.stopped {
							stop()
						}
						code := Execute(ctx, j.p)
						all := j.told() + sayOf(j) + out.String()
						kept := all
						if !c.again {
							if len(log.Runs) != 1 {
								t.Fatalf("%d runs in the log, want one\n%s", len(log.Runs), all)
							}
							kept = fmt.Sprintf("%+v", *log.Runs[0])
							all += kept
						}
						if from == good {
							if !strings.Contains(kept, good) {
								t.Errorf("a good address is not kept as typed:\n%s", kept)
							}
							return
						}
						says := "(not shown)"
						if c.again {
							says = addressLeftOut
						}
						if code != c.code || !strings.Contains(kept, says) {
							t.Errorf("exit %d, want %d, and the address said to be left out:\n%s", code, c.code, kept)
						}
						if strings.Contains(all, one) || strings.Contains(all, two) {
							t.Errorf("the run keeps or says a part of it:\n%s", all)
						}
					})
				}
			}
		}
	}
}

// notThere is a tree that holds no folder typed.
type notThere struct {
	port.Tree
	typed string
}

func (n notThere) Open(dir string) (model.Root, error) {
	if dir == n.typed {
		return "", fmt.Errorf("open %s: %w", dir, fs.ErrNotExist)
	}
	return n.Tree.Open(dir)
}

// TestAFolderTypedAsAnAddressIsNotRecorded: plugin add reads a folder, and an
// address with a login typed in its place is in no part of the run log's
// record. Planted failure: the value of --from judged alone.
func TestAFolderTypedAsAnAddressIsNotRecorded(t *testing.T) {
	t.Parallel()
	const secret = "kumquat"
	typed := "https://someone:" + secret + "@host.example/r"
	j := newJournal(t, nil, "plugin", "add", typed, "--apply")
	j.p.World.Tree = notThere{Tree: j.p.World.Tree, typed: typed}
	var log porttest.Fake
	j.p.Runs = log.RunLog()
	j.p.History = func(string) (port.History, error) { return j.p.World.History, nil }
	code := Execute(t.Context(), j.p)
	if code == exit.Done || len(log.Runs) != 1 || strings.Contains(j.told(), "hit a bug") {
		t.Fatalf("exit %d, %d runs in the log, want a refusal and one run\n%s", code, len(log.Runs), j.told())
	}
	all := fmt.Sprintf("%+v", *log.Runs[0]) + j.told() + sayOf(j)
	if strings.Contains(all, secret) || !strings.Contains(strings.Join(log.Runs[0].Argv, " "), "plugin add (not shown) --apply") {
		t.Errorf("the run keeps or says the address:\n%s", all)
	}
}
