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
		in = append(in, audit.ReadGoFile(files[i], files[i+1]))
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
	if len(got) != 0 || !strings.Contains(rows, "no go statement was found in the files that were read") {
		t.Errorf("no goroutine: found %q, rows %q", got, rows)
	}
	if _, rows = raceRun(plain, "a.go", spawns, "z.go", "package a\nfunc {"); !strings.Contains(rows, "z.go cannot be parsed") {
		t.Errorf("a later file that does not parse: rows %q", rows)
	}
	got, rows = raceRun(plain, "a.go", "package a\nfunc {", "b.go", spawns)
	if len(got) != 1 || !strings.Contains(rows, "a.go cannot be parsed") {
		t.Errorf("a file that does not parse: found %q, rows %q", got, rows)
	}
}

// full is a task full with the one command.
func full(cmd string) string {
	return "  full:\n    cmds:\n      - '" + strings.ReplaceAll(cmd, "'", "''") + "'\n"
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
		"in a merged task":     {"  full:\n    <<: {cmds: [go test -race ./...]}\n", true, false},
		"in another task":      {"  pre-push:\n    cmds: [go test -race ./...]\n", false, false},
		"not a test":           {"  full:\n    cmds: [go build -race ./...]\n", false, false},
		"part of another word": {"  full:\n    cmds: [go test -run=a-race ./...]\n", false, false},
		"a skipped member":     {"  full:\n    cmds: [{cmd: go test -race ./..., platforms: [linux]}]\n", false, false},
		"flags by a variable":  {"  full:\n    cmds: ['go test {{.FLAGS}} ./...']\n", false, true},
		"another command's":    {full("go build -race ./... && go test ./..."), false, false},
		"in a comment":         {full("go test ./... # not -race"), false, false},
		"only printed":         {full("echo go test -race"), false, false},
		"the binary's own":     {full("go test ./... -args -race"), false, false},
		"in quotes":            {full(`go test "-race" ./...`), true, false},
		"set to true":          {full("go test -race=true ./..."), true, false},
		"by GOFLAGS":           {full("GOFLAGS=-race go test ./..."), true, false},
		"go -C":                {full("go -C sub test -race ./..."), true, false},
		"cannot fail":          {full("go test -race ./... || true"), true, false},
		"gotestsum as a tool":  {full("go tool gotestsum -- -race ./..."), true, false},
		"under a budget":       {full("hatch budget --tier full -- go test -race ./..."), true, false},
		"another wrapper":      {full("./lock.sh go test -race ./..."), false, true},
		"does not parse":       {full("go test -race ./... ("), false, true},
		"go by a template":     {full("{{.GO}} test -race ./..."), false, true},
		"go by a variable":     {full("$GO test -race ./..."), false, true},
		"a tool by a variable": {full("{{.TASK_EXE}} lint"), false, false},
		"a call by a template": {"  full:\n    cmds: [{task: '{{.T}}'}]\n", false, true},
		"an include not read":  {"  full:\n    cmds: [{task: x:race}]\nincludes:\n  x: ./gone.yml\n", false, true},
		"raced beside it":      {"  full:\n    cmds: [{task: x:race}, go test -race ./...]\nincludes:\n  x: ./gone.yml\n", true, false},
		"go run's own flag":    {full("go run -race gotest.tools/gotestsum@v1.13.0 ./..."), false, false},
		"the tool's after run": {full("go run gotest.tools/gotestsum@v1.13.0 -- -race ./..."), true, false},
		"a dollar in quotes":   {full("go test -run 'TestA$' ./..."), false, false},
		"an empty word":        {full("go test -run '' ./..."), false, false},
		"a variable in quotes": {full(`go test "$FLAGS" ./...`), false, true},
		"a quoted template":    {full("go test '{{.FLAGS}}' ./..."), false, true},
		"the binary's, two":    {full("go test ./... --args -race"), false, false},
		"by GOFLAGS set true":  {full("GOFLAGS=-race=true go test ./..."), true, false},
		"added to GOFLAGS":     {full(`GOFLAGS="$GOFLAGS -race" go test ./...`), true, false},
		"added, by env":        {full(`env GOFLAGS="$GOFLAGS -race" go test ./...`), true, false},
		"GOFLAGS by variable":  {full("GOFLAGS=$FLAGS go test ./..."), false, true},
		"GOFLAGS by template":  {full("GOFLAGS='{{.FLAGS}}' go test ./..."), false, true},
		"another by variable":  {full("GOCACHE=$PWD/c go test ./..."), false, false},
		"go's word a template": {full("go {{.CMD}} -race ./..."), false, true},
	} {
		got := raceRead("version: '3'\ntasks:\n" + c.tasks)
		if got.Raced != c.raced || (got.Unread != "") != c.unread {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// The release task is read as the tier contract reads it, whole, where a
// declared skip is no excuse and so its member does not run.
func TestRaceReadsAWholeTierWhole(t *testing.T) {
	t.Parallel()
	const skip = `[ "{{.CLI_FORCE}}" != true ] && [ "{{.SKIP_UNCHANGED}}" = 1 ] && git diff --quiet`
	taskfile := "version: '3'\nvars:\n  SKIP_UNCHANGED: '0'\ntasks:\n  race:\n    status:\n      - '" + skip +
		"'\n    cmds: [go test -race ./...]\n  release:\n    deps: [race]\n"
	read := audit.ReadRace(audit.TierInput{
		Repo:    fstest.MapFS{"Taskfile.yml": {Data: []byte(taskfile)}},
		Sources: []audit.Source{{Tool: audit.TaskTool, Files: []string{"Taskfile.yml"}}},
		Tiers:   audit.Tiers{Tiers: []audit.Tier{{Name: "release", Whole: true}}},
	})
	if read.Raced || read.Unread != "" {
		t.Errorf("got %+v, want a skipped member not to count", read)
	}
}
