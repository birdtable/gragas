package audit_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

const spawns = "package a\n\nfunc f() {\n\tgo f()\n}\n"

func raceRead(taskfile string) audit.RaceRead {
	return audit.ReadRace(audit.TierInput{
		Repo:    fstest.MapFS{"Taskfile.yml": {Data: []byte(taskfile)}},
		Sources: []audit.Source{{Tool: audit.TaskTool, Files: []string{"Taskfile.yml"}}},
	})
}

func raceRun(read audit.RaceRead, files ...string) (found []string, rows string) {
	var in []audit.GoFile
	for i := 0; i+1 < len(files); i += 2 {
		in = append(in, audit.GoFile{Path: files[i], Text: files[i+1]})
	}
	fs, ns := audit.CheckRace(audit.RepoRules{audit.KeyRace: "x.y.1"}, in, read)
	for _, f := range fs {
		found = append(found, fmt.Sprintf("%s:%d %s", f.File, f.Line, f.Missing))
	}
	for _, n := range ns {
		rows += n.Why + "; "
	}
	return found, rows
}

func TestRaceIsAskedWhereAGoroutineStarts(t *testing.T) {
	t.Parallel()
	plain := raceRead("version: '3'\ntasks:\n  full:\n    cmds: [go test ./...]\n")
	got, rows := raceRun(plain, "b.go", spawns, "a.go", spawns)
	if len(got) != 1 || !strings.HasPrefix(got[0], "a.go:4 ") || !strings.Contains(got[0], "errgroup") {
		t.Errorf("found %q, rows %q, want one at a.go:4 naming the forms not seen", got, rows)
	}
	got, rows = raceRun(plain, "a.go", "package a\n")
	if len(got) != 0 || !strings.Contains(rows, "no go statement") {
		t.Errorf("no goroutine: found %q, rows %q", got, rows)
	}
	got, rows = raceRun(plain, "a.go", "package a\nfunc {", "b.go", spawns)
	if len(got) != 1 || !strings.Contains(rows, "a.go cannot be parsed") {
		t.Errorf("a file that does not parse: found %q, rows %q", got, rows)
	}
}

func TestRaceCommandsOfTheTiers(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tasks  string
		raced  bool
		unread bool
	}{
		"in full":              {"  full:\n    cmds: [go test -race ./...]\n", true, false},
		"in release":           {"  release:\n    cmds: [gotestsum -- -race ./...]\n", true, false},
		"through a call":       {"  full:\n    cmds: [{task: t}]\n  t:\n    cmds: [go test -count=1 -race ./...]\n", true, false},
		"in another task":      {"  pre-push:\n    cmds: [go test -race ./...]\n", false, false},
		"not a test":           {"  full:\n    cmds: [go build -race ./...]\n", false, false},
		"part of another word": {"  full:\n    cmds: [go test -run=a-race ./...]\n", false, false},
		"a skipped member":     {"  full:\n    cmds: [{cmd: go test -race ./..., platforms: [linux]}]\n", false, false},
		"flags by a variable":  {"  full:\n    cmds: ['go test {{.FLAGS}} ./...']\n", false, true},
	} {
		got := raceRead("version: '3'\ntasks:\n" + c.tasks)
		if got.Raced != c.raced || (got.Unread != "") != c.unread {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
